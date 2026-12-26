package lake

import (
	"bufio"
	"cmp"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // Windows has no time zones

	"github.com/coder/websocket"
)

// livePrefix starts the key of a day that was written by a feed. The flat file
// of the day replaces it.
const livePrefix = "live/"

// maxBuffer is how many rows wait in memory before they are written early.
const maxBuffer = 2_000_000

// Feed is a stream of prices, and the table it goes to.
type Feed struct {
	Name  string `json:"name"`
	Table string `json:"table"`
	About string `json:"about"`

	market, params, event string
}

var feeds = []Feed{
	{"stocks_minute", "stocks_minute", "minute bars of every US stock", "stocks", "AM.*", "AM"},
	{"stocks_second", "stocks_second", "one-second bars of every US stock, large. They are never in a flat file", "stocks", "A.*", "A"},
	{"crypto_minute", "crypto_minute", "minute bars of every crypto pair", "crypto", "XA.*", "XA"},
	{"forex_minute", "forex_minute", "minute bars of every currency pair", "forex", "CA.*", "CA"},
	{"indices_values", "us_indices_values", "values of every index, about one per second each, large", "indices", "V.*", "V"},
}

// Feeds lists the feeds there are.
func Feeds() []Feed { return feeds }

// LiveOptions are the settings of the feeds.
type LiveOptions struct {
	Key        string
	URL        string // real-time
	DelayedURL string // 15 minutes behind
	Delayed    []string
	Feeds      []string
	Flush      time.Duration
	Log        func(string)
}

// FeedStatus is the state of one feed. Massive-mcp has the same names.
type FeedStatus struct {
	Feed       string     `json:"feed"`
	URL        string     `json:"url"`
	Table      string     `json:"table"`
	Connected  bool       `json:"connected"`
	Messages   int64      `json:"messages"`
	Buffered   int64      `json:"rows_buffered" jsonschema:"rows that wait for the next write"`
	Written    int64      `json:"rows_written"`
	Skipped    int64      `json:"rows_skipped" jsonschema:"rows of a day that has its flat file"`
	Reconnects int64      `json:"reconnects"`
	LastEvent  *time.Time `json:"last_event"`
	LastError  *string    `json:"last_error"`
}

// LiveStatus is the state of the feeds. The program that runs them also writes
// it to a file, for other programs.
type LiveStatus struct {
	PID       int          `json:"pid"`
	Started   *time.Time   `json:"started"`
	Updated   *time.Time   `json:"updated"`
	Flush     int          `json:"flush_secs" jsonschema:"seconds between writes, new rows can be queried after one"`
	LastWrite *time.Time   `json:"last_flush"`
	NextWrite *time.Time   `json:"next_flush"`
	Files     int64        `json:"files_written"`
	Error     *string      `json:"last_flush_error"`
	Lake      string       `json:"lake"`
	Feeds     []FeedStatus `json:"feeds"`
}

type liveRow struct {
	ticker string
	ts     int64      // nanoseconds
	v      [5]float64 // volume, open, close, high, low, or the value
}

type liveDay struct {
	feed int
	day  string
}

// liveBatch are rows that become one file. The name stays when the write
// fails, a bucket may have taken the file before the error.
type liveBatch struct {
	liveDay
	name string
	rows []liveRow
}

// Live reads feeds and adds their rows to the tables of a lake.
type Live struct {
	lake  *Lake
	o     LiveOptions
	feeds []Feed
	conns [][]int // feeds that share a connection
	quiet time.Duration
	done  chan struct{}
	stop  context.CancelFunc

	mu       sync.Mutex
	status   LiveStatus
	buffer   map[liveDay][]liveRow
	failed   []liveBatch
	buffered int // rows of both
}

func (l *Lake) liveLock() string   { return filepath.Join(l.root, "state", "live.lock") }
func (l *Lake) liveStatus() string { return filepath.Join(l.root, "state", "live-status.json") }

// LiveElsewhere says if a program runs feeds for this lake, and the last state
// it wrote.
func (l *Lake) LiveElsewhere() (bool, *LiveStatus, error) {
	var s *LiveStatus
	b, err := os.ReadFile(l.liveStatus())
	if err == nil {
		s = &LiveStatus{}
		err = json.Unmarshal(b, s)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, nil, err
	}
	if _, err := os.Stat(l.liveLock()); err != nil {
		return false, s, nil
	}
	unlock, ok, err := tryLock(l.liveLock())
	if ok {
		unlock()
	}
	return err == nil && !ok, s, err
}

// StartLive connects the feeds. They run until Stop.
func (l *Lake) StartLive(o LiveOptions) (*Live, error) {
	if l.ReadOnly() {
		return nil, ErrReadOnly
	}
	if o.Key == "" {
		return nil, errors.New("live prices need the apikey of provider \"massive\" in the config")
	}
	if o.Flush <= 0 {
		o.Flush = 5 * time.Minute
	}
	if o.Log == nil {
		o.Log = func(string) {}
	}
	now := time.Now().UTC()
	x := &Live{lake: l, o: o, quiet: 15 * time.Minute, done: make(chan struct{}), buffer: map[liveDay][]liveRow{}}
	x.status = LiveStatus{PID: os.Getpid(), Started: &now, Flush: int(o.Flush.Seconds()), Lake: l.Location()}
	for _, name := range o.Feeds {
		i := slices.IndexFunc(feeds, func(f Feed) bool { return f.Name == name })
		if i < 0 {
			var names []string
			for _, f := range feeds {
				names = append(names, f.Name)
			}
			return nil, fmt.Errorf("unknown feed %q, there is %s", name, strings.Join(names, ", "))
		}
		f := feeds[i]
		if slices.Contains(x.feeds, f) {
			continue
		}
		base := cmp.Or(o.URL, "wss://socket.massive.com")
		if slices.Contains(o.Delayed, f.market) {
			base = cmp.Or(o.DelayedURL, "wss://delayed.massive.com")
		}
		u := strings.TrimRight(base, "/") + "/" + f.market
		// Massive closes a second connection to the same market
		if c := slices.IndexFunc(x.conns, func(c []int) bool { return x.feeds[c[0]].market == f.market }); c >= 0 {
			x.conns[c] = append(x.conns[c], len(x.feeds))
		} else {
			x.conns = append(x.conns, []int{len(x.feeds)})
		}
		x.feeds = append(x.feeds, f)
		x.status.Feeds = append(x.status.Feeds, FeedStatus{Feed: f.Name, URL: u, Table: f.Table})
	}
	if len(x.feeds) == 0 {
		return nil, errors.New("no feed is selected")
	}
	unlock, ok, err := tryLock(l.liveLock())
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("another program already runs the feeds of this lake, see live_status")
	}
	if r := l.remote; r != nil {
		err := func() error {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if err := errors.Join(r.writable(ctx), l.Refresh(ctx)); err != nil {
				return err
			}
			for _, f := range x.feeds {
				if err := l.liveOther(f.Table); err != nil {
					return err
				}
			}
			return nil
		}()
		if err != nil {
			unlock()
			return nil, err
		}
	}
	os.MkdirAll(filepath.Join(l.tmpDir(), "live"), 0o755)
	removeStale(filepath.Join(l.tmpDir(), "live"))
	db, err := openDB(1024, filepath.Join(l.tmpDir(), "duckdb"))
	if err != nil {
		unlock()
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	x.stop = cancel
	go func() {
		defer close(x.done)
		defer unlock()
		defer db.Close()
		x.run(ctx, db)
	}()
	return x, nil
}

// Stop ends the feeds and writes the rows that wait.
func (x *Live) Stop() LiveStatus {
	x.stop()
	<-x.done
	return x.Status()
}

// Status is the state right now.
func (x *Live) Status() LiveStatus {
	x.mu.Lock()
	defer x.mu.Unlock()
	s := x.status
	now := time.Now().UTC()
	s.Updated = &now
	s.Feeds = slices.Clone(s.Feeds)
	for k, rows := range x.buffer {
		s.Feeds[k.feed].Buffered += int64(len(rows))
	}
	for _, b := range x.failed {
		s.Feeds[b.feed].Buffered += int64(len(b.rows))
	}
	return s
}

// Ready waits until every feed is connected or has failed.
func (x *Live) Ready(ctx context.Context) {
	for ctx.Err() == nil {
		if !slices.ContainsFunc(x.Status().Feeds, func(f FeedStatus) bool { return !f.Connected && f.LastError == nil }) {
			return
		}
		sleep(ctx, 50*time.Millisecond)
	}
}

func (x *Live) run(ctx context.Context, db *sql.DB) {
	var wg sync.WaitGroup
	for _, c := range x.conns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			x.connect(ctx, c)
		}()
	}
	save := func() { writeJSON(x.lake.liveStatus(), x.Status()) }
	next := func() time.Time {
		t := time.Now().Add(x.o.Flush).UTC()
		x.mu.Lock()
		defer x.mu.Unlock()
		x.status.NextWrite = &t
		return t
	}
	at := next()
	for ctx.Err() == nil {
		x.mu.Lock()
		full := x.buffered >= maxBuffer
		x.mu.Unlock()
		if full || !time.Now().Before(at) {
			x.flush(db)
			at = next()
		}
		save()
		sleep(ctx, min(time.Second, max(time.Until(at), 10*time.Millisecond)))
	}
	wg.Wait()
	for _, wait := range []time.Duration{0, time.Second, 3 * time.Second} {
		time.Sleep(wait)
		if x.flush(db) {
			break
		}
	}
	x.mu.Lock()
	x.status.NextWrite = nil
	x.mu.Unlock()
	save()
}

// change edits the state of some feeds.
func (x *Live) change(conn []int, f func(*FeedStatus)) {
	x.mu.Lock()
	defer x.mu.Unlock()
	for _, i := range conn {
		f(&x.status.Feeds[i])
	}
}

// connect keeps a connection, and makes a new one when it fails.
func (x *Live) connect(ctx context.Context, conn []int) {
	pause, silent := time.Second, 0
	for {
		start := time.Now()
		got, err := x.session(ctx, conn, x.quiet<<min(silent, 4))
		if ctx.Err() != nil {
			x.change(conn, func(s *FeedStatus) { s.Connected = false })
			return
		}
		msg := err.Error()
		x.change(conn, func(s *FeedStatus) {
			s.Reconnects++
			// a feed that was refused keeps its own reason
			if s.Connected || s.LastError == nil {
				s.LastError = &msg
			}
			s.Connected = false
		})
		x.o.Log(x.feeds[conn[0]].market + ": " + msg)
		// closed markets are quiet too, so wait longer for data each time
		if silent++; got {
			silent = 0
		}
		if time.Since(start) > time.Minute {
			pause = time.Second
		}
		sleep(ctx, pause)
		pause = min(2*pause, 2*time.Minute)
	}
}

type liveEvent struct {
	Event   string   `json:"ev"`
	Status  string   `json:"status"`
	Message string   `json:"message"`
	Symbol  string   `json:"sym"`
	Pair    string   `json:"pair"`
	Index   string   `json:"T"`
	Time    int64    `json:"t"`
	Start   int64    `json:"s"`
	Volume  *float64 `json:"v"`
	Open    *float64 `json:"o"`
	Close   *float64 `json:"c"`
	High    *float64 `json:"h"`
	Low     *float64 `json:"l"`
	Value   *float64 `json:"val"`
}

// row is the event the way the flat files have it.
func (f Feed) row(e liveEvent) (liveRow, bool) {
	n := func(v *float64) float64 {
		if v == nil {
			return math.NaN()
		}
		return *v
	}
	r := liveRow{ticker: e.Symbol, ts: e.Start, v: [5]float64{n(e.Volume), n(e.Open), n(e.Close), n(e.High), n(e.Low)}}
	switch f.market {
	case "crypto":
		r.ticker = "X:" + strings.ReplaceAll(e.Pair, "/", "-")
	case "forex":
		r.ticker = "C:" + strings.ReplaceAll(e.Pair, "/", "-")
	case "indices":
		r = liveRow{ticker: e.Index, ts: e.Time, v: [5]float64{n(e.Value)}}
	}
	// a time before 2000 or after 2100 is wrong
	if len(r.ticker) < 1 || strings.HasSuffix(r.ticker, ":") || r.ts < 946684800000 || r.ts > 4102444800000 {
		return r, false
	}
	r.ts *= 1e6
	return r, true
}

var newYork = func() *time.Location {
	l, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	return l
}()

// day is the day of the flat file a time belongs to.
func (f Feed) day(ts int64) string {
	t := time.Unix(0, ts).UTC()
	if f.market == "stocks" || f.market == "indices" {
		t = t.In(newYork)
	}
	return t.Format(DayFormat)
}

// session is one connection. It returns when the connection ends, and says if
// there was data. Quiet is how long there can be none.
func (x *Live) session(ctx context.Context, conn []int, quiet time.Duration) (got bool, err error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	x.mu.Lock()
	u := x.status.Feeds[conn[0]].URL
	x.mu.Unlock()
	dial, stop := context.WithTimeout(ctx, 20*time.Second)
	c, _, err := websocket.Dial(dial, u, nil)
	stop()
	if err != nil {
		return false, fmt.Errorf("can't connect to %s: %w", u, err)
	}
	defer c.CloseNow()
	c.SetReadLimit(64 << 20)
	silence := time.AfterFunc(quiet, func() { cancel(fmt.Errorf("connected, but there is no data for %s", quiet)) })
	defer silence.Stop()
	go func() {
		for sleep(ctx, 30*time.Second) == nil {
			ping, stop := context.WithTimeout(ctx, 30*time.Second)
			err := c.Ping(ping)
			stop()
			if err != nil {
				cancel(errors.New("the connection is dead"))
				return
			}
		}
	}()

	send := func(action, params string) error {
		b, _ := json.Marshal(map[string]string{"action": action, "params": params})
		return c.Write(ctx, websocket.MessageText, b)
	}
	if err := send("auth", x.o.Key); err != nil {
		return false, err
	}
	// one subscription at a time, the answers don't always say what they are for
	waiting := conn
	subscribe := func() error {
		if len(waiting) == 0 {
			return nil
		}
		return send("subscribe", x.feeds[waiting[0]].params)
	}
	note, subscribed := "", false
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			if cause := context.Cause(ctx); cause != nil {
				return got, cause
			}
			if note != "" {
				return got, errors.New(note)
			}
			return got, fmt.Errorf("the connection was closed: %w", err)
		}
		var events []liveEvent
		var wrong *json.UnmarshalTypeError
		if err := json.Unmarshal(b, &events); err != nil && !errors.As(err, &wrong) {
			continue
		}
		rows := map[liveDay][]liveRow{}
		seen := map[int]int64{}
		for _, e := range events {
			if e.Event != "status" {
				i := slices.IndexFunc(conn, func(i int) bool { return x.feeds[i].event == e.Event })
				if i < 0 {
					continue
				}
				i = conn[i]
				seen[i]++
				if r, ok := x.feeds[i].row(e); ok {
					k := liveDay{i, x.feeds[i].day(r.ts)}
					rows[k] = append(rows[k], r)
				}
				continue
			}
			switch {
			case e.Status == "auth_success":
				err = subscribe()
			case e.Status == "auth_failed":
				return got, errors.New("Massive doesn't accept the apikey of provider \"massive\"")
			case e.Status == "success" && strings.HasPrefix(e.Message, "subscribed"):
				subscribed = true
				if len(waiting) > 0 {
					x.change(waiting[:1], func(s *FeedStatus) { s.Connected, s.LastError = true, nil })
					x.o.Log(x.feeds[waiting[0]].Name + ": connected")
					waiting = waiting[1:]
					err = subscribe()
				}
			case e.Status == "error":
				msg := e.Message
				if strings.Contains(msg, "real-time") {
					msg += ". Add \"" + x.feeds[conn[0]].market + "\" to delayed in the live block of the config"
				}
				if len(waiting) == 0 {
					note = msg
					break
				}
				x.change(waiting[:1], func(s *FeedStatus) { s.LastError = &msg })
				x.o.Log(x.feeds[waiting[0]].Name + ": " + msg)
				waiting = waiting[1:]
				if len(waiting) == 0 && !subscribed {
					return got, errors.New(msg)
				}
				err = subscribe()
			case e.Status != "connected" && e.Status != "success":
				note = cmp.Or(e.Message, e.Status) // like max_connections
			}
			if err != nil {
				return got, err
			}
		}
		if len(rows) > 0 {
			got = true
			silence.Reset(quiet)
		}
		now := time.Now().UTC()
		x.mu.Lock()
		for i, n := range seen {
			x.status.Feeds[i].Messages += n
			x.status.Feeds[i].LastEvent = &now
		}
		for k, r := range rows {
			x.buffer[k] = append(x.buffer[k], r...)
			x.buffered += len(r)
		}
		x.mu.Unlock()
	}
}

// flush writes the rows that wait, one file per feed and day. Rows that can't
// be written wait for the next time.
func (x *Live) flush(db *sql.DB) bool {
	x.mu.Lock()
	todo := x.failed
	for k, rows := range x.buffer {
		todo = append(todo, liveBatch{k, fmt.Sprintf("%s%d-%d-%d.parquet", x.lake.liveName(), time.Now().UnixNano(), os.Getpid(), tmpCount.Add(1)), rows})
	}
	x.buffer, x.failed, x.buffered = map[liveDay][]liveRow{}, nil, 0
	x.mu.Unlock()

	var first error
	for _, k := range todo {
		ok, err := x.write(db, k)
		n := int64(len(k.rows))
		x.mu.Lock()
		s := &x.status.Feeds[k.feed]
		switch {
		case err != nil && x.buffered+len(k.rows) > 4*maxBuffer:
			s.Skipped += n
			err = fmt.Errorf("%w, and %d rows are lost because too many wait", err, n)
		case err != nil:
			x.failed = append(x.failed, k)
			x.buffered += len(k.rows)
		case ok:
			s.Written += n
			x.status.Files++
		default:
			s.Skipped += n
		}
		x.mu.Unlock()
		if err != nil {
			first = cmp.Or(first, fmt.Errorf("%s %s: %w", x.feeds[k.feed].Table, k.day, err))
		} else if ok {
			x.o.Log(fmt.Sprintf("%s: wrote %d rows of %s", x.feeds[k.feed].Name, n, k.day))
		}
	}
	now := time.Now().UTC()
	x.mu.Lock()
	defer x.mu.Unlock()
	x.status.LastWrite, x.status.Error = &now, nil
	if first != nil {
		msg := first.Error()
		x.status.Error = &msg
		x.o.Log(msg)
	}
	return first == nil
}

// write makes a file like the ones of a download from the rows. It is false
// when the day has its flat file already.
func (x *Live) write(db *sql.DB, k liveBatch) (bool, error) {
	d, err := FindDataset(x.feeds[k.feed].Table)
	if err != nil {
		return false, err
	}
	cols := []string{"ticker", "volume", "open", "close", "high", "low", "window_start", "transactions"}
	if !d.Bars {
		cols = []string{"ticker", "value", "timestamp"}
	}
	old, err := x.lake.Meta(d.Table)
	if err != nil {
		return false, err
	}
	if old != nil && old.Prefix != "" && old.Prefix != d.Prefix {
		return false, fmt.Errorf("the table has data of %s, not of %s", old.Prefix, d.Prefix)
	}
	if _, err := x.lake.updateMeta(d.Table, func(m *Meta) {
		// transactions are empty here, so their type can't be guessed
		for _, c := range cols {
			if d.forced(c) == "" && m.Columns[c] == "" {
				m.Columns[c] = "float64"
				if c == "transactions" {
					m.Columns[c] = "int64"
				}
			}
		}
	}); err != nil {
		return false, err
	}
	tmp := filepath.Join(x.lake.tmpDir(), "live")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return false, err
	}
	dir, err := os.MkdirTemp(tmp, k.day+"-*.tmp")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "rows.csv.gz")
	if err := writeRows(path, cols, k.rows, d.Bars); err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	n, size, err := x.lake.convert(ctx, db, d, path, dir)
	if err != nil {
		return false, clean(err)
	}
	return x.lake.appendDay(ctx, filepath.Join(dir, "part-00000.parquet"), k.name, d.Table, k.day, n, size)
}

func writeRows(path string, cols []string, rows []liveRow, bars bool) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	z, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
	b := bufio.NewWriter(z)
	w := csv.NewWriter(b)
	w.Write(cols)
	num := func(v float64) string {
		if math.IsNaN(v) {
			return ""
		}
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	for _, r := range rows {
		ts := strconv.FormatInt(r.ts, 10)
		if bars {
			w.Write([]string{r.ticker, num(r.v[0]), num(r.v[1]), num(r.v[2]), num(r.v[3]), num(r.v[4]), ts, ""})
		} else {
			w.Write([]string{r.ticker, num(r.v[0]), ts})
		}
	}
	w.Flush()
	return errors.Join(w.Error(), b.Flush(), z.Close())
}
