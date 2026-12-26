package lake

import (
	"bufio"
	"cmp"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// restTable is a table of the REST API. Most have one file per day. Without a
// day the table is downloaded as a whole, and replaced.
type restTable struct {
	Name string
	Path string
	Doc  string
	Day  string // the column with the day of a row
	// Refresh is how many of the last days are downloaded again, rows are
	// still added to them.
	Refresh int
	ID      string // the column that identifies a row
	Sort    string
	Limit   int
	Order   string
	// Columns and a letter for the type: f number, i whole number, b yes or
	// no, d day, t time, l list of texts, k list of keys and values, s
	// sentiments, j anything else as JSON. None is text.
	Columns string
}

//go:embed rest_tables.json
var restJSON []byte

func init() {
	var tables []*restTable
	if err := json.Unmarshal(restJSON, &tables); err != nil {
		panic(err)
	}
	for _, t := range tables {
		prefix := "reference/" + t.Name
		if t.Name == "news" {
			prefix = "rest/v2/reference/news"
		}
		datasets = append(datasets, Dataset{Table: t.Name, Prefix: prefix, rest: t})
	}
}

// snapshotKey says if a key of the manifest is of a table that is downloaded
// as a whole.
func snapshotKey(key string) bool {
	prefix := key[:max(0, strings.LastIndex(key, "/"))]
	return slices.ContainsFunc(datasets, func(d Dataset) bool { return d.Prefix == prefix && d.Snapshot() })
}

func (t *restTable) columns() [][2]string {
	var out [][2]string
	for _, c := range strings.Fields(t.Columns) {
		name, kind, _ := strings.Cut(c, ":")
		out = append(out, [2]string{name, kind})
	}
	return out
}

// REST is the REST API of Massive.
type REST struct {
	URL, Key string
	HTTP     *http.Client

	mu   sync.Mutex
	next time.Time
}

// wait keeps to 5 requests per second.
func (r *REST) wait(ctx context.Context) error {
	r.mu.Lock()
	at := r.next
	if now := time.Now(); at.Before(now) {
		at = now
	}
	r.next = at.Add(200 * time.Millisecond)
	r.mu.Unlock()
	return sleep(ctx, time.Until(at))
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

type page struct {
	Results []map[string]any `json:"results"`
	NextURL string           `json:"next_url"`
}

func (r *REST) get(ctx context.Context, u, what string) (page, int64, error) {
	var p page
	if r.Key == "" {
		return p, 0, errors.New("this needs the apikey of provider \"massive\" in the config")
	}
	client := cmp.Or(r.HTTP, &http.Client{Timeout: time.Minute})
	for try := 1; ; try++ {
		if err := r.wait(ctx); err != nil {
			return p, 0, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return p, 0, errors.New("the url of provider \"massive\" isn't valid")
		}
		req.Header.Set("Authorization", "Bearer "+r.Key)
		pause := time.Second << try
		resp, err := client.Do(req)
		if err == nil {
			var body []byte
			body, err = io.ReadAll(resp.Body)
			resp.Body.Close()
			switch code := resp.StatusCode; {
			case err != nil:
			case code == http.StatusOK:
				d := json.NewDecoder(strings.NewReader(string(body)))
				d.UseNumber()
				if err := d.Decode(&p); err != nil {
					return p, 0, fmt.Errorf("can't read the answer for %s: %w", what, err)
				}
				return p, int64(len(body)), nil
			case code == http.StatusForbidden:
				return p, 0, fmt.Errorf("your Massive plan doesn't have %s", what)
			case code == http.StatusUnauthorized:
				return p, 0, errors.New("Massive doesn't accept the apikey of provider \"massive\"")
			case code == http.StatusTooManyRequests || code >= 500:
				err = fmt.Errorf("Massive answered %d for %s", code, what)
				if s, e := strconv.Atoi(resp.Header.Get("Retry-After")); e == nil && s >= 0 && s < 300 {
					pause = time.Duration(s) * time.Second
				}
			default:
				return p, 0, fmt.Errorf("Massive answered %d for %s", code, what)
			}
		}
		if ctx.Err() != nil {
			return p, 0, ctx.Err()
		}
		if try == 5 {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return p, 0, fmt.Errorf("%s: %w", what, err)
		}
		if err := sleep(ctx, pause); err != nil {
			return p, 0, err
		}
	}
}

// urls are the first pages to ask for.
func (t *restTable) urls(base, day string) []string {
	path := strings.ReplaceAll(t.Path, "{date}", addDays(day, -1))
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	u := fmt.Sprintf("%s%s%slimit=%d&sort=%s", strings.TrimRight(base, "/"), path, sep, t.Limit, t.Sort)
	if t.Name == "tickers" {
		var out []string
		for _, m := range []string{"stocks", "crypto", "fx", "indices"} {
			out = append(out, u+"&market="+m+"&active=true", u+"&market="+m+"&active=false")
		}
		return out
	}
	if t.Day != "" {
		col, at := t.Day, ""
		if slices.Contains(t.columns(), [2]string{col, "t"}) {
			at = "T00:00:00Z"
		}
		if col == "event_date" {
			col = "date"
		}
		u += fmt.Sprintf("&%[1]s.gte=%[2]s%[4]s&%[1]s.lt=%[3]s%[4]s", col, day, addDays(day, 1), at)
	}
	return []string{u}
}

// tidy makes a row of the API one of the table.
func (t *restTable) tidy(row map[string]any) {
	if d, ok := row["date"]; ok {
		row["event_date"] = d // date is the day of the file
		delete(row, "date")
	}
	switch t.Name {
	case "news":
		if p, ok := row["publisher"].(map[string]any); ok {
			row["publisher_name"], row["publisher_homepage_url"] = p["name"], p["homepage_url"]
		}
	case "tickers":
		// X:BTCUSD is X:BTC-USD in the tables of prices
		m, _ := row["market"].(string)
		name, _ := row["ticker"].(string)
		cur, _ := row["currency_symbol"].(string)
		cur = strings.ToUpper(cur)
		prefix, pair, ok := strings.Cut(name, ":")
		base, ends := strings.CutSuffix(pair, cur)
		if ok && ends && (m == "crypto" || m == "fx") && cur != "" && base != "" && !strings.HasSuffix(base, "-") {
			row["ticker"] = prefix + ":" + base + "-" + cur
		}
	}
}

func text(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case json.Number:
		return x.String(), true
	case bool:
		return strconv.FormatBool(x), true
	}
	return "", false
}

func number(v any) (float64, bool) {
	s, ok := text(v)
	if _, isBool := v.(bool); !ok || isBool {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// value turns v into the type of the column, or says that it can't be.
func value(v any, kind string) (any, bool) {
	switch kind {
	case "f":
		return number(v)
	case "i":
		if n, ok := v.(json.Number); ok {
			if i, err := n.Int64(); err == nil {
				return i, true
			}
		}
		f, ok := number(v)
		return int64(f), ok && f == math.Trunc(f) && math.Abs(f) < 9e15
	case "b":
		b, ok := v.(bool)
		return b, ok
	case "d":
		s, _ := v.(string)
		if len(s) < 10 || !validDay(s[:10]) {
			return nil, false
		}
		return s[:10], true
	case "t":
		s, _ := v.(string)
		for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", DayFormat} {
			if at, err := time.Parse(f, strings.Replace(s, " ", "T", 1)); err == nil && at.Year() > 1700 && at.Year() < 2250 {
				return at.UnixNano(), true
			}
		}
		return nil, false
	case "l":
		list, ok := v.([]any)
		out := make([]string, len(list))
		for i, x := range list {
			if out[i], ok = text(x); !ok {
				return nil, false
			}
		}
		return out, ok
	case "k":
		type pair struct {
			Key   string   `json:"key"`
			Value *float64 `json:"value"`
		}
		add := func(out []pair, k string, v any) []pair {
			p := pair{Key: k}
			if f, ok := number(v); ok {
				p.Value = &f
			}
			return append(out, p)
		}
		out := []pair{}
		switch x := v.(type) {
		case map[string]any: // the API has both forms
			for _, k := range sortedKeys(x) {
				out = add(out, k, x[k])
			}
			return out, true
		case []any:
			for _, e := range x {
				m, _ := e.(map[string]any)
				k, ok := text(m["key"])
				if !ok {
					return nil, false
				}
				out = add(out, k, m["value"])
			}
			return out, true
		}
		return nil, false
	case "s":
		list, ok := v.([]any)
		return list, ok
	case "j":
		if s, ok := v.(string); ok {
			return s, true
		}
		b, err := json.Marshal(v)
		return string(b), err == nil
	}
	return text(v)
}

var restTypes = map[string]string{
	"": "VARCHAR", "j": "VARCHAR", "f": "DOUBLE", "i": "BIGINT", "b": "BOOLEAN", "d": "DATE", "t": "BIGINT", "l": "VARCHAR[]",
	"k": "STRUCT(\"key\" VARCHAR, \"value\" DOUBLE)[]", "s": "STRUCT(ticker VARCHAR, sentiment VARCHAR, sentiment_reasoning VARCHAR)[]",
}

// rows writes rows as lines of JSON, with the types of the table.
type rows struct {
	table *restTable
	out   *bufio.Writer
	seen  map[string]bool
	n     int64
	long  int
	count map[string][2]int // values of a column, and the wrong ones
}

func (r *rows) add(list []map[string]any) error {
	cols := r.table.columns()
	for _, row := range list {
		r.table.tidy(row)
		if id, ok := text(row[r.table.ID]); ok && r.table.ID != "" {
			if r.seen[id] {
				continue // it moved to a later page
			}
			r.seen[id] = true
		}
		clean := map[string]any{}
		for _, c := range cols {
			v := row[c[0]]
			if v == nil {
				continue
			}
			n := r.count[c[0]]
			n[0]++
			if x, ok := value(v, c[1]); ok {
				clean[c[0]] = x
			} else {
				n[1]++
			}
			r.count[c[0]] = n
		}
		b, err := json.Marshal(clean)
		if err != nil {
			return err
		}
		r.n++
		r.long = max(r.long, len(b))
		r.out.Write(b)
		if err := r.out.WriteByte('\n'); err != nil {
			return err
		}
	}
	return nil
}

// check fails when a column has changed. A few wrong values are left out.
func (r *rows) check() error {
	for _, c := range sortedKeys(r.count) {
		if n := r.count[c]; n[1]*100 > n[0] {
			return fmt.Errorf("%d of %d values of %s in %s have another type than documented, the API may have changed", n[1], n[0], c, r.table.Name)
		}
	}
	return nil
}

// write makes the Parquet file of the rows in path. The table is sorted, with
// one row per ticker in tickers. Longest is the size of the longest row, DuckDB
// reserves memory for it.
func (t *restTable) write(ctx context.Context, db *sql.DB, path, out string, longest int) (int64, error) {
	var types, sel, by []string
	for _, c := range t.columns() {
		types = append(types, quote(c[0])+": "+quote(restTypes[c[1]]))
		s := ident(c[0])
		if c[1] == "t" {
			s = "make_timestamp_ns(" + s + ")::TIMESTAMPTZ_NS AS " + s
		}
		sel = append(sel, s)
	}
	for _, c := range strings.Fields(t.Order) {
		by = append(by, ident(c)+" NULLS LAST")
	}
	one := ""
	if t.Name == "tickers" { // the listed one, or the one listed last
		one = " QUALIFY row_number() OVER (PARTITION BY ticker ORDER BY active DESC NULLS LAST, delisted_utc DESC NULLS LAST) = 1"
	}
	res, err := db.ExecContext(ctx, fmt.Sprintf("COPY (SELECT %s FROM read_json(%s, format='newline_delimited', columns={%s}, maximum_object_size=%d)%s ORDER BY %s) TO %s (FORMAT parquet, COMPRESSION zstd)",
		strings.Join(sel, ", "), quote(path), strings.Join(types, ", "), max(longest+1, 1<<20), one, strings.Join(by, ", "), quote(out)))
	if err != nil {
		return 0, clean(err)
	}
	return res.RowsAffected()
}

func (s *Syncer) planREST(p *Plan, here map[string]Entry, force bool) {
	t := p.Dataset.rest
	today := Today().Format(DayFormat)
	if t.Day == "" {
		p.From, p.To = today, today
	}
	var all, missing []string
	for d := p.From; d <= min(p.To, today); d = addDays(d, 1) {
		all = append(all, d)
		_, ok := here[d]
		if ok && !force && (t.Day == "" || d <= addDays(today, -t.Refresh)) {
			p.FilesUpToDate++
			continue
		}
		p.Files = append(p.Files, RemoteFile{Key: p.Dataset.Prefix + "/" + d, Day: d})
		missing = append(missing, d)
	}
	p.FilesToFetch, p.Missing = len(p.Files), ranges(all, missing)
}

func (s *Syncer) runREST(ctx context.Context, db *sql.DB, one *sync.Mutex, d Dataset, f RemoteFile, dir, out string, p *Progress) (int64, error) {
	t := d.rest
	path := filepath.Join(dir, "rows.json")
	file, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	r := &rows{table: t, out: bufio.NewWriter(file), seen: map[string]bool{}, count: map[string][2]int{}}
	var bytes int64
	base, err := url.Parse(s.REST.URL)
	if err != nil {
		return 0, errors.New("the url of provider \"massive\" isn't valid")
	}
	for _, first := range t.urls(s.REST.URL, f.Day) {
		u, before := first, r.n
		for u != "" {
			pg, n, err := s.REST.get(ctx, u, t.Name)
			if err != nil {
				return 0, err
			}
			p.Bytes.Add(n)
			bytes += n
			if err := r.add(pg.Results); err != nil {
				return 0, err
			}
			next := pg.NextURL
			if next == u {
				next = ""
			}
			// the key only goes to the API
			if nu, err := url.Parse(next); next != "" && (err != nil || nu.Host != base.Host || nu.Scheme != base.Scheme) {
				return 0, fmt.Errorf("the next page of %s is on another server", t.Name)
			}
			u = next
		}
		if t.Name == "tickers" && r.n == before && strings.Contains(first, "active=true") {
			return 0, errors.New("Massive returned no tickers for a market")
		}
	}
	if err := errors.Join(r.check(), r.out.Flush()); err != nil {
		return 0, err
	}
	if r.n == 0 && t.Day == "" {
		return 0, fmt.Errorf("Massive returned no rows for %s, the table stays as it is", t.Name)
	}
	one.Lock()
	defer one.Unlock()
	if m, err := s.Lake.Meta(d.Table); err != nil {
		return 0, err
	} else if m != nil && m.Prefix != "" && m.Prefix != d.Prefix {
		return 0, fmt.Errorf("the table %s has other data, from %s", d.Table, m.Prefix)
	}
	if _, err := s.Lake.updateMeta(d.Table, func(m *Meta) { m.Prefix, m.SortKnown = d.Prefix, true }); err != nil {
		return 0, err
	}
	e := Entry{Key: f.Key, RemoteSize: bytes}
	if r.n > 0 {
		part := filepath.Join(out, "part-00000.parquet")
		if e.Rows, err = t.write(ctx, db, path, part, r.long); err != nil {
			return 0, err
		}
		info, err := os.Stat(part)
		if err != nil {
			return 0, err
		}
		e.ParquetBytes = info.Size()
	}
	e.ConvertedAt = time.Now().UTC()
	return e.Rows, s.Lake.commit(ctx, out, d.Table, f.Day, e)
}

// FindTickers searches the table tickers by symbol and by words of the name,
// the best match first.
func (e *Engine) FindTickers(ctx context.Context, q, market string, delisted bool, limit int) (Result, error) {
	if !slices.Contains(e.lake.Tables(), "tickers") {
		if e.lake.ReadOnly() {
			return Result{}, errors.New("the bucket has no table tickers")
		}
		return Result{}, errors.New("the table tickers isn't here yet, download it with sync_start and dataset tickers")
	}
	if q = strings.TrimSpace(q); q == "" {
		return Result{}, errors.New("query is empty")
	}
	like := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)
	symbol := strings.ToUpper(strings.TrimPrefix(q, "$"))
	short := strings.NewReplacer("-", "", "/", "").Replace(symbol)
	bare := "upper(replace(regexp_replace(ticker, '^[A-Z]:', ''), '-', ''))"
	starts := bare + " LIKE " + quote(like.Replace(short)+"%") + ` ESCAPE '\'`
	var words []string
	for _, w := range strings.Fields(q) {
		words = append(words, "name ILIKE "+quote("%"+like.Replace(w)+"%")+` ESCAPE '\'`)
	}
	where := fmt.Sprintf("(upper(ticker) = %s OR %s OR %s)", quote(symbol), starts, strings.Join(words, " AND "))
	switch m := strings.ToLower(strings.TrimSpace(market)); m {
	case "":
	case "stock", "etf", "etfs", "stocks":
		where += " AND market = 'stocks'"
	case "fx", "forex":
		where += " AND market = 'fx'"
	case "index", "indices":
		where += " AND market = 'indices'"
	case "crypto":
		where += " AND market = 'crypto'"
	default:
		return Result{}, fmt.Errorf("unknown market %q, use stocks, crypto, fx or indices", market)
	}
	if !delisted {
		where += " AND active"
	}
	return e.Query(ctx, fmt.Sprintf(`SELECT ticker, name, market, type, active, primary_exchange, delisted_utc::DATE AS delisted FROM tickers WHERE %s
		ORDER BY upper(ticker) = %s OR %s = %s DESC, active DESC, CASE WHEN type IN ('CS', 'ETF', 'ADRC') THEN 0 ELSE 1 END, %s DESC, length(name), ticker`,
		where, quote(symbol), bare, quote(short), starts), limit)
}
