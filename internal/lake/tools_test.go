package lake

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseDay(t *testing.T) {
	t.Parallel()
	today := time.Date(2025, 3, 31, 0, 0, 0, 0, time.UTC)
	for in, want := range map[string]string{
		"2025-01-02": "2025-01-02", "today": "2025-03-31", "30d": "2025-03-01", "2w": "2025-03-17", "1m": "2025-02-28", "1y": "2024-03-31",
		"2025-02-30": "", "soon": "", "999999999999999999999d": "",
	} {
		got, err := ParseDay(in, today)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("%s is %q, not %q: %v", in, got, want, err)
		}
	}
}

// Every value of an indicator has to be the one of the whole history, also
// when only the last days are asked for.
func TestBars(t *testing.T) {
	t.Parallel()
	days := weekdays("2024-01-02", 320)
	l, _ := synced(t, days)
	e := NewEngine(l, Options{MemoryMB: 512})
	ctx := context.Background()
	ind := []string{"rsi(close, 14)", "macd(close).signal", "obv(close, volume)", "sma(volume, 3)"}
	all, err := e.Bars(ctx, BarsRequest{Table: "stocks_day", Tickers: []string{"aapl", "MSFT"}, Indicators: ind, Limit: 1000})
	if err != nil || all.RowCount != 640 {
		t.Fatal(all.RowCount, err)
	}
	last, err := e.Bars(ctx, BarsRequest{Table: "stocks_day", Tickers: []string{"AAPL,MSFT"}, From: days[310], Indicators: ind, Limit: 1000})
	if err != nil || last.RowCount != 20 {
		t.Fatal(last.RowCount, err)
	}
	key := func(r []any) string { b, _ := json.Marshal(r[:2]); return string(b) }
	whole := map[string][]any{}
	for _, r := range all.Rows {
		whole[key(r)] = r
	}
	for _, r := range last.Rows {
		w := whole[key(r)]
		for i, v := range r {
			a, isNum := v.(float64)
			b, _ := func() (float64, bool) { x, ok := w[i].(float64); return x, ok }()
			if isNum && math.Abs(a-b) > 1e-6*max(1, math.Abs(b)) {
				t.Errorf("%s %s is %v, not %v", r[0], last.Columns[i], a, b)
			}
		}
	}
	// without a start the newest bars come, oldest first
	r, err := e.Bars(ctx, BarsRequest{Table: "stocks_day", Tickers: []string{"SPY"}, Limit: 2})
	b, _ := json.Marshal(r.Rows)
	if err != nil || r.RowCount != 2 || !r.Truncated || !strings.Contains(string(b), days[318]) || !strings.Contains(string(b), days[319]) {
		t.Errorf("%s %v", b, err)
	}
	if s, err := e.Bars(ctx, BarsRequest{Table: "stocks_day", Tickers: []string{"SPY"}, Summary: true, Limit: 100}); err != nil || s.RowCount == 0 || s.RowCount > 10 {
		t.Error(s, err)
	}
	for _, bad := range []BarsRequest{
		{Table: "stocks_day"}, {Table: "nothing", Tickers: []string{"A"}}, {Table: "stocks_day", Tickers: []string{"SPY"}, Indicators: []string{"nothing(close)"}},
		{Table: "stocks_day", Tickers: []string{"SPY"}, Indicators: []string{"rsi(close, 14"}}, {Table: "stocks_day", Tickers: []string{"SPY"}, Indicators: []string{"garch(close)"}},
	} {
		bad.Limit = 10
		if _, err := e.Bars(ctx, bad); err == nil {
			t.Errorf("%+v works", bad)
		}
	}
}

func TestScreen(t *testing.T) {
	t.Parallel()
	days := weekdays("2024-01-02", 60)
	l, _ := synced(t, days)
	e := NewEngine(l, Options{MemoryMB: 512})
	find := func(sort string, conditions ...string) ([]string, error) {
		r, day, _, err := e.Screen(context.Background(), ScreenRequest{Table: "stocks_day", Conditions: conditions, Sort: sort, MinPrice: 1, Limit: 10})
		if err == nil && day != days[59] {
			t.Error("day is", day)
		}
		var out []string
		for _, x := range r.Rows {
			out = append(out, x[slices.Index(r.Columns, "ticker")].(string))
		}
		return out, err
	}
	for _, c := range []struct {
		sort, condition, want string
	}{
		{"close", "close > 0", "AAPL MSFT SPY"},
		{"close", "close > 150 AND NOT close > 300", "MSFT"},
		{"close", "close < 150 or close > 300", "AAPL SPY"},
		{"close", "-close + 2 * 3 < 0 AND (close - open) = 1", "AAPL MSFT SPY"},
		{"close", "sma(volume, 3) = volume - 1e6", "AAPL MSFT SPY"},
		{"close", "close != close", ""},
	} {
		got, err := find(c.sort, c.condition)
		if err != nil || strings.Join(got, " ") != c.want {
			t.Errorf("%s finds %v %v", c.condition, got, err)
		}
	}
	for _, bad := range []string{"", "close", "close >", "nothing > 1", "close > 1; DROP TABLE x", "rsi(close > 1", "(close > 1", "close > 'a'", strings.Repeat("(", 100000)} {
		if _, err := find("", bad); err == nil {
			t.Errorf("%.40s works", bad)
		}
	}
	// a weekend has no bars, the error has the day before
	_, _, _, err := e.Screen(context.Background(), ScreenRequest{Table: "stocks_day", Day: "2024-01-07", Conditions: []string{"close > 0"}, Limit: 10})
	if err == nil || !strings.Contains(err.Error(), "2024-01-05") {
		t.Error(err)
	}
}

func TestMarketAndAnalysis(t *testing.T) {
	t.Parallel()
	days := weekdays("2024-01-02", 60)
	l, _ := synced(t, days)
	e := NewEngine(l, Options{MemoryMB: 512})
	o, err := e.Market(context.Background(), "stocks_day", "", 2, 1, 0)
	if err != nil || o.Date != days[59] || o.PrevDate != days[58] || o.MostActive.RowCount != 2 {
		t.Fatalf("%+v %v", o, err)
	}
	change := func(day string) float64 {
		i := slices.Index(days, day)
		c := func(i int) float64 { return 1 + 0.1*math.Sin(float64(i)/3+400) }
		return (c(i)/c(i-1) - 1) * 100
	}
	for _, r := range append(o.Gainers.Rows, o.Losers.Rows...) {
		i := slices.Index(o.Gainers.Columns, "change_pct")
		if r[0] == "SPY" && math.Abs(r[i].(float64)-change(o.Date)) > 0.02 {
			t.Error("SPY changed", r[i], change(o.Date))
		}
	}
	if _, err := e.Market(context.Background(), "stocks_day", "2020-01-01", 2, 1, 0); err == nil {
		t.Error("a day before the data works")
	}
	a, err := e.Analyze(context.Background(), "stocks_day", []string{"spy", "AAPL", "NOPE"}, "", "", "SPY", 252)
	if err != nil || len(a.Stats) != 2 || !strings.Contains(strings.Join(a.Notes, " "), "NOPE") {
		t.Fatalf("%+v %v", a, err)
	}
	b, _ := json.Marshal(a)
	if a.Correlation[0][0] == nil || math.Abs(*a.Correlation[0][0]-1) > 1e-9 {
		t.Errorf("%s", b)
	}
	for _, want := range []string{`"beta":1`, `"ticker":"SPY"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("no %s in %s", want, b)
		}
	}
}

func TestSummary(t *testing.T) {
	t.Parallel()
	l, _ := synced(t, weekdays("2024-01-02", 5))
	e := NewEngine(l, Options{MemoryMB: 512})
	r, err := e.Summary(context.Background(), "SELECT ticker, transactions FROM stocks_day -- all")
	if err != nil || r.RowCount != 2 || r.Rows[1][slices.Index(r.Columns, "max")] != "104" {
		t.Error(r, err)
	}
	if _, err := e.Summary(context.Background(), "SELECT 1) TO '/tmp/x'"); err == nil {
		t.Error("that isn't a SELECT")
	}
}

func TestCopy(t *testing.T) {
	t.Parallel()
	days := weekdays("2024-01-02", 6)
	l, _ := synced(t, days)
	dir := t.TempDir() + "/copy"
	c, err := l.PlanCopy(dir, nil, days[1], "")
	if err != nil || c.Days != 5 {
		t.Fatal(c.Days, err)
	}
	if err := l.RunCopy(context.Background(), c, &Progress{}); err != nil {
		t.Fatal(err)
	}
	o, _ := Open(dir)
	if r := query(t, o, "SELECT count(*) FROM stocks_day"); r.Rows[0][0] != int64(15) {
		t.Error(r.Rows)
	}
	if v, err := o.Verify(context.Background(), true); err != nil || len(v.Issues) != 0 {
		t.Error(v, err)
	}
	if c, err = l.PlanCopy(dir, []string{"stocks_day"}, "", ""); err != nil || c.Days != 1 || c.DaysThere != 5 {
		t.Error(c.Days, c.DaysThere, err)
	}
	for _, bad := range []string{"relative", l.Root(), l.Root() + "/in", "/nothing/here/copy"} {
		if _, err := l.PlanCopy(bad, nil, "", ""); err == nil {
			t.Error(bad, "works")
		}
	}
	if _, err := os.Stat("/nothing"); err == nil {
		t.Error("made a folder")
	}
}

func TestJobs(t *testing.T) {
	t.Parallel()
	var j Jobs
	wait := func(ctx context.Context, p *Progress) error { <-ctx.Done(); return ctx.Err() }
	id, err := j.Start("sync", "a", 1, 60, 100, wait)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.Start("sync", "a", 1, 1, 100, wait); err == nil {
		t.Error("the same table runs twice")
	}
	if _, err := j.Start("sync", "b", 1, 60, 100, wait); err == nil {
		t.Error("the limit is for all together")
	}
	if s, err := j.Cancel("sync", id); err != nil || s.State != "canceled" {
		t.Error(s, err)
	}
	if _, err := j.Cancel("export", id); err == nil {
		t.Error("found it as an export")
	}
	for want, f := range map[string]func(context.Context, *Progress) error{
		"failed": func(context.Context, *Progress) error { return errors.New("no") },
		"done":   func(context.Context, *Progress) error { return nil },
	} {
		id, err := j.Start("sync", want, 1, 60, 100, f)
		if err != nil {
			t.Fatal(err)
		}
		x, _ := j.find("sync", id)
		<-x.done
		if s := x.status(); s.State != want || (s.Error == "no") != (want == "failed") {
			t.Error(s)
		}
	}
	id, _ = j.Start("sync", "panics", 1, 1, 0, func(context.Context, *Progress) error { panic("x") })
	x, _ := j.find("sync", id)
	<-x.done
	if x.status().State != "failed" {
		t.Error(x.status())
	}
	if all, _ := j.Status("sync", ""); len(all) != 4 || all[3].Name != "a" {
		t.Error(all)
	}
}
