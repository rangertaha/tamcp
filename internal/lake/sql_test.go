package lake

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/rangertaha/tamcp/internal/tools/indicators/talib"
)

// The values in SQL are the ones of get_bars.
func TestIndicatorsInSQL(t *testing.T) {
	t.Parallel()
	l, _ := synced(t, weekdays("2024-01-02", 80))
	e := NewEngine(l, Options{MemoryMB: 1024})
	ctx := context.Background()
	const w = " OVER (PARTITION BY ticker ORDER BY date)"
	ask := func(q string) Result {
		t.Helper()
		r, err := e.Query(ctx, q, 10000)
		if err != nil {
			t.Fatalf("%s\n%v", q, err)
		}
		return r
	}
	same := func(name string, a, b any) {
		t.Helper()
		x, isX := a.(float64)
		y, isY := b.(float64)
		if isX != isY || math.Abs(x-y) > 1e-9*max(1, math.Abs(y)) {
			t.Fatalf("%s: %v, want %v", name, a, b)
		}
	}
	tickers := ask("SELECT DISTINCT ticker FROM stocks_day ORDER BY ticker").Rows
	all := make([]string, len(tickers))
	for i, r := range tickers {
		all[i] = r[0].(string)
	}
	calls := map[string]string{ // SQL -> get_bars
		"rsi(close, 14)" + w:                                  "rsi(close, 14)",
		"RSI(values := close, period := 5)" + w:               "rsi(close, 5)",
		"rsi(close, period = 5)" + w:                          "rsi(close, 5)",
		"atr(14)" + w:                                         "atr(14)",
		"atr(high, low, close, 14)" + w:                       "atr(14)",
		"obv()" + w:                                           "obv(close, volume)",
		"correl(close, volume, 10)" + w:                       "correl(close, volume, 10)",
		"cdldoji()" + w:                                       "cdldoji()",
		"(macd(close, 12, 26, 9)" + w + ").signal":            "macd(close, 12, 26, 9).signal",
		"ta_stddev(close, 20)" + w:                            "stddev(close, 20)",
		"round(rsi(close, 14)" + w + " + 0, 20)":              "rsi(close, 14)",
		"CASE WHEN close > 0 THEN sma(close, 5)" + w + " END": "sma(close, 5)",
	}
	for q, bars := range calls {
		want, err := e.Bars(ctx, BarsRequest{Table: "stocks_day", Tickers: all, From: "2024-01-01", Indicators: []string{bars}, Limit: 10000})
		if err != nil {
			t.Fatal(bars, err)
		}
		got := ask("SELECT ticker, date, " + q + " AS v FROM stocks_day ORDER BY ticker, date")
		if got.RowCount != want.RowCount || got.RowCount < 100 {
			t.Fatalf("%s: %d rows, want %d", q, got.RowCount, want.RowCount)
		}
		some := false
		for i := range got.Rows {
			if got.Rows[i][0] != want.Rows[i][0] || got.Rows[i][1] != want.Rows[i][1] {
				t.Fatalf("%s: row %v, want %v", q, got.Rows[i], want.Rows[i])
			}
			same(q, got.Rows[i][2], want.Rows[i][len(want.Columns)-1])
			some = some || got.Rows[i][2] != nil
		}
		if !some {
			t.Error(q, "has no values")
		}
	}

	// the other parts of a query work like without the indicator
	sub := "(SELECT *, rsi(close, 14)" + w + " AS r, sma(close, 5)" + w + " AS s FROM stocks_day)"
	for q, plain := range map[string]string{
		"SELECT ticker, date, rsi(close, 14)" + w + " AS r FROM stocks_day QUALIFY r > 50 AND date > DATE '2024-03-01' ORDER BY r DESC, ticker LIMIT 7":                                                                                    "SELECT ticker, date, r FROM " + sub + " WHERE r > 50 AND date > DATE '2024-03-01' ORDER BY r DESC, ticker LIMIT 7",
		"SELECT *, rsi(close, 14)" + w + " AS r, sma(close, 5)" + w + " AS s FROM stocks_day":                                                                                                                                              "SELECT * FROM " + sub + " ORDER BY ticker, date",
		"SELECT p.ticker, p.close * 2 AS twice, twice + 1 AS more, rsi(twice, 14) OVER w AS r, r > 50 AS hot, lag(close) OVER w AS before FROM stocks_day p WINDOW w AS (PARTITION BY p.ticker ORDER BY p.date) ORDER BY p.ticker, p.date": "SELECT ticker, close * 2, close * 2 + 1, r, r > 50, lag(close)" + w + " FROM " + sub + " ORDER BY ticker, date",
		"WITH x AS (SELECT ticker, date, sma(close, 5)" + w + " AS s FROM stocks_day) SELECT ticker, avg(s), count(*) FROM x WHERE s IS NOT NULL GROUP BY ticker ORDER BY ticker":                                                          "SELECT ticker, avg(s), count(*) FROM " + sub + " WHERE s IS NOT NULL GROUP BY ticker ORDER BY ticker",
		"SELECT ticker, week(date) AS k, sma(max(close), 3) OVER (PARTITION BY ticker ORDER BY week(date)) AS s FROM stocks_day GROUP BY 1, k ORDER BY 1, 2":                                                                               "SELECT ticker, k, CASE WHEN row_number() OVER v > 2 THEN avg(m) OVER (PARTITION BY ticker ORDER BY k ROWS 2 PRECEDING) END FROM (SELECT ticker, week(date) AS k, max(close) AS m FROM stocks_day GROUP BY 1, 2) WINDOW v AS (PARTITION BY ticker ORDER BY k) ORDER BY 1, 2",
		"SELECT a.ticker, a.date, sma(a.close - b.close, 3) OVER (PARTITION BY a.ticker ORDER BY a.date) AS d FROM stocks_day a JOIN stocks_day b USING (date) WHERE b.ticker = (SELECT min(ticker) FROM stocks_day) ORDER BY ALL":         "SELECT a.ticker, a.date, CASE WHEN row_number() OVER v > 2 THEN avg(a.close - b.close) OVER (PARTITION BY a.ticker ORDER BY a.date ROWS 2 PRECEDING) END FROM stocks_day a JOIN stocks_day b USING (date) WHERE b.ticker = (SELECT min(ticker) FROM stocks_day) WINDOW v AS (PARTITION BY a.ticker ORDER BY a.date) ORDER BY ALL",
		"SELECT DISTINCT ticker, sma(close, 5)" + w + " IS NULL AS missing FROM stocks_day ORDER BY ticker, missing":                                                                                                                       "SELECT DISTINCT ticker, s IS NULL FROM " + sub + " ORDER BY 1, 2",
		"SELECT ticker FROM stocks_day ORDER BY sma(close, 5)" + w + " DESC NULLS LAST, date, ticker LIMIT 5":                                                                                                                              "SELECT ticker FROM " + sub + " ORDER BY s DESC NULLS LAST, date, ticker LIMIT 5",
		"SELECT ticker, date, sma(close, 5)" + w + " AS s FROM stocks_day WHERE false":                                                                                                                                                     "SELECT ticker, date, s FROM " + sub + " WHERE false",
		"(SELECT ticker, sma(close, 5)" + w + " AS s FROM stocks_day) UNION ALL (SELECT 'x', 1) ORDER BY ticker, s":                                                                                                                        "SELECT ticker, s FROM " + sub + " UNION ALL SELECT 'x', 1 ORDER BY 1, 2",
		"SELECT max(close) OVER (PARTITION BY ticker) AS m, sma(close, 5)" + w + " AS s FROM stocks_day ORDER BY ticker, date":                                                                                                             "SELECT max(close) OVER (PARTITION BY ticker), s FROM " + sub + " ORDER BY ticker, date",
	} {
		got, want := ask(q), ask(plain)
		if got.RowCount != want.RowCount || len(got.Columns) != len(want.Columns) {
			t.Fatalf("%s\n%d rows %v, want %d %v", q, got.RowCount, got.Columns, want.RowCount, want.Columns)
		}
		for i := range got.Rows {
			for k := range got.Rows[i] {
				if _, ok := got.Rows[i][k].(float64); ok {
					same(q, got.Rows[i][k], want.Rows[i][k])
				} else if fmt.Sprint(got.Rows[i][k]) != fmt.Sprint(want.Rows[i][k]) {
					t.Fatalf("%s\nrow %d: %v, want %v", q, i, got.Rows[i], want.Rows[i])
				}
			}
		}
	}
	r := ask("SELECT ticker, close, rsi(close, 14)" + w + ", macd(close)" + w + " AS m, round(close) FROM stocks_day LIMIT 200")
	if c := strings.Join(r.Columns[:4], "|"); c != "ticker|close|rsi(close, 14)|m" || !strings.HasPrefix(r.Columns[4], "round(") {
		t.Error(r.Columns)
	}
	if m, ok := r.Rows[70][3].(map[string]any); !ok || len(m) != 3 || m["signal"] == nil {
		t.Errorf("macd is %v", r.Rows[70][3])
	}
	// too few rows is no value
	if r := ask("SELECT rsi(close, 500)" + w + " AS r FROM stocks_day LIMIT 1"); r.RowCount != 1 || r.Rows[0][0] != nil {
		t.Errorf("%+v", r)
	}
	if s, err := e.Summary(ctx, "SELECT sma(close, 5)"+w+" AS s FROM stocks_day"); err != nil || s.Rows[0][0] != "s" {
		t.Error(s, err)
	}
	if _, err := e.Export(ctx, "SELECT ticker, sma(close, 5)"+w+" AS s FROM stocks_day", "s.csv"); err != nil {
		t.Error(err)
	}

	for q, want := range map[string]string{
		"SELECT rsi(close, 14) FROM stocks_day":                                                   "needs OVER",
		"SELECT rsi(close, 14) OVER (PARTITION BY ticker) FROM stocks_day":                        "ORDER BY",
		"SELECT rsi(close, 14) OVER (PARTITION BY ticker ORDER BY date DESC) FROM stocks_day":     "old to new",
		"SELECT rsi(close, 14) OVER (ORDER BY date ROWS 5 PRECEDING) FROM stocks_day":             "ROWS",
		"SELECT rsi(close, 14) FILTER (close > 1)" + w + " FROM stocks_day":                       "FILTER",
		"SELECT sma(rsi(close, 14)" + w + ", 5)" + w + " FROM stocks_day":                         "subquery",
		"SELECT avg(rsi(close, 14)" + w + ") FROM stocks_day":                                     "subquery",
		"SELECT ticker FROM stocks_day WHERE rsi(close, 14)" + w + " < 30":                        "QUALIFY",
		"SELECT rsi(close, 14, 15, 16)" + w + " FROM stocks_day":                                  "rsi",
		"SELECT rsi(close, nothing := 3)" + w + " FROM stocks_day":                                "nothing",
		"SELECT rsi(close, open, 14)" + w + " FROM stocks_day":                                    "columns",
		"SELECT atr(14)" + w + " FROM (SELECT ticker, date, close FROM stocks_day)":               "high",
		"SELECT rsi(nope, 14)" + w + " FROM stocks_day":                                           "nope",
		"SELECT nothing(close, 14)" + w + " FROM stocks_day":                                      "nothing",
		"SELECT a.*, sma(a.close, 5) OVER (ORDER BY a.date), b.* FROM stocks_day a, stocks_day b": "next to each other",
	} {
		if r, err := e.Query(ctx, q, 5); err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "tamcp_") {
			t.Errorf("%s\n%v %v, want an error with %q", q, r, err, want)
		}
	}
	var both []string
	for _, i := range talib.Catalog() {
		if e.known[i.Name] != "" {
			both = append(both, i.Name)
		}
	}
	t.Log("functions of DuckDB with the name of an indicator:", both)
}
