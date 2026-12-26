package lake

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/rangertaha/tamcp/internal/tools/indicators/all"
)

// mirror writes days of bars the way the flat files have them. Every ticker
// has a price that can be worked out from the day.
func mirror(t *testing.T, days []string) string {
	t.Helper()
	dir := t.TempDir()
	for i, day := range days {
		ts, _ := time.Parse(DayFormat, day)
		var b strings.Builder
		b.WriteString("ticker,volume,open,close,high,low,window_start,transactions\n")
		for _, k := range []struct {
			t    string
			base float64
		}{{"SPY", 400}, {"MSFT", 200}, {"AAPL", 100}} {
			c := k.base * (1 + 0.1*math.Sin(float64(i)/3+k.base))
			fmt.Fprintf(&b, "%s,%d,%.4f,%.4f,%.4f,%.4f,%d,%d\n", k.t, 1000000*(i+1), c-1, c, c+2, c-2, ts.Add(5*time.Hour).UnixNano(), 100+i)
		}
		write(t, filepath.Join(dir, "us_stocks_sip/day_aggs_v1", day[:4], day[5:7], day+".csv.gz"), b.String())
	}
	return dir
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := gzip.NewWriter(f)
	z.Write([]byte(text))
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func weekdays(from string, n int) []string {
	d, _ := time.Parse(DayFormat, from)
	var out []string
	for ; len(out) < n; d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			out = append(out, d.Format(DayFormat))
		}
	}
	return out
}

func synced(t *testing.T, days []string) (*Lake, *Syncer) {
	t.Helper()
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Syncer{Lake: l, Source: &Source{Endpoint: "file://" + mirror(t, days)}, MemoryMB: 512, Jobs: 3}
	download(t, s, "stocks_day", days[0], days[len(days)-1])
	return l, s
}

func download(t *testing.T, s *Syncer, table, from, to string) *Progress {
	t.Helper()
	d, err := FindDataset(table)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.Plan(context.Background(), d, from, to, false)
	if err != nil {
		t.Fatal(err)
	}
	p := &Progress{}
	if err := s.Run(context.Background(), plan, p); err != nil {
		t.Fatal(err, p.Errors())
	}
	return p
}

func query(t *testing.T, l *Lake, q string) Result {
	t.Helper()
	r, err := NewEngine(l, Options{MemoryMB: 512}).Query(context.Background(), q, 1000)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return r
}

func TestDownloadAndQuery(t *testing.T) {
	t.Parallel()
	days := weekdays("2025-01-02", 5)
	l, s := synced(t, days)
	r := query(t, l, "SELECT ticker, date, window_start, close, transactions FROM stocks_day WHERE ticker = 'AAPL' ORDER BY date")
	if r.RowCount != 5 || r.Rows[0][1] != "2025-01-02" || r.Rows[0][2] != "2025-01-02T05:00:00Z" || r.Rows[4][4] != int64(104) {
		t.Fatalf("%+v", r)
	}
	d, _ := FindDataset("stocks_day")
	plan, err := s.Plan(context.Background(), d, days[0], days[4], false)
	if err != nil || plan.FilesToFetch != 0 || plan.FilesUpToDate != 5 {
		t.Fatalf("%+v %v", plan, err)
	}
	// a lost day is a gap again
	os.RemoveAll(l.dayDir("stocks_day", days[1]))
	os.RemoveAll(l.dayDir("stocks_day", days[2]))
	plan, _ = s.Plan(context.Background(), d, days[0], days[4], false)
	if !slices.Equal(plan.Missing, []string{days[1] + " to " + days[2]}) {
		t.Fatal(plan.Missing)
	}
	rep, err := l.Verify(context.Background(), true)
	if err != nil || len(rep.Issues) != 2 || rep.Issues[0].Kind != "missing" || rep.Rows != 9 {
		t.Fatalf("%+v %v", rep, err)
	}
	if left, _ := os.ReadDir(filepath.Join(l.tmpDir(), "stocks_day")); len(left) != 0 {
		t.Error("the download left files in tmp")
	}
}

func TestQueriesCanOnlyReadTheLake(t *testing.T) {
	t.Parallel()
	l, _ := synced(t, weekdays("2025-01-02", 1))
	e := NewEngine(l, Options{MemoryMB: 512})
	secret := filepath.Join(t.TempDir(), "secret.csv")
	os.WriteFile(secret, []byte("a\n1\n"), 0o600)
	target := l.dayDir("stocks_day", "2025-01-02") + "/part-00000.parquet"
	for _, q := range []string{
		"", ";", "SELECT 1; SELECT 2", "DROP VIEW stocks_day", "CREATE TABLE x AS SELECT 1",
		"COPY (SELECT 1) TO '" + target + "'", "SET enable_external_access=true", "SELECT 1; SET threads=1",
		"SELECT * FROM read_csv('" + secret + "')", "SELECT * FROM '" + secret + "'", "SELECT * FROM read_text('" + secret + "')",
		"SELECT * FROM read_text('" + l.TablesDir() + "/../../../../../../../../etc/hostname')",
		"ATTACH '" + secret + "' AS s", "INSTALL httpfs", "LOAD httpfs", "PRAGMA version", "INSERT INTO stocks_day SELECT * FROM stocks_day",
		"SELECT 1) TO '" + target + "' (FORMAT csv); --", "SELECT * FROM query('DROP VIEW stocks_day')",
		"SELECT * FROM 'https://example.com/x.csv'", "EXPORT DATABASE '" + l.root + "'", "CALL pragma_version()",
	} {
		if r, err := e.Query(context.Background(), q, 10); err == nil {
			t.Errorf("%q ran: %v", q, r.Rows)
		}
		if _, err := e.Export(context.Background(), q, "x.csv"); err == nil {
			t.Errorf("%q was exported", q)
		}
	}
	for _, name := range []string{"../x.csv", "/tmp/x.csv", "x.txt", "", ".csv", `a\b.csv`, "x'.exe"} {
		if p, err := e.Export(context.Background(), "SELECT 1", name); err == nil {
			t.Errorf("export to %q wrote %s", name, p)
		}
	}
	if n := query(t, l, "SELECT count(*) FROM stocks_day").Rows[0][0]; n != int64(3) {
		t.Error("the table changed", n)
	}
	p, err := e.Export(context.Background(), "SELECT 1 AS a -- note", "it's.csv")
	if b, _ := os.ReadFile(p); err != nil || string(b) != "a\n1\n" {
		t.Errorf("%q %v", b, err)
	}
}

func TestResults(t *testing.T) {
	t.Parallel()
	l, _ := synced(t, weekdays("2025-01-02", 1))
	r := query(t, l, `SELECT 'nan'::DOUBLE AS n, 'inf'::DOUBLE AS i, 1.5::DECIMAL(9,2) AS d, 5::HUGEINT AS h, [1, 2] AS l,
		{'a': 1.5} AS s, MAP {'k': 2} AS m, make_timestamp_ns(1)::TIMESTAMPTZ_NS AS t, DATE '2025-01-02' AS day, NULL AS z,
		INTERVAL 1 DAY AS v, '00000000-0000-0000-0000-000000000001'::UUID AS u, 'x'::BLOB AS b, sum(1) AS total -- the end`)
	b, err := json.Marshal(r.Rows)
	want := `[[null,null,1.5,5,[1,2],{"a":1.5},{"k":2},"1970-01-01T00:00:00.000000001Z","2025-01-02",null,"0 months 1 days 0s","00000000-0000-0000-0000-000000000001","x",1]]`
	if err != nil || string(b) != want {
		t.Errorf("%s %v", b, err)
	}
	e := NewEngine(l, Options{MemoryMB: 512})
	r, err = e.Query(context.Background(), "SELECT * FROM range(100) t(x) ORDER BY x DESC", 3)
	if err != nil || !r.Truncated || r.RowCount != 3 || r.Rows[0][0] != int64(99) || r.CSV() != "x\n99\n98\n97\n" {
		t.Errorf("%+v %v", r, err)
	}
	if _, err = NewEngine(l, Options{MemoryMB: 512, Timeout: time.Nanosecond}).Query(context.Background(), "SELECT 1", 3); err == nil || !strings.Contains(err.Error(), "try again") {
		t.Error("no message for a slow start:", err)
	}
	e.opts.Timeout = 300 * time.Millisecond
	if _, err = e.Query(context.Background(), "SELECT sum(a.range * b.range) FROM range(10000000) a, range(1000000) b", 3); err == nil || !strings.Contains(err.Error(), "longer") {
		t.Error("no timeout:", err)
	}
	e.opts.Timeout = time.Minute
	if _, err = e.Query(context.Background(), "SELECT nope FROM stocks_day", 3); err == nil || strings.Contains(err.Error(), "LINE") {
		t.Error(err)
	}
}

// Files of datasets without a fixed schema: the first file decides, times come
// in different units, and a broken day doesn't stop the others.
func TestConversion(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	at := func(day string) string {
		return filepath.Join(dir, "global_crypto/trades_v1", day[:4], day[5:7], day+".csv.gz")
	}
	write(t, at("2025-01-01"), "ticker,Price,conditions,extra,participant_timestamp\nX:B,1,\"1,2\",5,1735689600000\nX:A,2,,6,1735689600001\n")
	write(t, at("2025-01-02"), "ticker,price,conditions,extra,participant_timestamp\nX:C,1.25,7,6.5,1735776000000000123\nX:C,3,7,,9223372036854775807\n")
	write(t, at("2025-01-03"), "ticker,price,conditions,extra,participant_timestamp\nX:C,abc,7,6.5,1735776000000000123\n")
	write(t, at("2025-01-04"), "ticker,price,conditions,extra,participant_timestamp\n")
	l, _ := Open(t.TempDir())
	s := &Syncer{Lake: l, Source: &Source{Endpoint: "file://" + dir}, MemoryMB: 512, Jobs: 1}
	d, _ := FindDataset("crypto_trades")
	plan, err := s.Plan(context.Background(), d, "2024-12-01", "2025-02-01", false)
	if err != nil {
		t.Fatal(err)
	}
	p := &Progress{}
	if err := s.Run(context.Background(), plan, p); err == nil || p.Failed.Load() != 1 || !strings.HasPrefix(p.Errors()[0], "2025-01-03: ") {
		t.Fatal(err, p.Errors())
	}
	r := query(t, l, "SELECT ticker, price, conditions, extra, participant_timestamp FROM crypto_trades ORDER BY date, price")
	b, _ := json.Marshal(r.Rows)
	want := `[["X:B",1,"1,2",5,"2025-01-01T00:00:00Z"],["X:A",2,null,6,"2025-01-01T00:00:00.001Z"],["X:C",1.25,"7",6.5,"2025-01-02T00:00:00.000000123Z"],["X:C",3,"7",null,null]]`
	if string(b) != want {
		t.Errorf("got  %s\nwant %s", b, want)
	}
	plan, _ = s.Plan(context.Background(), d, "2025-01-01", "2025-02-01", false)
	if !slices.Equal(plan.Missing, []string{"2025-01-03"}) {
		t.Error(plan.Missing)
	}
}

// The example of the AWS documentation, "GET Object".
func TestSignature(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest("GET", "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	req.Header.Set("Range", "bytes=0-9")
	at, _ := time.Parse(time.RFC3339, "2013-05-24T00:00:00Z")
	sign(req, "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", at)
	want := "Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if got := req.Header.Get("Authorization"); !strings.HasSuffix(got, want) {
		t.Error(got)
	}
}

func TestBucket(t *testing.T) {
	t.Parallel()
	day := "us_stocks_sip/day_aggs_v1/2025/01/2025-01-02.csv.gz"
	path := filepath.Join(t.TempDir(), "x.csv.gz")
	write(t, path, "ticker,volume,open,close,high,low,window_start,transactions\nA,1,2,3,4,1,1735794000000000000,5\n")
	body, _ := os.ReadFile(path)
	var gets atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Authorization"), "Credential=key/") {
			w.WriteHeader(403)
			return
		}
		switch {
		case r.URL.Path == "/flat" && r.URL.Query().Get("continuation-token") == "":
			fmt.Fprint(w, `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>a+b/c=</NextContinuationToken><Contents><Key>us_stocks_sip/day_aggs_v1/2025/01/readme.txt</Key></Contents></ListBucketResult>`)
		case r.URL.Path == "/flat" && r.URL.Query().Get("continuation-token") == "a+b/c=":
			fmt.Fprintf(w, `<ListBucketResult><Contents><Key>%s</Key><Size>%d</Size><ETag>"e"</ETag></Contents><Contents><Key>us_stocks_sip/day_aggs_v1/2025/01/2025-01-03.csv.gz</Key><Size>9</Size><ETag>"e"</ETag></Contents></ListBucketResult>`, day, len(body))
		case r.URL.Path == "/flat/"+day:
			if r.Header.Get("If-Match") != `"e"` {
				t.Error("no If-Match")
			}
			if gets.Add(1) == 1 { // the connection drops
				w.Header().Set("Content-Length", fmt.Sprint(len(body)))
				w.Write(body[:20])
				return
			}
			if r.Header.Get("Range") != "bytes=20-" {
				t.Error("range", r.Header.Get("Range"))
			}
			w.WriteHeader(206)
			w.Write(body[20:])
		default:
			w.WriteHeader(403)
			fmt.Fprint(w, "<Error><Code>AccessDenied</Code></Error>")
		}
	}))
	defer srv.Close()
	l, _ := Open(t.TempDir())
	src := &Source{Endpoint: srv.URL, Bucket: "flat", AccessKey: "key", SecretKey: "s"}
	s := &Syncer{Lake: l, Source: src, MemoryMB: 512, Jobs: 2}
	d, _ := FindDataset("stocks_day")
	plan, err := s.Plan(context.Background(), d, "2025-01-01", "2025-01-31", false)
	if err != nil || plan.FilesToFetch != 2 {
		t.Fatalf("%+v %v", plan, err)
	}
	p := &Progress{}
	if err := s.Run(context.Background(), plan, p); err == nil || p.Files.Load() != 1 || !strings.Contains(p.Errors()[0], "plan") {
		t.Fatal(err, p.Errors())
	}
	if r := query(t, l, "SELECT close FROM stocks_day"); r.RowCount != 1 || r.Rows[0][0] != 3.0 {
		t.Error(r)
	}
	src.AccessKey = ""
	if _, err := s.Plan(context.Background(), d, "2025-01-01", "2025-01-31", false); err == nil || !strings.Contains(err.Error(), "access_key") {
		t.Error(err)
	}
}

func TestManifestKeepsEveryUpdate(t *testing.T) {
	t.Parallel()
	l, _ := Open(t.TempDir())
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 20 {
				if err := l.update(func(m *Manifest) error {
					if m.Tables["t"] == nil {
						m.Tables["t"] = map[string]Entry{}
					}
					m.Tables["t"][fmt.Sprintf("2025-%02d-%02d", i+1, j+1)] = Entry{Rows: 1}
					return nil
				}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	if m, err := l.Manifest(); err != nil || len(m.Tables["t"]) != 160 {
		t.Error(len(m.Tables["t"]), err)
	}
}
