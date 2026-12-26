//go:build e2e

package e2e

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var tickers = []string{"SPY", "QQQ", "TLT", "KO", "PEP", "NVDA"}

// year writes the daily files of 2025, with prices that move in waves.
func year(t *testing.T, mirror string) {
	t.Helper()
	for d, i := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC), 0; d.Year() == 2025; d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			continue
		}
		i++
		dir := filepath.Join(mirror, "us_stocks_sip/day_aggs_v1", d.Format("2006/01"))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, d.Format("2006-01-02")+".csv.gz"))
		if err != nil {
			t.Fatal(err)
		}
		z := gzip.NewWriter(f)
		fmt.Fprintln(z, "ticker,volume,open,close,high,low,window_start,transactions")
		for j, n := range tickers {
			p := 100 + 10*math.Sin(float64(i)/7+float64(j)) + 3*math.Sin(float64(i*(j+2))) + float64(i)/10
			fmt.Fprintf(z, "%s,1000000,%.3f,%.3f,%.3f,%.3f,%d,10\n", n, p-1, p, p+2, p-2, d.Add(5*time.Hour).UnixNano())
		}
		z.Close()
		f.Close()
	}
}

var block = regexp.MustCompile("(?s)```json\n(.*?)\n```")

// Every call of the recipes has to work as it is written.
func TestRecipes(t *testing.T) {
	t.Parallel()
	mirror := t.TempDir()
	year(t, mirror)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/splits"):
			fmt.Fprint(w, `{"results": [{"id": "1", "ticker": "NVDA", "execution_date": "2025-06-10", "split_from": 1, "split_to": 10}]}`)
		case strings.HasSuffix(r.URL.Path, "/news"):
			fmt.Fprint(w, `{"results": [{"id": "1", "published_utc": "2025-11-06T10:00:00Z", "title": "Nvidia rises", "tickers": ["NVDA"]}]}`)
		default:
			fmt.Fprint(w, `{"results": []}`)
		}
	}))
	t.Cleanup(api.Close)
	s := start(t, fmt.Sprintf("tool \"lake\" {\n enabled = true\n s3 {\n  endpoint = %q\n }\n}\nprovider \"massive\" {\n enabled = true\n rest {\n  url = %q\n  apikey = \"k\"\n }\n}\n", "file://"+mirror, api.URL))
	for _, args := range []map[string]any{
		{"dataset": "stocks_day", "from": "2025-01-01", "to": "2025-12-31"},
		{"dataset": "splits"},
		{"dataset": "news", "from": "2025-11-06", "to": "2025-11-06"},
	} {
		s.ok(t, "sync_start", args, &jobs{})
		for _, j := range s.wait(t, "sync_status").Jobs {
			if j.State != "done" {
				t.Fatalf("%v: %+v", args, j)
			}
		}
	}

	res, err := s.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: "tamcp://recipes"})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Contents[0].Text
	n := 0
	for _, part := range strings.Split(text, "\n## ")[1:] {
		title, body, _ := strings.Cut(part, "\n")
		blocks := block.FindAllStringSubmatch(body, -1)
		if len(blocks) == 0 {
			t.Errorf("%s has no call", title)
		}
		for _, b := range blocks {
			n++
			var c struct {
				Tool      string
				Arguments map[string]any
			}
			if err := json.Unmarshal([]byte(b[1]), &c); err != nil {
				t.Errorf("%s: %v", title, err)
				continue
			}
			out := s.call(t, c.Tool, c.Arguments)
			got, _ := out.StructuredContent.(map[string]any)
			if out.IsError || got == nil {
				t.Errorf("%s: %s fails: %.300s", title, c.Tool, b[1])
				for _, x := range out.Content {
					t.Logf("%+v", x)
				}
				continue
			}
			if v, ok := got["result"]; ok {
				r, _ := v.(map[string]any)
				rows, _ := r["rows"].([]any)
				if v == nil || r["row_count"] != nil && len(rows) == 0 {
					t.Errorf("%s: %s has no answer", title, c.Tool)
				}
				// a column of only nulls is an example that doesn't work
				for i := range len(rows) {
					if row, _ := rows[i].([]any); i == len(rows)-1 && slices.Contains(row, nil) {
						t.Errorf("%s: %s has a null in %v", title, c.Tool, r["columns"])
					}
				}
			}
			if title == "Prices adjusted for splits" {
				var o table
				s.ok(t, c.Tool, c.Arguments, &o)
				first, last := o.Result.Rows[0], o.Result.Rows[len(o.Result.Rows)-1]
				if a, b := first[1].(float64)/first[2].(float64), last[1].(float64)/last[2].(float64); math.Abs(a-10) > 1e-9 || b != 1 {
					t.Errorf("the prices are divided by %v before and %v after the split", a, b)
				}
			}
		}
	}
	if n < 40 {
		t.Error("only found", n, "calls")
	}
}

func TestRecipeSearch(t *testing.T) {
	t.Parallel()
	s := start(t, "")
	type answer struct {
		Recipes []struct{ Title, Text string }
		Notes   string
	}
	var all, some, none answer
	s.ok(t, "recipes", map[string]any{}, &all)
	if len(all.Recipes) < 15 || all.Recipes[0].Text != "" || !strings.Contains(all.Notes, "list_datasets") {
		t.Errorf("%+v", all)
	}
	for search, title := range map[string]string{
		"portfolio":            "Portfolio weights",
		"compare two groups":   "Compare two groups",
		"adjust for splits":    "Prices adjusted",
		"eigenvalues":          "Common factors",
		"train a model":        "Train a model",
		"pairs trading":        "Pairs trading",
		"implied volatility":   "Implied volatility",
		"backtest my strategy": "Backtest",
	} {
		some = answer{}
		s.ok(t, "recipes", map[string]any{"search": search}, &some)
		if r := some.Recipes; len(r) == 0 || len(r) > 3 || !strings.HasPrefix(r[0].Title, title) || !strings.Contains(r[0].Text, "```json") {
			t.Errorf("%q finds %+v", search, r)
		}
	}
	s.ok(t, "recipes", map[string]any{"search": "zebra"}, &none)
	if len(none.Recipes) != len(all.Recipes) || !strings.Contains(none.Notes, "zebra") {
		t.Errorf("%+v", none)
	}

	var help struct{ Result []struct{ Name string } }
	for call, want := range map[[2]string]string{
		{"analysis", "help:is the difference significant"}: "t_test_2",
		{"analysis", "help:linear algebra"}:                "mat_solve",
		{"analysis", "help:portfolio weights"}:             "min_variance_weights",
		{"analysis", "help:forecast"}:                      "holt_winters",
		{"indicator", "help:moving average"}:               "sma",
	} {
		help.Result = nil
		s.ok(t, call[0], map[string]any{"name": call[1]}, &help)
		if !slices.ContainsFunc(help.Result, func(r struct{ Name string }) bool { return r.Name == want }) {
			t.Errorf("%v finds %+v", call, help.Result)
		}
	}
	s.fails(t, "analysis", map[string]any{"name": "help:zebra"}, "help")
	s.fails(t, "indicator", map[string]any{"name": "help:zebra"}, "help")
}
