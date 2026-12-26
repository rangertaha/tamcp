package lake

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// massive answers like the websockets of Massive. Refused is a subscription
// that the plan doesn't have.
func massive(t *testing.T, refused string, events ...string) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		say := func(status, message string) {
			c.Write(r.Context(), websocket.MessageText, fmt.Appendf(nil, `[{"ev":"status","status":%q,"message":%q}]`, status, message))
		}
		say("connected", "Connected Successfully")
		for {
			_, b, err := c.Read(r.Context())
			if err != nil {
				return
			}
			var m struct{ Action, Params string }
			json.Unmarshal(b, &m)
			switch {
			case m.Action == "auth" && m.Params != "key":
				say("auth_failed", "authentication failed")
			case m.Action == "auth":
				say("auth_success", "authenticated")
			case m.Params == refused:
				say("error", "You don't have access real-time data")
			default:
				say("success", "subscribed to: "+m.Params)
				for _, e := range events {
					if strings.Contains(e, `"ev":"`+strings.TrimSuffix(m.Params, ".*")+`"`) {
						c.Write(r.Context(), websocket.MessageText, []byte("["+e+"]"))
					}
				}
			}
		}
	}))
	t.Cleanup(s.Close)
	return "ws" + strings.TrimPrefix(s.URL, "http")
}

func bar(kind, name, id string, start time.Time, price float64) string {
	return fmt.Sprintf(`{"ev":%q,%q:%q,"v":5.5,"o":%[4]g,"c":%[4]g,"h":%[4]g,"l":%[4]g,"s":%[5]d,"e":%[5]d}`, kind, name, id, price, start.UnixMilli())
}

func until(t *testing.T, x *Live, ok func(LiveStatus) bool) {
	t.Helper()
	for range 200 {
		if ok(x.Status()) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%+v", x.Status())
}

func TestLive(t *testing.T) {
	t.Parallel()
	// 20:30 in New York is the next day in UTC
	evening := time.Date(2025, 1, 3, 1, 30, 0, 0, time.UTC)
	u := massive(t, "", bar("AM", "sym", "MSFT", evening.Add(time.Minute), 3), bar("AM", "sym", "AAPL", evening, 1), bar("AM", "sym", "AAPL", evening.Add(-time.Minute), 2),
		bar("A", "sym", "AAPL", evening, 4), bar("XA", "pair", "BTC-USD", evening, 5), bar("CA", "pair", "EUR/USD", evening, 6),
		fmt.Sprintf(`{"ev":"V","T":"I:SPX","val":5000.5,"t":%d}`, evening.UnixMilli()),
		`{"ev":"AM","sym":"BAD","s":1}`, `{"ev":"AM","sym":"","s":1735867800000}`, `{"ev":"AM","sym":5}`)
	l, _ := Open(t.TempDir())
	o := LiveOptions{Key: "key", URL: u, DelayedURL: u, Delayed: []string{"stocks"}, Feeds: []string{"stocks_minute", "stocks_second", "crypto_minute", "forex_minute", "indices_values", "stocks_minute"}}
	x, err := l.StartLive(o)
	if err != nil {
		t.Fatal(err)
	}
	if len(x.conns) != 4 {
		t.Errorf("stocks need one connection: %v", x.conns)
	}
	until(t, x, func(s LiveStatus) bool {
		n := int64(0)
		for _, f := range s.Feeds {
			n += f.Buffered
		}
		return n == 7
	})
	if _, err := l.StartLive(o); err == nil || !strings.Contains(err.Error(), "another program") {
		t.Error(err)
	}
	if on, _, err := l.LiveElsewhere(); !on || err != nil {
		t.Error(on, err)
	}
	s := x.Stop()
	if s.Error != nil || s.Files != 5 || s.Feeds[0].Written != 3 || s.Feeds[0].Buffered != 0 || s.Feeds[0].Connected {
		t.Fatalf("%+v", s)
	}
	if on, was, err := l.LiveElsewhere(); on || err != nil || was.Files != 5 || len(was.Feeds) != 5 {
		t.Error(on, was, err)
	}
	for q, want := range map[string]string{
		"SELECT ticker, date, window_start, close, volume, transactions FROM stocks_minute ORDER BY ALL": "[[AAPL 2025-01-02 2025-01-03T01:29:00Z 2 5.5 <nil>] [AAPL 2025-01-02 2025-01-03T01:30:00Z 1 5.5 <nil>] [MSFT 2025-01-02 2025-01-03T01:31:00Z 3 5.5 <nil>]]",
		"SELECT ticker, date, close FROM stocks_second":                                                  "[[AAPL 2025-01-02 4]]",
		"SELECT ticker, date, close FROM crypto_minute":                                                  "[[X:BTC-USD 2025-01-03 5]]",
		"SELECT ticker, date, close FROM forex_minute":                                                   "[[C:EUR-USD 2025-01-03 6]]",
		"SELECT ticker, date, value FROM us_indices_values":                                              "[[I:SPX 2025-01-02 5000.5]]",
		"SELECT typeof(transactions) FROM crypto_minute":                                                 "[[BIGINT]]",
		"SELECT typeof(volume) FROM forex_minute":                                                        "[[DOUBLE]]",
	} {
		if r := query(t, l, q); fmt.Sprint(r.Rows) != want {
			t.Errorf("%s: %v", q, r.Rows)
		}
	}
	if r, err := l.Verify(context.Background(), true); err != nil || len(r.Issues) != 0 || r.Rows != 7 {
		t.Errorf("%+v %v", r, err)
	}
}

// The flat file of a day replaces the rows of a feed, and after it nothing is
// added to the day.
func TestLiveGivesWayToTheFlatFile(t *testing.T) {
	t.Parallel()
	day := "2025-01-02"
	at := time.Date(2025, 1, 2, 15, 0, 0, 0, time.UTC)
	u := massive(t, "", bar("AM", "sym", "AAPL", at, 1))
	dir := t.TempDir()
	write(t, filepath.Join(dir, "us_stocks_sip/minute_aggs_v1/2025/01", day+".csv.gz"),
		fmt.Sprintf("ticker,volume,open,close,high,low,window_start,transactions\nAAPL,1,7,7,7,7,%d,3\nSPY,1,8,8,8,8,%[1]d,3\n", at.UnixNano()))
	l, _ := Open(t.TempDir())
	s := &Syncer{Lake: l, Source: &Source{Endpoint: "file://" + dir}, MemoryMB: 512, Jobs: 1}
	run := func() LiveStatus {
		x, err := l.StartLive(LiveOptions{Key: "key", URL: u, Feeds: []string{"stocks_minute"}})
		if err != nil {
			t.Fatal(err)
		}
		until(t, x, func(s LiveStatus) bool { return s.Feeds[0].Buffered == 1 })
		return x.Stop()
	}
	count := func() string {
		return fmt.Sprint(query(t, l, "SELECT count(*), sum(close), sum(transactions)::BIGINT FROM stocks_minute").Rows)
	}
	run()
	run()
	if got := count(); got != "[[2 2 <nil>]]" {
		t.Error(got)
	}
	d, _ := FindDataset("stocks_minute")
	if plan, err := s.Plan(context.Background(), d, day, day, false); err != nil || plan.FilesToFetch != 1 {
		t.Errorf("%+v %v", plan, err)
	}
	download(t, s, "stocks_minute", day, day)
	if got := count(); got != "[[2 15 6]]" {
		t.Error(got)
	}
	if st := run(); st.Feeds[0].Skipped != 1 || st.Files != 0 {
		t.Errorf("%+v", st)
	}
	if got := count(); got != "[[2 15 6]]" {
		t.Error(got)
	}
	// a table that is only live has nothing to download
	d, _ = FindDataset("stocks_second")
	if plan, err := s.Plan(context.Background(), d, day, day, false); err != nil || plan.FilesToFetch != 0 {
		t.Errorf("%+v %v", plan, err)
	}
}

// Rows and downloads at the same time never leave both in a day.
func TestLiveAndDownloadTogether(t *testing.T) {
	t.Parallel()
	l, _ := Open(t.TempDir())
	part := func(dir string) string {
		os.MkdirAll(dir, 0o755)
		p := filepath.Join(dir, "part-00000.parquet")
		os.WriteFile(p, []byte("x"), 0o644)
		return p
	}
	for i := range 40 {
		day := fmt.Sprintf("2025-01-%02d", i%28+1)
		table := fmt.Sprintf("t%d", i/28)
		done := make(chan bool)
		go func() {
			for j := range 10 {
				l.appendDay(context.Background(), part(filepath.Join(l.tmpDir(), "a", fmt.Sprint(i, "-", j))), fmt.Sprintf("live-%d.parquet", j), table, day, 1, 1)
			}
			close(done)
		}()
		staging := filepath.Join(l.tmpDir(), "b", fmt.Sprint(i))
		part(staging)
		if err := l.commit(context.Background(), staging, table, day, Entry{Key: "flat", Rows: 1}); err != nil {
			t.Fatal(err)
		}
		<-done
		if f := parquetFiles(l.dayDir(table, day)); len(f) != 1 || filepath.Base(f[0]) != "part-00000.parquet" {
			t.Fatal(f)
		}
	}
}

func TestLiveKeepsRowsItCannotWrite(t *testing.T) {
	t.Parallel()
	u := massive(t, "", bar("XA", "pair", "BTC-USD", time.Date(2025, 1, 2, 15, 0, 0, 0, time.UTC), 1))
	l, _ := Open(t.TempDir())
	x, err := l.StartLive(LiveOptions{Key: "key", URL: u, Feeds: []string{"crypto_minute"}, Flush: 300 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer x.Stop()
	block := filepath.Join(l.TablesDir(), "crypto_minute")
	os.MkdirAll(l.TablesDir(), 0o755)
	if err := os.WriteFile(block, nil, 0o644); err != nil {
		t.Skip("the first write was faster")
	}
	until(t, x, func(s LiveStatus) bool { return s.Error != nil && s.Feeds[0].Buffered == 1 && s.Feeds[0].Written == 0 })
	os.Remove(block)
	until(t, x, func(s LiveStatus) bool { return s.Error == nil && s.Feeds[0].Buffered == 0 && s.Feeds[0].Written == 1 })
}

func TestLiveErrors(t *testing.T) {
	t.Parallel()
	u := massive(t, "A.*", bar("AM", "sym", "AAPL", time.Date(2025, 1, 2, 15, 0, 0, 0, time.UTC), 1))
	l, _ := Open(t.TempDir())
	start := func(o LiveOptions) *Live {
		t.Helper()
		x, err := l.StartLive(o)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		x.Ready(ctx)
		return x
	}
	// a feed that is refused doesn't stop the other
	x := start(LiveOptions{Key: "key", URL: u, Feeds: []string{"stocks_second", "stocks_minute"}})
	s := x.Status()
	x.Stop()
	if s.Feeds[0].Connected || !strings.Contains(*s.Feeds[0].LastError, `Add "stocks" to delayed`) || !s.Feeds[1].Connected || s.Feeds[1].LastError != nil {
		t.Errorf("%+v", s)
	}
	x = start(LiveOptions{Key: "secret", URL: u, Feeds: []string{"crypto_minute"}})
	s = x.Stop()
	if e := *s.Feeds[0].LastError; !strings.Contains(e, "apikey") || strings.Contains(e, "secret") {
		t.Error(e)
	}
	x = start(LiveOptions{Key: "key", URL: "ws://127.0.0.1:1", Feeds: []string{"crypto_minute"}})
	if s = x.Stop(); !strings.Contains(*s.Feeds[0].LastError, "can't connect") {
		t.Error(*s.Feeds[0].LastError)
	}
	// no data for too long
	x = &Live{lake: l, o: LiveOptions{Key: "key"}, feeds: []Feed{feeds[2]}, buffer: map[liveDay][]liveRow{}, status: LiveStatus{Feeds: []FeedStatus{{URL: u}}}}
	x.o.Log = func(string) {}
	if got, err := x.session(context.Background(), []int{0}, 300*time.Millisecond); got || err == nil || !strings.Contains(err.Error(), "no data") {
		t.Error(got, err)
	}
	for _, o := range []LiveOptions{{Feeds: []string{"crypto_minute"}}, {Key: "key"}, {Key: "key", Feeds: []string{"nothing"}}} {
		if _, err := l.StartLive(o); err == nil {
			t.Errorf("%+v works", o)
		}
	}
	if !slices.IsSorted([]string{feeds[0].day(time.Date(2025, 7, 1, 3, 59, 0, 0, time.UTC).UnixNano()), feeds[0].day(time.Date(2025, 7, 1, 4, 0, 0, 0, time.UTC).UnixNano())}) ||
		feeds[0].day(time.Date(2025, 7, 1, 3, 59, 0, 0, time.UTC).UnixNano()) != "2025-06-30" || feeds[2].day(time.Date(2025, 7, 1, 3, 59, 0, 0, time.UTC).UnixNano()) != "2025-07-01" {
		t.Error("the days are wrong")
	}
}
