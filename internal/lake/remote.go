package lake

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// A lake in a bucket has the layout that massive-mcp gives it. Every table has
// its own manifest, and only the files in there count:
//
//	<url>/lake/<table>/year=YYYY/month=MM/date=YYYY-MM-DD/<run>-part-00000.parquet
//	<url>/lake/<table>/_table.json
//	<url>/state/manifest/<table>.json
//
// Files never change, they get another name, so they can be kept on disk.
type remote struct {
	bucket *Bucket
	cache  *cache

	mu       sync.Mutex
	at       time.Time
	manifest Manifest
	days     map[string][]string // with files, sorted
	version  map[string]string   // changes with the manifest of a table

	share *share

	writing  sync.Mutex
	checking sync.Mutex
	checked  bool // the bucket can be written to
}

// ErrReadOnly is returned for changes of a lake in a bucket, unless the config
// allows them.
var ErrReadOnly = errors.New("the lake in the bucket is only read, set write in the bucket block of tool \"lake\" to change it")

const (
	manifests   = "state/manifest/"
	oldManifest = "state/manifest.json" // one for all tables, before they had their own
	fresh       = 30 * time.Second
)

// InBucket reads the tables from a bucket. The folder keeps the exports, and
// up to cacheMB of files that were read.
func (l *Lake) InBucket(b *Bucket, cacheMB int) *Lake {
	if cacheMB <= 0 {
		cacheMB = 4096
	}
	id := sha256.Sum256([]byte(b.endpoint + " " + b.url))
	return &Lake{root: l.root, remote: &remote{
		bucket: b, cache: &cache{dir: filepath.Join(l.root, "cache", hex.EncodeToString(id[:8])), max: int64(cacheMB) << 20, busy: map[string]*sync.Mutex{}},
		manifest: Manifest{Tables: map[string]map[string]Entry{}},
	}}
}

// Remote says if the lake is in a bucket.
func (l *Lake) Remote() bool { return l.remote != nil }

// ReadOnly says if the lake is in a bucket that can't be changed.
func (l *Lake) ReadOnly() bool { return l.remote != nil && !l.remote.bucket.opts.Write }

// hasFiles says if the files of a day are there.
func (l *Lake) hasFiles(table, day string, e Entry) bool {
	if l.remote != nil {
		return len(e.Files) > 0
	}
	return len(parquetFiles(l.dayDir(table, day))) > 0
}

// Refresh looks for new days in the bucket, at most twice a minute. A folder
// needs no refresh.
func (l *Lake) Refresh(ctx context.Context) error {
	r := l.remote
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if time.Since(r.at) < fresh {
		return nil
	}
	m, version, err := r.load(ctx)
	if err != nil {
		return err
	}
	days := map[string][]string{}
	for t, entries := range m.Tables {
		for d, e := range entries {
			if len(e.Files) > 0 {
				days[t] = append(days[t], d)
			}
		}
		sort.Strings(days[t])
	}
	r.manifest, r.version, r.days, r.at = m, version, days, time.Now()
	return nil
}

func (r *remote) load(ctx context.Context) (Manifest, map[string]string, error) {
	m := Manifest{Tables: map[string]map[string]Entry{}}
	version := map[string]string{}
	list, err := r.bucket.list(ctx, manifests)
	if err != nil {
		return m, nil, err
	}
	if len(list) == 0 {
		b, err := r.bucket.read(ctx, oldManifest)
		if errors.Is(err, errNotFound) {
			return m, version, nil
		}
		if err == nil {
			err = json.Unmarshal(b, &m)
		}
		sum := sha256.Sum256(b)
		for t := range m.Tables {
			version[t] = hex.EncodeToString(sum[:])
		}
		return m, version, err
	}
	var mu sync.Mutex
	err = parallel(ctx, 16, list, func(ctx context.Context, o object) error {
		t, ok := strings.CutSuffix(strings.TrimPrefix(o.Name, manifests), ".json")
		if !ok || !tableName.MatchString(t) {
			return nil
		}
		// the name has the version, an old one is never read again
		id := sha256.Sum256([]byte(o.ETag))
		path, err := r.cache.file(ctx, manifests+t+"-"+hex.EncodeToString(id[:8])+".json", func(ctx context.Context) (io.ReadCloser, error) { return r.bucket.open(ctx, o.Name) })
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var one struct{ Days map[string]Entry }
		if err := json.Unmarshal(b, &one); err != nil {
			os.Remove(path)
			return fmt.Errorf("can't read %s of the bucket: %w", o.Name, err)
		}
		for d := range one.Days {
			if !validDay(d) {
				delete(one.Days, d)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		m.Tables[t], version[t] = one.Days, o.ETag
		return nil
	})
	return m, version, err
}

// parallel calls f for every item, at most n at a time, and stops at the
// first error.
func parallel[T any](ctx context.Context, n int, items []T, f func(context.Context, T) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	slots := make(chan struct{}, n)
	for _, x := range items {
		slots <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			if err := f(ctx, x); err != nil {
				cancel(err)
			}
		})
	}
	wg.Wait()
	return context.Cause(ctx)
}

// files are the objects of a day.
func (r *remote) files(table, day string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, f := range r.manifest.Tables[table][day].Files {
		if name := dayPath(table, day) + "/" + f; dataFile.MatchString(name) {
			out = append(out, name)
		}
	}
	return out
}

func dayPath(table, day string) string {
	return "lake/" + table + "/year=" + day[:4] + "/month=" + day[5:7] + "/date=" + day
}

var dataFile = regexp.MustCompile(`^lake/([A-Za-z0-9_][A-Za-z0-9_\-]*)/year=\d{4}/month=\d\d/date=(\d{4}-\d\d-\d\d)/[A-Za-z0-9_][A-Za-z0-9_\-.]*\.parquet$`)

// cache keeps files of the bucket on disk, and removes the ones that weren't
// used for the longest time when it is full.
type cache struct {
	dir string
	max int64

	mu   sync.Mutex
	busy map[string]*sync.Mutex
	size int64 // -1 is unknown
	init bool
}

// file returns the path of a file, which is downloaded when it isn't there.
func (c *cache) file(ctx context.Context, name string, get func(context.Context) (io.ReadCloser, error)) (string, error) {
	path := filepath.Join(c.dir, filepath.FromSlash(name))
	c.mu.Lock()
	one := c.busy[name]
	if one == nil {
		one = &sync.Mutex{}
		c.busy[name] = one
	}
	c.mu.Unlock()
	one.Lock()
	defer func() {
		one.Unlock()
		c.mu.Lock()
		delete(c.busy, name)
		c.mu.Unlock()
	}()
	if _, err := os.Stat(path); err == nil {
		now := time.Now()
		os.Chtimes(path, now, now)
		return path, nil
	}
	in, err := get(ctx)
	if err != nil {
		return "", err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	tmp := tmpName(path)
	out, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(out, in)
	if err = errors.Join(err, out.Close()); err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	c.grow(n)
	return path, nil
}

func (c *cache) grow(n int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.size += n
	if c.init && c.size <= c.max {
		return
	}
	type file struct {
		path string
		size int64
		used time.Time
	}
	var list []file
	c.size, c.init = 0, true
	filepath.WalkDir(c.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if i, err := d.Info(); err == nil {
			list = append(list, file{path, i.Size(), i.ModTime()})
			c.size += i.Size()
		}
		return nil
	})
	if c.size <= c.max {
		return
	}
	slices.SortFunc(list, func(a, b file) int { return a.used.Compare(b.used) })
	for _, f := range list {
		// what was just used may be read right now
		if c.size <= c.max*8/10 || time.Since(f.used) < time.Minute {
			break
		}
		if os.Remove(f.path) == nil {
			c.size -= f.size
		}
	}
}

// share gives the files of the bucket to DuckDB, at an address of this
// computer that nobody else knows. DuckDB can open no other address, and the
// keys of the bucket stay here.
type share struct {
	remote *remote
	base   string
	server *http.Server

	mu    sync.Mutex
	sizes map[string]int64
	err   error // the last one, DuckDB only shows its number
}

// small files are read as a whole and kept.
const small = 16 << 20

func (r *remote) start() (*share, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.share != nil {
		return r.share, nil
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &share{remote: r, base: "http://" + l.Addr().String() + "/" + rand.Text() + "/", sizes: map[string]int64{}}
	s.server = &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go s.server.Serve(l)
	r.share = s
	return s, nil
}

func (s *share) failed() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.err
	s.err = nil
	return err
}

func (s *share) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	name, ok := strings.CutPrefix("http://"+req.Host+req.URL.Path, s.base)
	m := dataFile.FindStringSubmatch(name)
	if !ok || m == nil || req.Method != http.MethodGet && req.Method != http.MethodHead {
		http.NotFound(w, req)
		return
	}
	if err := s.serve(w, req, name, m[1], m[2]); err != nil && req.Context().Err() == nil {
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
		code := http.StatusForbidden // DuckDB doesn't try again, that was done here
		if errors.Is(err, errNotFound) {
			code = http.StatusNotFound
		}
		http.Error(w, "", code)
	}
}

func (s *share) serve(w http.ResponseWriter, req *http.Request, name, table, day string) error {
	r := s.remote
	r.mu.Lock()
	known := r.manifest.Tables[table][day].ParquetBytes
	r.mu.Unlock()
	if known <= small {
		path, err := r.cache.file(req.Context(), name, func(ctx context.Context) (io.ReadCloser, error) { return r.bucket.open(ctx, name) })
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		http.ServeContent(w, req, "", time.Time{}, f)
		return nil
	}
	s.mu.Lock()
	size, ok := s.sizes[name]
	s.mu.Unlock()
	if !ok {
		var err error
		if size, err = r.bucket.size(req.Context(), name); err != nil {
			return err
		}
		s.mu.Lock()
		s.sizes[name] = size
		s.mu.Unlock()
	}
	if req.Method == http.MethodHead {
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Length", fmt.Sprint(size))
		return nil
	}
	h := http.Header{}
	if v := req.Header.Get("Range"); v != "" {
		h.Set("Range", v)
	}
	resp, err := r.bucket.do(req.Context(), http.MethodGet, r.bucket.prefix+name, nil, h)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	for _, k := range []string{"Content-Length", "Content-Range"} {
		if v := resp.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	w.Header().Set("Accept-Ranges", "bytes")
	w.WriteHeader(resp.StatusCode)
	if _, err := io.Copy(w, resp.Body); err != nil {
		panic(http.ErrAbortHandler) // half a file must not look like a whole one
	}
	return nil
}

// view is the SQL that reads a table. DuckDB only opens the days that a query
// needs.
func (r *remote) view(base, table string) string {
	r.mu.Lock()
	days := r.days[table]
	r.mu.Unlock()
	var b bytes.Buffer
	b.WriteString("[")
	for _, d := range days {
		for _, f := range r.files(table, d) {
			if b.Len() > 1 {
				b.WriteString(", ")
			}
			b.WriteString(quote(base + f))
		}
	}
	b.WriteString("]")
	return b.String()
}

// check compares the manifest with the files of the bucket.
func (r *remote) check(ctx context.Context) (Report, error) {
	out := Report{Issues: []Issue{}}
	r.mu.Lock()
	m := r.manifest
	r.mu.Unlock()
	out.Tables = len(m.Tables)
	var mu sync.Mutex
	err := parallel(ctx, 16, sortedKeys(m.Tables), func(ctx context.Context, t string) error {
		list, err := r.bucket.list(ctx, "lake/"+t+"/")
		if err != nil {
			return err
		}
		sizes := map[string]int64{}
		for _, o := range list {
			sizes[o.Name] = o.Size
		}
		mu.Lock()
		defer mu.Unlock()
		for _, d := range sortedKeys(m.Tables[t]) {
			e := m.Tables[t][d]
			out.Days++
			out.Rows += e.Rows
			if e.Rows > 0 && len(e.Files) == 0 {
				out.Issues = append(out.Issues, Issue{"missing", t, d, "the manifest has rows but no file"})
				continue
			}
			var total int64
			for _, f := range e.Files {
				size, ok := sizes[dayPath(t, d)+"/"+f]
				if !ok {
					out.Issues = append(out.Issues, Issue{"missing", t, d, f + " isn't in the bucket"})
					total = -1
					break
				}
				out.Files++
				total += size
			}
			if total >= 0 && total != e.ParquetBytes {
				out.Issues = append(out.Issues, Issue{"size_mismatch", t, d, fmt.Sprintf("%d bytes in the bucket, the manifest says %d", total, e.ParquetBytes)})
			}
		}
		return nil
	})
	sort.SliceStable(out.Issues, func(i, j int) bool { return out.Issues[i].Table < out.Issues[j].Table })
	return out, err
}

// extensions is another folder for the extensions of DuckDB, for the tests.
var extensions string

func (l *Lake) extensionDir() string {
	if extensions != "" {
		return extensions
	}
	return filepath.Join(l.root, "extensions")
}

// versions changes for a table when its files change. A folder has none, there
// DuckDB looks for the files itself.
func (l *Lake) versions() map[string]string {
	if l.remote == nil {
		return nil
	}
	l.remote.mu.Lock()
	defer l.remote.mu.Unlock()
	return l.remote.version
}
