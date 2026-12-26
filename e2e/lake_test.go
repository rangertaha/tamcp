//go:build e2e

package e2e

import (
	"compress/gzip"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type jobs struct {
	Jobs []struct {
		ID       string `json:"job_id"`
		State    string
		DaysDone int `json:"days_done"`
		Error    string
	}
	Notes []string
}

// wait asks for the status until no job is running.
func (s *server) wait(t *testing.T, tool string) jobs {
	t.Helper()
	for range 300 {
		var out jobs
		s.ok(t, tool, map[string]any{}, &out)
		running := false
		for _, j := range out.Jobs {
			running = running || j.State == "running"
		}
		if !running {
			return out
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal(tool, "is still running")
	return jobs{}
}

type table struct {
	Result struct {
		Columns  []string
		Rows     [][]any
		RowCount int `json:"row_count"`
	}
	File string
}

func TestLake(t *testing.T) {
	t.Parallel()
	mirror := t.TempDir()
	day := time.Date(2025, 1, 6, 0, 0, 0, 0, time.UTC)
	for i := range 12 { // Monday to Friday, two weeks and two days
		if d := day.AddDate(0, 0, i); d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			dir := filepath.Join(mirror, "us_stocks_sip/day_aggs_v1/2025/01")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(filepath.Join(dir, d.Format("2006-01-02")+".csv.gz"))
			if err != nil {
				t.Fatal(err)
			}
			z := gzip.NewWriter(f)
			fmt.Fprintln(z, "ticker,volume,open,close,high,low,window_start,transactions")
			for j, n := range []string{"AAPL", "SPY"} {
				p := float64(100*(j+1) + i)
				fmt.Fprintf(z, "%s,1000000,%g,%g,%g,%g,%d,10\n", n, p, p+1, p+2, p-1, d.Add(5*time.Hour).UnixNano())
			}
			z.Close()
			f.Close()
		}
	}
	s := start(t, fmt.Sprintf("tool \"lake\" {\n enabled = true\n max_rows = 50\n s3 {\n  endpoint = %q\n }\n}\n", "file://"+mirror))

	var list struct {
		Tables []struct {
			Name string
			Days int
			Rows int
		}
		Hint string
	}
	s.ok(t, "list_datasets", map[string]any{}, &list)
	if len(list.Tables) != 0 || list.Hint == "" {
		t.Errorf("an empty lake has %+v", list)
	}
	var remote struct {
		Datasets []struct {
			Table   string
			Allowed bool
		}
	}
	s.ok(t, "list_remote_datasets", map[string]any{}, &remote)
	for _, d := range remote.Datasets {
		if d.Allowed != (d.Table != "stocks_trades" && !strings.HasSuffix(d.Table, "_trades") && !strings.HasSuffix(d.Table, "_quotes") && d.Table != "us_indices_values") {
			t.Errorf("%s is allowed: %v", d.Table, d.Allowed)
		}
	}

	days := map[string]any{"dataset": "stocks_day", "from": "2025-01-06", "to": "2025-01-14"}
	var plan struct {
		Fetch int `json:"files_to_fetch"`
	}
	if s.ok(t, "sync_plan", days, &plan); plan.Fetch != 7 {
		t.Error("the plan is", plan)
	}
	s.ok(t, "sync_start", days, &jobs{})
	if j := s.wait(t, "sync_status"); len(j.Jobs) != 1 || j.Jobs[0].State != "done" || j.Jobs[0].DaysDone != 7 {
		t.Fatalf("the download is %+v", j)
	}
	var gaps struct {
		Tables []struct {
			Fetch int `json:"files_to_fetch"`
		}
	}
	to := map[string]any{"to": "2025-01-17"}
	if s.ok(t, "find_gaps", to, &gaps); len(gaps.Tables) != 1 || gaps.Tables[0].Fetch != 3 {
		t.Errorf("the gaps are %+v", gaps)
	}
	var started jobs
	s.ok(t, "backfill_start", to, &started)
	s.wait(t, "sync_status")
	var canceled struct{ State string }
	if s.ok(t, "sync_cancel", map[string]any{"job_id": started.Jobs[0].ID}, &canceled); canceled.State != "done" {
		t.Error("the job is", canceled.State)
	}
	if s.ok(t, "list_datasets", map[string]any{}, &list); len(list.Tables) != 1 || list.Tables[0].Days != 10 || list.Tables[0].Rows != 20 {
		t.Errorf("the lake has %+v", list)
	}

	var described struct{ Columns []struct{ Name string } }
	if s.ok(t, "describe_table", map[string]any{"table": "stocks_day"}, &described); len(described.Columns) < 8 {
		t.Errorf("%+v", described)
	}
	var out table
	s.ok(t, "query", map[string]any{"sql": "SELECT ticker, max(close) AS top FROM stocks_day WHERE date >= DATE '2025-01-01' GROUP BY ticker ORDER BY ticker"}, &out)
	if fmt.Sprint(out.Result.Rows) != "[[AAPL 112] [SPY 212]]" {
		t.Error(out.Result.Rows)
	}
	s.ok(t, "query", map[string]any{"sql": "SELECT * FROM stocks_day", "export": "all.csv"}, &out)
	if b, err := os.ReadFile(ours(out.File)); err != nil || strings.Count(string(b), "\n") != 21 {
		t.Errorf("%s: %v", out.File, err)
	}
	for _, sql := range []string{"DELETE FROM stocks_day", "SELECT * FROM read_csv('/etc/passwd')", "SELECT * FROM nothing"} {
		if res := s.call(t, "query", map[string]any{"sql": sql}); !res.IsError {
			t.Errorf("%s works: %s", sql, text(res))
		}
	}
	bars := table{}
	s.ok(t, "get_bars", map[string]any{"tickers": []string{"aapl"}, "indicators": []string{"sma(close, 2)"}, "from": "2025-01-16"}, &bars)
	if r := bars.Result; r.RowCount != 2 || fmt.Sprint(r.Rows[1][len(r.Columns)-1]) != "111.5" {
		t.Errorf("%+v", r)
	}
	found := table{}
	if s.ok(t, "screen", map[string]any{"conditions": []string{"close > sma(close, 5)", "close < 150"}}, &found); found.Result.RowCount != 1 {
		t.Errorf("%+v", found)
	}
	var market struct{ Date string }
	if s.ok(t, "market_overview", map[string]any{}, &market); market.Date != "2025-01-17" {
		t.Error(market)
	}
	var analysis struct{ Stats []struct{ Ticker string } }
	if s.ok(t, "analyze_tickers", map[string]any{"tickers": []string{"AAPL"}}, &analysis); len(analysis.Stats) != 1 {
		t.Error(analysis)
	}
	if res := s.call(t, "find_tickers", map[string]any{"query": "apple"}); !res.IsError || !strings.Contains(text(res), "sync_start") {
		t.Error(text(res))
	}

	copied := map[string]any{"dir": theirs(filepath.Join(s.dir, "copy"))}
	var copying struct {
		Days int `json:"days_to_copy"`
	}
	if s.ok(t, "export_plan", copied, &copying); copying.Days != 10 {
		t.Error(copying)
	}
	s.ok(t, "export_start", copied, &started)
	if j := s.wait(t, "export_status"); j.Jobs[0].State != "done" || j.Jobs[0].DaysDone != 10 {
		t.Errorf("%+v", j)
	}
	s.ok(t, "export_cancel", map[string]any{"job_id": started.Jobs[0].ID}, &canceled)
	var report struct {
		Days   int
		Issues []any
	}
	if s.ok(t, "verify_lake", map[string]any{"deep": true}, &report); report.Days != 10 || len(report.Issues) != 0 {
		t.Errorf("%+v", report)
	}
	var doctor struct {
		OK     bool
		Checks []any
	}
	if s.ok(t, "doctor", map[string]any{}, &doctor); len(doctor.Checks) < 4 {
		t.Errorf("%+v", doctor)
	}
	if res := s.call(t, "sync_start", map[string]any{"dataset": "stocks_trades", "from": "2025-01-06"}); res.IsError && !strings.Contains(text(res), "allow_tick_data") {
		t.Error(text(res))
	}
}

// Without allow_sync an agent can read, but not download.
func TestLakeWithoutSync(t *testing.T) {
	t.Parallel()
	s := start(t, "tool \"lake\" {\n enabled = true\n allow_sync = false\n}\n")
	list, err := s.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, tool := range list.Tools {
		have[tool.Name] = true
	}
	if !have["query"] || !have["sync_plan"] || have["sync_start"] || have["backfill_start"] {
		t.Error(have)
	}
}

// Only the tools that read are there for a bucket, and the server starts
// without a connection.
func TestLakeInBucket(t *testing.T) {
	t.Parallel()
	bucket := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/b" {
			fmt.Fprint(w, "<ListBucketResult></ListBucketResult>")
			return
		}
		w.WriteHeader(404)
	}))
	s := start(t, fmt.Sprintf("tool \"lake\" {\n enabled = true\n url = \"gs://b/x\"\n bucket {\n  endpoint = %q\n  anonymous = true\n }\n}\n", bucket.URL))
	list, err := s.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, tool := range list.Tools {
		have[tool.Name] = true
	}
	if !have["query"] || !have["export_start"] || have["sync_plan"] || have["sync_start"] || have["find_gaps"] {
		t.Error(have)
	}
	var report struct{ Tables int }
	s.ok(t, "verify_lake", map[string]any{}, &report)
	bucket.Close()
}
