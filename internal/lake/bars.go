package lake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// BarsRequest asks for bars with indicators.
type BarsRequest struct {
	Table      string
	Tickers    []string
	From, To   string
	Indicators []string
	Summary    bool
	Limit      int
}

const maxBars = 5_000_000

// bars is one ticker.
type bars struct {
	ticker string
	days   []string
	times  []time.Time
	cols   map[string][]float64
}

func (b *bars) col(name string) []float64 { return b.cols[name] }

func (b *bars) from(i int) *bars {
	out := &bars{ticker: b.ticker, days: b.days[i:], times: b.times[i:], cols: map[string][]float64{}}
	for k, v := range b.cols {
		out.cols[k] = v[i:]
	}
	return out
}

// numbers lists the columns of a table of bars that have numbers.
func (e *Engine) numbers(ctx context.Context, table string) ([]string, error) {
	cols, err := e.Columns(ctx, table)
	if err != nil {
		return nil, err
	}
	var out []string
	isBars := 0
	for _, c := range cols {
		switch {
		case c.Name == "ticker" || c.Name == "window_start":
			isBars++
		case c.Name == "year" || c.Name == "month":
		case c.Type == "DOUBLE" || c.Type == "BIGINT":
			out = append(out, c.Name)
		}
	}
	if isBars != 2 || !slices.Contains(out, "close") {
		return nil, fmt.Errorf("%s has no bars, use a table like stocks_day", table)
	}
	return out, nil
}

// each reads bars and calls f for every ticker, one after the other.
func (e *Engine) each(ctx context.Context, table string, cols []string, where string, f func(*bars) error) error {
	db, err := e.open(ctx)
	if err != nil {
		return err
	}
	sel := make([]string, len(cols))
	for i, c := range cols {
		sel[i] = ident(c) + "::DOUBLE"
	}
	rows, err := db.QueryContext(ctx, fmt.Sprintf("SELECT ticker, date, window_start, %s FROM %s WHERE %s AND close IS NOT NULL ORDER BY ticker, window_start",
		strings.Join(sel, ", "), ident(table), where))
	if err != nil {
		return e.fail(err)
	}
	defer rows.Close()
	var b *bars
	v := make([]sql.NullFloat64, len(cols))
	var ticker string
	var day, at sql.NullTime
	dest := []any{&ticker, &day, &at}
	for i := range v {
		dest = append(dest, &v[i])
	}
	total := 0
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		if b == nil || b.ticker != ticker {
			if b != nil {
				if err := f(b); err != nil {
					return err
				}
			}
			b, total = &bars{ticker: ticker, cols: map[string][]float64{}}, 0
		}
		if total++; total > maxBars {
			return fmt.Errorf("%s has more than %d bars, use a shorter time or a daily table", ticker, maxBars)
		}
		b.days = append(b.days, day.Time.Format(DayFormat))
		b.times = append(b.times, at.Time.UTC())
		for i, c := range cols {
			x := math.NaN()
			if v[i].Valid {
				x = v[i].Float64
			}
			b.cols[c] = append(b.cols[c], x)
		}
	}
	if err := rows.Err(); err != nil {
		return e.fail(err)
	}
	if b != nil {
		return f(b)
	}
	return nil
}

// Coverage says which days a table has, for messages.
func (e *Engine) Coverage(table string) string {
	d := e.lake.Days(table)
	if len(d) == 0 {
		return table + " is empty"
	}
	return fmt.Sprintf("%s has %s to %s", table, d[0], d[len(d)-1])
}

// Bars returns bars and indicators, per ticker in order of time. Without from
// they are the newest ones that fit in the limit.
func (e *Engine) Bars(ctx context.Context, r BarsRequest) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, e.opts.Timeout)
	defer cancel()
	cols, err := e.numbers(ctx, r.Table)
	if err != nil {
		return Result{}, err
	}
	tickers := splitTickers(r.Tickers)
	if len(tickers) == 0 || len(tickers) > 50 {
		return Result{}, errors.New("give 1 to 50 tickers")
	}
	calls := make([]*call, len(r.Indicators))
	for i, s := range r.Indicators {
		if calls[i], err = parseCall(s, cols); err != nil {
			return Result{}, err
		}
	}
	days := e.lake.Days(r.Table)
	if len(days) == 0 {
		return Result{}, errors.New(e.Coverage(r.Table))
	}
	to := r.To
	if to == "" {
		to = days[len(days)-1]
	}
	from, each := r.From, 0
	if from == "" && !r.Summary {
		// enough days for the newest bars
		each = max(1, r.Limit/len(tickers))
		from = addDays(to, -calendarDays(r.Table, each))
	}
	where := "date <= DATE " + quote(to)
	if from != "" {
		if h := longestHistory(calls, exact); h >= 0 {
			where += " AND date >= DATE " + quote(addDays(from, -calendarDays(r.Table, h)))
		}
	}
	var all []string
	for _, t := range tickers {
		all = append(all, names(r.Table, t)...)
	}
	where += " AND ticker IN " + inList(all)

	out := Result{Columns: []string{"ticker", "date"}, Rows: [][]any{}}
	intraday := !strings.HasSuffix(r.Table, "_day")
	if intraday {
		out.Columns[1] = "time"
	}
	shown := slices.DeleteFunc(slices.Clone(cols), func(c string) bool {
		return !slices.Contains([]string{"open", "high", "low", "close", "volume"}, c)
	})
	slices.SortFunc(shown, func(a, b string) int {
		return strings.Index("open high low close volume", a) - strings.Index("open high low close volume", b)
	})
	named := false
	err = e.each(ctx, r.Table, cols, where, func(b *bars) error {
		var ind []series
		for _, c := range calls {
			s, err := c.run(b.col)
			if err != nil {
				return fmt.Errorf("%s: %w", b.ticker, err)
			}
			ind = append(ind, s...)
		}
		var list []series
		for _, c := range shown {
			list = append(list, series{c, b.cols[c]})
		}
		list = append(list, ind...)
		start := 0
		for start < len(b.days) && b.days[start] < from {
			start++
		}
		if each > 0 {
			out.Truncated = out.Truncated || len(b.days)-each > start || start > 0
			start = max(start, len(b.days)-each)
		}
		if start == len(b.days) {
			return nil
		}
		if r.Summary {
			out.Columns = []string{"ticker", "column", "rows", "first", "last", "min", "max", "mean"}
			for _, s := range list {
				out.Rows = append(out.Rows, summary(b.ticker, s.name, s.values[start:]))
			}
			return nil
		}
		if !named {
			for _, s := range list {
				out.Columns = append(out.Columns, s.name)
			}
			named = true
		}
		for i := start; i < len(b.days); i++ {
			if len(out.Rows) == r.Limit {
				out.Truncated = true
				return nil
			}
			row := []any{b.ticker, b.days[i]}
			if intraday {
				row[1] = b.times[i].Format(time.RFC3339)
			}
			for _, s := range list {
				row = append(row, plain(s.values[i], false))
			}
			out.Rows = append(out.Rows, row)
		}
		return nil
	})
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return out, fmt.Errorf("it took longer than %s, use a shorter time or fewer tickers", e.opts.Timeout)
	}
	out.RowCount = len(out.Rows)
	return out, err
}

func summary(ticker, name string, v []float64) []any {
	n, sum, lo, hi := 0, 0.0, math.Inf(1), math.Inf(-1)
	first, last := math.NaN(), math.NaN()
	for _, x := range v {
		if math.IsNaN(x) {
			continue
		}
		if n == 0 {
			first = x
		}
		last = x
		n++
		sum += x
		lo, hi = min(lo, x), max(hi, x)
	}
	return []any{ticker, name, n, plain(first, false), plain(last, false), plain(lo, false), plain(hi, false), plain(sum/float64(n), false)}
}
