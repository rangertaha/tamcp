package lake

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

// The examples of the API documentation have to fit the tables, without
// losing a value.
func TestDocumentedExamples(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("testdata/rest_examples.json")
	if err != nil {
		t.Fatal(err)
	}
	var examples map[string]json.RawMessage
	if err := json.Unmarshal(b, &examples); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		fmt.Fprintf(w, `{"results": %s}`, examples[name])
	}))
	defer srv.Close()
	l, _ := Open(t.TempDir())
	e := NewEngine(l, Options{MemoryMB: 512})
	today := Today().Format(DayFormat)
	seen := 0
	for _, d := range Datasets() {
		if examples[d.Table] == nil {
			if d.rest != nil && d.Table != "news" && d.Table != "tickers" {
				t.Error("no example for", d.Table)
			}
			continue
		}
		seen++
		s := &Syncer{Lake: l, REST: &REST{URL: srv.URL + "/" + d.Table, Key: "k"}, MemoryMB: 512}
		s.REST.next = Today().AddDate(-1, 0, 0)
		download(t, s, d.Table, today, today)
		var want []map[string]any
		json.Unmarshal(examples[d.Table], &want)
		r, err := e.Query(context.Background(), "SELECT * FROM "+d.Table, 1000)
		if err != nil || r.RowCount != len(want) {
			t.Fatalf("%s has %d rows, not %d: %v", d.Table, r.RowCount, len(want), err)
		}
		for _, row := range want {
			for c, v := range row {
				if c == "date" {
					c = "event_date"
				}
				i := slices.Index(r.Columns, c)
				if i < 0 {
					t.Errorf("%s has no column %s", d.Table, c)
				} else if v != nil && !slices.ContainsFunc(r.Rows, func(x []any) bool { return x[i] != nil }) {
					t.Errorf("%s lost %s = %v", d.Table, c, v)
				}
			}
		}
	}
	if seen != 45 {
		t.Error("tested", seen)
	}
}

func TestREST(t *testing.T) {
	t.Parallel()
	refused := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(401)
			return
		}
		switch {
		case r.URL.Path == "/v2/reference/news":
			if refused++; refused == 1 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(429)
				return
			}
			day := q.Get("published_utc.gte")
			if q.Get("cursor") == "2" {
				fmt.Fprint(w, `{"results": [{"id": "b", "published_utc": "2025-01-02T10:00:00Z", "title": "later"}, {"id": "a", "published_utc": "2025-01-02T09:00:00Z"}]}`)
			} else if day == "2025-01-02T00:00:00Z" && q.Get("published_utc.lt") == "2025-01-03T00:00:00Z" {
				fmt.Fprintf(w, `{"next_url": "%s/v2/reference/news?cursor=2", "results": [{"id": "a", "published_utc": "2025-01-02T09:00:00.5Z", "title": "it's", "publisher": {"name": "P"},
					"tickers": ["AAPL", "MSFT"], "insights": [{"ticker": "AAPL", "sentiment": "positive", "sentiment_reasoning": "r"}]}]}`, srv.URL)
			} else {
				fmt.Fprint(w, `{"results": []}`)
			}
		case r.URL.Path == "/v3/reference/tickers":
			rows := map[string]string{
				"stocks true":  `{"ticker": "META", "name": "Meta Platforms", "market": "stocks", "type": "CS", "active": true}, {"ticker": "METW", "name": "Meta 100% Fund", "market": "stocks", "type": "ETF", "active": true}`,
				"stocks false": `{"ticker": "META", "name": "Old ETF", "market": "stocks", "active": false, "delisted_utc": "2022-01-31T00:00:00Z"}, {"ticker": "GONE", "name": "Gone Inc", "market": "stocks", "active": false, "delisted_utc": "2022-01-31T00:00:00Z"}`,
				"fx true":      `{"ticker": "C:EURUSD", "name": "Euro", "market": "fx", "active": true, "currency_symbol": "USD"}`, "indices true": `{"ticker": "I:SPX", "name": "S&P 500", "market": "indices", "active": true}`,
				"crypto true": `{"ticker": "X:BTCUSD", "name": "Bitcoin - US Dollar", "market": "crypto", "active": true, "currency_symbol": "usd"}`,
			}[q.Get("market")+" "+q.Get("active")]
			fmt.Fprintf(w, `{"results": [%s]}`, rows)
		case r.URL.Path == "/stocks/v1/splits":
			fmt.Fprint(w, `{"results": [{"id": "a", "ticker": "X", "split_to": {"odd": 1}}]}`)
		case r.URL.Path == "/stocks/v1/dividends":
			fmt.Fprint(w, `{"next_url": "http://example.com/steal", "results": []}`)
		default:
			w.WriteHeader(403)
		}
	}))
	defer srv.Close()
	l, _ := Open(t.TempDir())
	s := &Syncer{Lake: l, REST: &REST{URL: srv.URL, Key: "k"}, MemoryMB: 512, Jobs: 2}
	download(t, s, "news", "2025-01-01", "2025-01-02")
	r := query(t, l, "SELECT id, title, published_utc, publisher_name, tickers, insights[1].sentiment FROM news ORDER BY id")
	b, _ := json.Marshal(r.Rows)
	if want := `[["a","it's","2025-01-02T09:00:00.5Z","P",["AAPL","MSFT"],"positive"],["b","later","2025-01-02T10:00:00Z",null,null,null]]`; string(b) != want {
		t.Errorf("%s", b)
	}
	// a day without news isn't asked for again
	d, _ := FindDataset("news")
	if p, _ := s.Plan(context.Background(), d, "2025-01-01", "2025-01-02", false); p.FilesToFetch != 0 {
		t.Error(p.Missing)
	}
	if v, err := l.Verify(context.Background(), true); err != nil || len(v.Issues) != 0 {
		t.Error(v, err)
	}

	// an old list is replaced
	old := l.dayDir("tickers", "2025-01-01")
	os.MkdirAll(old, 0o755)
	os.WriteFile(old+"/part-00000.parquet", nil, 0o644)
	l.update(func(m *Manifest) error {
		m.Tables["tickers"] = map[string]Entry{"2025-01-01": {Key: "reference/tickers/2025-01-01"}}
		return nil
	})
	download(t, s, "tickers", "2025-01-01", "2025-01-01")
	if days := l.Days("tickers"); !slices.Equal(days, []string{Today().Format(DayFormat)}) {
		t.Error(days)
	}
	e := NewEngine(l, Options{MemoryMB: 512})
	for _, c := range []struct {
		q, market string
		delisted  bool
		want      string
	}{
		{"meta", "", false, "META METW"}, {"meta platforms", "", false, "META"}, {"btc", "", false, "X:BTC-USD"}, {"BTC/USD", "crypto", false, "X:BTC-USD"},
		{"gone", "", false, ""}, {"gone", "stocks", true, "GONE"}, {"100%", "", false, "METW"}, {"%", "", false, "METW"}, {"it's", "", false, ""}, {"bitcoin", "fx", false, ""},
	} {
		r, err := e.FindTickers(context.Background(), c.q, c.market, c.delisted, 10)
		var got []string
		for _, x := range r.Rows {
			got = append(got, x[0].(string))
		}
		if err != nil || strings.Join(got, " ") != c.want {
			t.Errorf("%s finds %v %v", c.q, got, err)
		}
	}

	for table, want := range map[string]string{"splits": "split_to", "dividends": "another server", "ratios": "plan"} {
		d, _ := FindDataset(table)
		plan, _ := s.Plan(context.Background(), d, "2025-01-01", "2025-01-01", false)
		p := &Progress{}
		if err := s.Run(context.Background(), plan, p); err == nil || !strings.Contains(strings.Join(p.Errors(), ""), want) {
			t.Error(table, err, p.Errors())
		}
	}
	s.REST.Key = ""
	d, _ = FindDataset("splits")
	plan, _ := s.Plan(context.Background(), d, "2025-01-01", "2025-01-01", false)
	p := &Progress{}
	if s.Run(context.Background(), plan, p); len(p.Errors()) != 1 || !strings.Contains(p.Errors()[0], "apikey") {
		t.Error(p.Errors())
	}
}
