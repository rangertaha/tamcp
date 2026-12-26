package lake

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// cloud is a bucket in memory with the XML API.
type cloud struct {
	mu      sync.Mutex
	objects map[string][]byte
	gets    map[string]int
	fail    func(r *http.Request) int  // a status, 0 is fine
	drop    bool                       // close the connection in the middle of a file
	writes  bool                       // allow them
	loose   bool                       // ignore the conditions of a write
	lose    func(r *http.Request) bool // do it, but answer 503
	count   int
	version map[string]int            // generation of an object
	parts   map[string]map[int][]byte // of uploads that run
	*httptest.Server
}

func newCloud(t *testing.T) *cloud {
	c := &cloud{objects: map[string][]byte{}, gets: map[string]int{}, version: map[string]int{}, parts: map[string]map[int][]byte{}}
	c.Server = httptest.NewServer(c)
	t.Cleanup(c.Close)
	return c
}

func (c *cloud) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fail != nil {
		if code := c.fail(r); code != 0 {
			w.WriteHeader(code)
			fmt.Fprint(w, "<Error><Code>AccessDenied</Code></Error>")
			return
		}
	}
	name, ok := strings.CutPrefix(r.URL.Path, "/b")
	name = strings.TrimPrefix(name, "/")
	if !ok {
		w.WriteHeader(404)
		fmt.Fprint(w, "<Error><Code>NoSuchBucket</Code></Error>")
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		if !c.writes {
			panic("a write: " + r.Method)
		}
		c.write(w, r, name)
		return
	}
	if name == "" { // three objects per page
		var keys []string
		for k := range c.objects {
			if strings.HasPrefix(k, r.URL.Query().Get("prefix")) && k > r.URL.Query().Get("continuation-token") {
				keys = append(keys, k)
			}
		}
		slices.Sort(keys)
		fmt.Fprintf(w, "<ListBucketResult><IsTruncated>%v</IsTruncated>", len(keys) > 3)
		for i, k := range keys {
			if i == 3 {
				fmt.Fprintf(w, "<NextContinuationToken>%s</NextContinuationToken>", keys[2])
				break
			}
			fmt.Fprintf(w, "<Contents><Key>%s</Key><Size>%d</Size><ETag>%s</ETag></Contents>", k, len(c.objects[k]), html.EscapeString(etag(c.objects[k])))
		}
		fmt.Fprint(w, "</ListBucketResult>")
		return
	}
	b, ok := c.objects[name]
	if !ok {
		w.WriteHeader(404)
		fmt.Fprint(w, "<Error><Code>NoSuchKey</Code></Error>")
		return
	}
	c.gets[name]++
	w.Header().Set("ETag", etag(b))
	w.Header().Set("X-Goog-Generation", fmt.Sprint(c.version[name]+1))
	if c.drop && r.Method == "GET" && r.Header.Get("Range") == "" {
		w.Header().Set("Content-Length", fmt.Sprint(len(b)))
		w.Write(b[:len(b)/2])
		return
	}
	http.ServeContent(w, r, "", time.Time{}, strings.NewReader(string(b)))
}

func (c *cloud) write(w http.ResponseWriter, r *http.Request, name string) {
	body, _ := io.ReadAll(r.Body)
	refuse := func(code int, text string) {
		w.WriteHeader(code)
		fmt.Fprintf(w, "<Error><Code>%s</Code></Error>", text)
	}
	if r.Method != "DELETE" && len(body) > 0 {
		m, s := md5.Sum(body), sha256.Sum256(body)
		if r.Header.Get("Content-MD5") != base64.StdEncoding.EncodeToString(m[:]) || r.Header.Get("X-Amz-Date") != "" && r.Header.Get("X-Amz-Content-Sha256") != hex.EncodeToString(s[:]) {
			refuse(400, "BadDigest")
			return
		}
	}
	old, there := c.objects[name]
	id := r.URL.Query().Get("uploadId")
	part, _ := strconv.Atoi(r.URL.Query().Get("partNumber"))
	switch {
	case r.Method == "DELETE" && id != "":
		delete(c.parts, id)
	case r.Method == "DELETE":
		delete(c.objects, name)
	case r.Method == "POST" && r.URL.Query().Has("uploads"):
		c.count++
		id = fmt.Sprint("u", c.count)
		c.parts[id] = map[int][]byte{}
		fmt.Fprintf(w, "<R><UploadId>%s</UploadId></R>", id)
		return
	case id != "" && c.parts[id] == nil:
		refuse(404, "NoSuchUpload")
		return
	case r.Method == "PUT" && id != "":
		c.parts[id][part] = body
		w.Header().Set("ETag", etag(body))
	case r.Method == "POST":
		var list struct {
			Part []struct {
				PartNumber int
				ETag       string
			}
		}
		xml.Unmarshal(body, &list)
		var all []byte
		for i, p := range list.Part {
			if b := c.parts[id][p.PartNumber]; p.PartNumber != i+1 || etag(b) != p.ETag {
				fmt.Fprint(w, "<Error><Code>InvalidPart</Code></Error>")
				return
			}
			all = append(all, c.parts[id][p.PartNumber]...)
		}
		c.objects[name] = all
		c.version[name]++
		delete(c.parts, id)
		if c.lose == nil || !c.lose(r) {
			fmt.Fprint(w, "<CompleteMultipartUploadResult/>")
			return
		}
	default:
		if g := r.Header.Get("X-Goog-If-Generation-Match"); !c.loose && (g == "0" && there || g != "" && g != "0" && (!there || g != fmt.Sprint(c.version[name]+1)) ||
			r.Header.Get("If-None-Match") == "*" && there || r.Header.Get("If-Match") != "" && r.Header.Get("If-Match") != etag(old)) {
			refuse(412, "PreconditionFailed")
			return
		}
		c.objects[name] = body
		c.version[name]++
	}
	if c.lose != nil && c.lose(r) {
		w.WriteHeader(503)
	}
}

// set changes the bucket between two requests.
func (c *cloud) set(f func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f()
}

func etag(b []byte) string { return fmt.Sprintf("%q", fmt.Sprintf("%x", sha256.Sum256(b))[:16]) }

// push puts a lake of a folder in the bucket, the way massive-mcp does.
func (c *cloud) push(t *testing.T, l *Lake, prefix string) {
	t.Helper()
	m, err := l.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for table, days := range m.Tables {
		for day, e := range days {
			for i, f := range parquetFiles(l.dayDir(table, day)) {
				b, _ := os.ReadFile(f)
				name := fmt.Sprintf("run1-part-%05d.parquet", i)
				c.objects[prefix+dayPath(table, day)+"/"+name] = b
				e.Files = append(e.Files, name)
			}
			days[day] = e
		}
		b, _ := json.Marshal(map[string]any{"days": days})
		c.objects[prefix+"state/manifest/"+table+".json"] = b
		b, _ = os.ReadFile(l.metaPath(table))
		c.objects[prefix+"lake/"+table+"/_table.json"] = b
	}
}

// httpfs downloads the extension of DuckDB once for all tests. Without a
// network they are skipped.
var httpfs = sync.OnceValue(func() error {
	dir, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	extensions = filepath.Join(dir, "tamcp-test", "extensions")
	db, err := openDBAt(512, os.TempDir(), "http://127.0.0.1:1/", extensions)
	if err == nil {
		db.Close()
	}
	return err
})

func (c *cloud) lake(t *testing.T, url string, o BucketOptions) *Lake {
	t.Helper()
	if err := httpfs(); err != nil {
		t.Skip(err)
	}
	o.Endpoint = c.URL
	b, err := OpenBucket(url, o)
	if err != nil {
		t.Fatal(err)
	}
	l, _ := Open(t.TempDir())
	return l.InBucket(b, 0)
}

func TestLakeInBucket(t *testing.T) {
	t.Parallel()
	days := weekdays("2024-01-02", 60)
	local, _ := synced(t, days)
	c := newCloud(t)
	c.push(t, local, "team/data/")
	// not in the manifest, so it doesn't count
	c.objects["team/data/lake/stocks_day/year=2024/month=01/date=2024-01-02/half-part-00000.parquet"] = []byte("x")
	l := c.lake(t, "gs://b/team/data/", BucketOptions{Anonymous: true})
	e, here := NewEngine(l, Options{MemoryMB: 512}), NewEngine(local, Options{MemoryMB: 512})
	ctx := context.Background()

	for _, q := range []string{
		"SELECT * FROM stocks_day ORDER BY ticker, date", "SELECT ticker, round(avg(close), 6) FROM stocks_day WHERE date >= DATE '2024-02-01' GROUP BY ticker ORDER BY ticker",
	} {
		a, err := e.Query(ctx, q, 1000)
		b, err2 := here.Query(ctx, q, 1000)
		if err != nil || err2 != nil || fmt.Sprint(a) != fmt.Sprint(b) || a.RowCount == 0 {
			t.Fatalf("%s: %v %v, %d and %d rows", q, err, err2, a.RowCount, b.RowCount)
		}
	}
	r := BarsRequest{Table: "stocks_day", Tickers: []string{"AAPL"}, Indicators: []string{"rsi(close, 14)"}, Limit: 5}
	a, err := e.Bars(ctx, r)
	b, _ := here.Bars(ctx, r)
	if err != nil || fmt.Sprint(a) != fmt.Sprint(b) {
		t.Error(a, b, err)
	}
	for name, n := range c.gets {
		if strings.HasSuffix(name, ".parquet") && n != 1 {
			t.Errorf("%s was read %d times", name, n)
		}
	}

	// SQL reaches nothing else, also not at the address of the files
	base := l.remote.share.base
	for _, u := range []string{"/etc/hostname", c.URL + "/b/team/data/state/manifest/stocks_day.json", "https://example.com/x", base + "state/manifest/stocks_day.json", base + "../x",
		base + "lake/stocks_day/year=2024/month=01/date=2024-01-02/../../../../../state/manifest/stocks_day.json", l.Root() + "/cache"} {
		if r, err := e.Query(ctx, "SELECT content FROM read_text("+quote(u)+")", 10); err == nil && r.RowCount > 0 {
			t.Errorf("%s can be read", u)
		}
	}
	if _, err := e.Query(ctx, "SELECT * FROM duckdb_secrets()", 10); err != nil {
		t.Error(err)
	}
	if resp, err := http.Get(base[:strings.Index(base[8:], "/")+9] + "guess/lake/stocks_day/year=2024/month=01/date=2024-01-02/run1-part-00000.parquet"); err != nil || resp.StatusCode != 404 {
		t.Error("the files are open to everybody", resp, err)
	}

	// new days are seen after a while, and a new file replaces the old one
	more, _ := synced(t, weekdays("2024-01-02", 61))
	c.push(t, more, "team/data/")
	if n := len(l.Days("stocks_day")); n != 60 {
		t.Error(n)
	}
	l.remote.at = time.Time{}
	if a, err := e.Query(ctx, "SELECT count(DISTINCT date) FROM stocks_day", 1); err != nil || a.Rows[0][0] != int64(61) {
		t.Error(a, err)
	}

	// a copy in a folder is a normal lake
	dir := t.TempDir() + "/copy"
	c.set(func() { c.drop = true })
	plan, err := l.PlanCopy(dir, nil, "", "")
	if err != nil || plan.Days != 61 {
		t.Fatal(plan.Days, err)
	}
	p := &Progress{}
	if err := l.RunCopy(ctx, plan, p); err != nil {
		t.Fatal(err, p.Errors())
	}
	c.set(func() { c.drop = false })
	o, _ := Open(dir)
	if v, err := o.Verify(ctx, true); err != nil || len(v.Issues) != 0 || v.Days != 61 {
		t.Error(v, err)
	}
	if m, _ := o.Manifest(); m.Tables["stocks_day"]["2024-01-02"].Files != nil {
		t.Error("a folder has no names in the manifest")
	}
	if plan, err = l.PlanCopy(dir, nil, "", ""); err != nil || plan.Days != 0 {
		t.Error(plan.Days, err)
	}

	if v, err := l.Verify(ctx, false); err != nil || len(v.Issues) != 0 || v.Days != 61 {
		t.Error(v, err)
	}
	c.set(func() { delete(c.objects, "team/data/"+dayPath("stocks_day", "2024-01-03")+"/run1-part-00000.parquet") })
	if v, err := l.Verify(ctx, false); err != nil || len(v.Issues) != 1 || v.Issues[0].Day != "2024-01-03" {
		t.Error(v, err)
	}

	// nothing is written, the test server would stop
	d, _ := FindDataset("stocks_day")
	if err := (&Syncer{Lake: l}).Run(ctx, Plan{Dataset: d}, &Progress{}); err != ErrReadOnly {
		t.Error(err)
	}
	if err := l.commit(ctx, "", "stocks_day", "2024-01-02", Entry{}); err != ErrReadOnly {
		t.Error(err)
	}
}

// Large files aren't kept, only the parts that a query needs are read.
func TestLargeFilesInBucket(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:9") // DuckDB must not use it
	t.Setenv("http_proxy", "http://127.0.0.1:9")
	local, _ := synced(t, weekdays("2024-01-02", 2))
	m, _ := local.Manifest()
	for d, e := range m.Tables["stocks_day"] {
		e.ParquetBytes = small + 1
		m.Tables["stocks_day"][d] = e
	}
	writeJSON(local.manifestPath(), m)
	c := newCloud(t)
	c.push(t, local, "")
	l := c.lake(t, "s3://b", BucketOptions{AccessKey: "a", SecretKey: "s"})
	if r, err := NewEngine(l, Options{MemoryMB: 512}).Query(context.Background(), "SELECT sum(close)::BIGINT FROM stocks_day", 1); err != nil || r.Rows[0][0] == nil {
		t.Error(r, err)
	}
	if list, _ := filepath.Glob(filepath.Join(l.remote.cache.dir, "lake", "*")); len(list) != 0 {
		t.Error("kept", list)
	}
}

func TestBucketErrors(t *testing.T) {
	for _, u := range []string{"", "bucket", "http://bucket/x", "gs://", "s3://key:secret@bucket", "az://x/y"} {
		if _, err := OpenBucket(u, BucketOptions{}); err == nil {
			t.Error(u, "works")
		}
	}
	local, _ := synced(t, weekdays("2024-01-02", 2))
	c := newCloud(t)
	c.push(t, local, "")
	ctx := context.Background()

	t.Setenv("AWS_ACCESS_KEY_ID", "")
	if err := c.lake(t, "s3://b", BucketOptions{}).Refresh(ctx); err == nil || !strings.Contains(err.Error(), "access_key") {
		t.Error(err)
	}
	if err := c.lake(t, "gs://b", BucketOptions{CredentialsFile: "/nothing"}).Refresh(ctx); err == nil || !strings.Contains(err.Error(), "credentials_file") {
		t.Error(err)
	}
	if err := c.lake(t, "gs://other", BucketOptions{Anonymous: true}).Refresh(ctx); err == nil || !strings.Contains(err.Error(), "no bucket") {
		t.Error(err)
	}
	c.set(func() {
		c.fail = func(r *http.Request) int {
			if r.Header.Get("X-Amz-Security-Token") != "t" || !strings.Contains(r.Header.Get("Authorization"), "/eu-west-1/s3/") {
				return 403
			}
			return 0
		}
	})
	if err := c.lake(t, "s3://b", BucketOptions{AccessKey: "a", SecretKey: "s"}).Refresh(ctx); err == nil || !strings.Contains(err.Error(), "no access") {
		t.Error(err)
	}
	if err := c.lake(t, "s3://b", BucketOptions{AccessKey: "a", SecretKey: "s", SessionToken: "t", Region: "eu-west-1"}).Refresh(ctx); err != nil {
		t.Error(err)
	}
	// an error that passes isn't seen, and one that stays says what it is
	n := 0
	c.set(func() {
		c.fail = func(*http.Request) int {
			if n++; n == 1 {
				return 503
			}
			return 0
		}
	})
	l := c.lake(t, "gs://b", BucketOptions{Anonymous: true})
	if err := l.Refresh(ctx); err != nil {
		t.Error(err)
	}
	e := NewEngine(l, Options{MemoryMB: 512})
	if _, err := e.Columns(ctx, "stocks_day"); err != nil {
		t.Fatal(err)
	}
	c.set(func() { c.fail = func(*http.Request) int { return 403 } })
	if _, err := e.Query(ctx, "SELECT max(close) FROM stocks_day WHERE date = DATE '2024-01-03'", 1); err == nil || !strings.Contains(err.Error(), "no access to the bucket") {
		t.Error(err)
	}
}

func TestCacheStaysSmall(t *testing.T) {
	t.Parallel()
	local, _ := synced(t, weekdays("2024-01-02", 10))
	c := newCloud(t)
	c.push(t, local, "")
	l := c.lake(t, "gs://b", BucketOptions{Anonymous: true})
	k := l.remote.cache
	k.max = 6000
	e := NewEngine(l, Options{MemoryMB: 512})
	if _, err := e.Query(context.Background(), "SELECT max(close) FROM stocks_day", 1); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	n := 0
	filepath.WalkDir(k.dir, func(p string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			n++
			os.Chtimes(p, old, old)
		}
		return nil
	})
	k.grow(0)
	if k.size > k.max || n < 10 {
		t.Errorf("%d bytes in the cache, %d files before", k.size, n)
	}
	if _, err := e.Query(context.Background(), "SELECT max(close) FROM stocks_day", 1); err != nil {
		t.Error(err)
	}
}
