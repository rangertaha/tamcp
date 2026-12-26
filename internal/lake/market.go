package lake

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Overview is one day of a whole market.
type Overview struct {
	Table         string   `json:"table"`
	Date          string   `json:"date"`
	PrevDate      string   `json:"prev_date" jsonschema:"the day the changes are measured against"`
	Warnings      []string `json:"warnings"`
	Gainers       Result   `json:"gainers"`
	Losers        Result   `json:"losers"`
	MostActive    Result   `json:"most_active" jsonschema:"by close times volume"`
	UnusualVolume Result   `json:"unusual_volume" jsonschema:"by volume against the average of the 20 days before"`
}

// Market finds the largest moves and volumes of a day.
func (e *Engine) Market(ctx context.Context, table, day string, top int, minPrice, minVolume float64) (Overview, error) {
	o := Overview{Table: table, Warnings: []string{}}
	cols, err := e.numbers(ctx, table)
	if err != nil {
		return o, err
	}
	if !strings.HasSuffix(table, "_day") || !slices.Contains(cols, "volume") {
		return o, fmt.Errorf("an overview needs a daily table with volume, like stocks_day, not %s", table)
	}
	if o.Date, o.PrevDate, err = e.tradingDay(table, day); err != nil {
		return o, err
	}
	if o.PrevDate == "" {
		return o, fmt.Errorf("%s has no day before %s to compare with, download more", table, o.Date)
	}
	if addDays(o.PrevDate, 5) < o.Date {
		o.Warnings = append(o.Warnings, fmt.Sprintf("the day before in %s is %s, days may be missing, see find_gaps", table, o.PrevDate))
	}
	base := fmt.Sprintf(`SELECT ticker, close, round(100 * (close / prev_close - 1), 2) AS change_pct, round(volume, 2) AS volume,
		round(close * volume / 1e6, 1) AS dollar_volume_m, round(volume / avg_volume, 2) AS rel_volume
		FROM (SELECT ticker, date, close, volume,
			CASE WHEN lag(date) OVER w = DATE %[1]s THEN lag(close) OVER w END AS prev_close,
			avg(volume) OVER (w ROWS BETWEEN 20 PRECEDING AND 1 PRECEDING) AS avg_volume,
			count(volume) OVER (w ROWS BETWEEN 20 PRECEDING AND 1 PRECEDING) AS history
			FROM %[2]s WHERE date BETWEEN DATE %[3]s AND DATE %[4]s WINDOW w AS (PARTITION BY ticker ORDER BY window_start))
		WHERE date = DATE %[4]s AND close >= %[5]g AND volume >= %[6]g AND prev_close > 0`,
		quote(o.PrevDate), ident(table), quote(addDays(o.Date, -45)), quote(o.Date), minPrice, minVolume)
	for _, q := range []struct {
		to    *Result
		where string
		order string
	}{
		{&o.Gainers, "", "change_pct DESC"},
		{&o.Losers, "", "change_pct"},
		{&o.MostActive, "", "dollar_volume_m DESC"},
		{&o.UnusualVolume, " AND avg_volume > 0 AND history >= 10", "rel_volume DESC"},
	} {
		if *q.to, err = e.Query(ctx, fmt.Sprintf("%s%s ORDER BY %s, ticker LIMIT %d", base, q.where, q.order, top), top); err != nil {
			return o, err
		}
	}
	if o.UnusualVolume.RowCount == 0 {
		o.Warnings = append(o.Warnings, "unusual volume needs 10 trading days before "+o.Date)
	}
	return o, nil
}

// Stats are the returns and risk of one ticker. Returns are fractions, 0.12
// is +12%.
type Stats struct {
	Ticker           string   `json:"ticker"`
	Bars             int      `json:"bars"`
	FirstDate        string   `json:"first_date"`
	LastDate         string   `json:"last_date"`
	StartClose       float64  `json:"start_close"`
	EndClose         float64  `json:"end_close"`
	TotalReturn      float64  `json:"total_return" jsonschema:"a fraction, 0.12 is +12%"`
	AnnualizedReturn *float64 `json:"annualized_return"`
	Volatility       *float64 `json:"volatility" jsonschema:"annualized"`
	Sharpe           *float64 `json:"sharpe" jsonschema:"annualized, without a risk-free rate"`
	MaxDrawdown      float64  `json:"max_drawdown"`
	DrawdownPeak     string   `json:"max_drawdown_peak"`
	DrawdownTrough   string   `json:"max_drawdown_trough"`
	BestDay          string   `json:"best_day,omitempty"`
	BestReturn       *float64 `json:"best_day_return"`
	WorstDay         string   `json:"worst_day,omitempty"`
	WorstReturn      *float64 `json:"worst_day_return"`
	Beta             *float64 `json:"beta"`
	PossibleSplits   []string `json:"possible_splits"`
}

// Analysis compares tickers.
type Analysis struct {
	Table       string       `json:"table"`
	Benchmark   string       `json:"benchmark,omitempty"`
	Stats       []Stats      `json:"stats"`
	Tickers     []string     `json:"tickers" jsonschema:"the order of correlation"`
	Correlation [][]*float64 `json:"correlation" jsonschema:"of the daily returns on days both have"`
	Notes       []string     `json:"notes"`
}

type point struct {
	day string
	v   float64
}

func returns(b *bars) []point {
	c := b.cols["close"]
	var out []point
	for i := 1; i < len(c); i++ {
		out = append(out, point{b.days[i], c[i]/c[i-1] - 1})
	}
	return out
}

func ptr(f float64) *float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return &f
}

// corrBeta is the correlation of a and b, and the beta of a on b.
func corrBeta(a, b []point) (corr, beta *float64) {
	other := map[string]float64{}
	for _, p := range b {
		other[p.day] = p.v
	}
	var x, y []float64
	var mx, my float64
	for _, p := range a {
		if v, ok := other[p.day]; ok {
			x, y = append(x, p.v), append(y, v)
			mx, my = mx+p.v, my+v
		}
	}
	n := float64(len(x))
	if n < 3 {
		return nil, nil
	}
	mx, my = mx/n, my/n
	var cov, vx, vy float64
	for i := range x {
		cov += (x[i] - mx) * (y[i] - my)
		vx += (x[i] - mx) * (x[i] - mx)
		vy += (y[i] - my) * (y[i] - my)
	}
	return ptr(cov / math.Sqrt(vx*vy)), ptr(cov / vy)
}

// likeSplit says if a return is close to a common split, like 2:1 or 1:10.
func likeSplit(r float64) bool {
	ratio := 1 + r
	if ratio <= 0 || ratio >= 0.6 && ratio < 1.6 {
		return false
	}
	if ratio < 1 {
		ratio = 1 / ratio
	}
	return slices.ContainsFunc([]float64{1.5, 2, 3, 4, 5, 8, 10, 15, 20}, func(s float64) bool { return math.Abs(ratio-s)/s < 0.03 })
}

func stats(b *bars, perYear float64) Stats {
	c, last := b.cols["close"], len(b.days)-1
	s := Stats{Ticker: b.ticker, Bars: len(c), FirstDate: b.days[0], LastDate: b.days[last], StartClose: c[0], EndClose: c[last],
		TotalReturn: c[last]/c[0] - 1, DrawdownPeak: b.days[0], DrawdownTrough: b.days[0], PossibleSplits: []string{}}
	peak := 0
	for i := range c {
		if c[i] > c[peak] {
			peak = i
		}
		if d := c[i]/c[peak] - 1; d < s.MaxDrawdown {
			s.MaxDrawdown, s.DrawdownPeak, s.DrawdownTrough = d, b.days[peak], b.days[i]
		}
	}
	rs := returns(b)
	if len(rs) == 0 {
		return s
	}
	n := float64(len(rs))
	s.AnnualizedReturn = ptr(math.Pow(1+s.TotalReturn, perYear/n) - 1)
	best, worst, mean := rs[0], rs[0], 0.0
	for _, r := range rs {
		mean += r.v / n
		if r.v > best.v {
			best = r
		}
		if r.v < worst.v {
			worst = r
		}
		if likeSplit(r.v) {
			s.PossibleSplits = append(s.PossibleSplits, r.day)
		}
	}
	s.BestDay, s.BestReturn, s.WorstDay, s.WorstReturn = best.day, ptr(best.v), worst.day, ptr(worst.v)
	if len(rs) > 1 {
		var ss float64
		for _, r := range rs {
			ss += (r.v - mean) * (r.v - mean)
		}
		sd := math.Sqrt(ss / (n - 1))
		s.Volatility, s.Sharpe = ptr(sd*math.Sqrt(perYear)), ptr(mean/sd*math.Sqrt(perYear))
	}
	return s
}

// Analyze measures the returns and risk of tickers, and how they move
// together.
func (e *Engine) Analyze(ctx context.Context, table string, tickers []string, from, to, benchmark string, perYear float64) (Analysis, error) {
	a := Analysis{Table: table, Stats: []Stats{}, Tickers: []string{}, Correlation: [][]*float64{}, Notes: []string{}}
	ctx, cancel := context.WithTimeout(ctx, e.opts.Timeout)
	defer cancel()
	if _, err := e.numbers(ctx, table); err != nil {
		return a, err
	}
	if strings.Contains(table, "minute") {
		return a, errors.New("use a daily table, like stocks_day")
	}
	wanted := splitTickers(tickers)
	if len(wanted) == 0 || len(wanted) > 50 {
		return a, errors.New("give 1 to 50 tickers")
	}
	if !(perYear > 0) || math.IsInf(perYear, 0) {
		return a, errors.New("periods_per_year must be more than 0, 252 for stocks and 365 for crypto")
	}
	all := names(table, benchmark)
	for _, t := range wanted {
		all = append(all, names(table, t)...)
	}
	where := "close > 0 AND ticker IN " + inList(all)
	if from != "" {
		where += " AND date >= DATE " + quote(from)
	}
	if to != "" {
		where += " AND date <= DATE " + quote(to)
	}
	got := map[string]*bars{}
	if err := e.each(ctx, table, []string{"close"}, where, func(b *bars) error { got[b.ticker] = b; return nil }); err != nil {
		return a, err
	}
	pick := func(ticker string) *bars {
		for _, n := range names(table, ticker) {
			if got[n] != nil {
				return got[n]
			}
		}
		return nil
	}
	var bench []point
	if b := pick(benchmark); b != nil {
		a.Benchmark, bench = b.ticker, returns(b)
	} else if benchmark != "" {
		a.Notes = append(a.Notes, fmt.Sprintf("%s isn't in %s, so there is no beta", benchmark, table))
	}
	var rs [][]point
	for _, t := range wanted {
		b := pick(t)
		if b == nil {
			a.Notes = append(a.Notes, t+" has no data in this time")
			continue
		}
		if slices.Contains(a.Tickers, b.ticker) {
			continue
		}
		s, r := stats(b, perYear), returns(b)
		_, s.Beta = corrBeta(r, bench)
		if len(s.PossibleSplits) > 0 {
			a.Notes = append(a.Notes, fmt.Sprintf("%s may have a stock split on %s, prices aren't adjusted so its returns are wrong there", b.ticker, strings.Join(s.PossibleSplits, ", ")))
		}
		a.Stats, a.Tickers, rs = append(a.Stats, s), append(a.Tickers, b.ticker), append(rs, r)
	}
	if len(a.Stats) == 0 {
		return a, fmt.Errorf("no data for %s, %s", strings.Join(wanted, ", "), e.Coverage(table))
	}
	for i := range rs {
		row := make([]*float64, len(rs))
		for j := range rs {
			if i == j {
				row[j] = ptr(1)
			} else {
				row[j], _ = corrBeta(rs[i], rs[j])
			}
		}
		a.Correlation = append(a.Correlation, row)
	}
	return a, nil
}

// Today is the day in UTC.
func Today() time.Time { return time.Now().UTC() }
