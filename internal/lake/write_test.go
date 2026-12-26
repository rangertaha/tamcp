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
	"sync"
	"testing"
	"time"
)

// buckets are the ones to test with. With TAMCP_S3 there is also a real one,
// like TAMCP_S3=http://127.0.0.1:9000 with the keys in AWS_*, and a bucket lake.
// TAMCP_GS is a folder of Google Cloud Storage for it, like gs://bucket/test. Its
// files stay there.
func buckets(t *testing.T, f func(t *testing.T, c *cloud, url string, o BucketOptions)) {
	t.Run("google", func(t *testing.T) {
		c := newCloud(t)
		c.writes = true
		f(t, c, "gs://b/data", BucketOptions{Anonymous: true, Write: true})
	})
	t.Run("s3", func(t *testing.T) {
		c := newCloud(t)
		c.writes = true
		f(t, c, "s3://b/data", BucketOptions{AccessKey: "a", SecretKey: "s", Write: true})
	})
	if u := os.Getenv("TAMCP_S3"); u != "" {
		t.Run("real", func(t *testing.T) {
			f(t, nil, fmt.Sprintf("s3://lake/%d", time.Now().UnixNano()), BucketOptions{Endpoint: u, AccessKey: os.Getenv("AWS_ACCESS_KEY_ID"), SecretKey: os.Getenv("AWS_SECRET_ACCESS_KEY"), Write: true})
		})
	}
	if u := os.Getenv("TAMCP_GS"); u != "" {
		t.Run("gs", func(t *testing.T) {
			f(t, nil, fmt.Sprintf("%s/%d", u, time.Now().UnixNano()), BucketOptions{Write: true})
		})
	}
}

func inBucket(t *testing.T, c *cloud, url string, o BucketOptions) *Lake {
	t.Helper()
	if c != nil {
		return c.lake(t, url, o)
	}
	return (&cloud{Server: &httptest.Server{URL: o.Endpoint}}).lake(t, url, o)
}

func again(t *testing.T, l *Lake) Manifest {
	t.Helper()
	l.remote.at = time.Time{}
	if err := l.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	m, _ := l.Manifest()
	return m
}

func TestDownloadToBucket(t *testing.T) {
	old := partSize
	partSize = 5 << 20
	t.Cleanup(func() { partSize = old })
	buckets(t, func(t *testing.T, c *cloud, url string, o BucketOptions) {
		ctx := context.Background()
		days := weekdays("2025-01-02", 6)
		source := "file://" + mirror(t, days)
		a, b := inBucket(t, c, url, o), inBucket(t, c, url, o)
		sync1 := &Syncer{Lake: a, Source: &Source{Endpoint: source}, MemoryMB: 512, Jobs: 3}
		sync2 := &Syncer{Lake: b, Source: &Source{Endpoint: source}, MemoryMB: 512, Jobs: 3}

		// two computers download at the same time, and no day gets lost
		var wg sync.WaitGroup
		for _, x := range []struct {
			s        *Syncer
			from, to string
		}{{sync1, days[0], days[3]}, {sync2, days[2], days[5]}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				d, _ := FindDataset("stocks_day")
				plan, err := x.s.Plan(ctx, d, x.from, x.to, false)
				if err != nil {
					t.Error(err)
					return
				}
				p := &Progress{}
				if err := x.s.Run(ctx, plan, p); err != nil {
					t.Error(err, p.Errors())
				}
			}()
		}
		wg.Wait()
		for _, l := range []*Lake{a, b} {
			m := again(t, l)
			if n := len(m.Tables["stocks_day"]); n != 6 {
				t.Errorf("%d days", n)
			}
			if r := query(t, l, "SELECT count(*), count(DISTINCT date), typeof(any_value(transactions)) FROM stocks_day"); fmt.Sprint(r.Rows) != "[[18 6 BIGINT]]" {
				t.Error(r.Rows)
			}
			if v, err := l.Verify(ctx, false); err != nil || len(v.Issues) != 0 || v.Rows != 18 {
				t.Errorf("%+v %v", v, err)
			}
		}
		if m, err := a.Meta("stocks_day"); err != nil || m.Prefix != "us_stocks_sip/day_aggs_v1" || !slices.Equal(m.SortedBy, []string{"ticker", "window_start"}) {
			t.Errorf("%+v %v", m, err)
		}
		d, _ := FindDataset("stocks_day")
		if plan, err := sync1.Plan(ctx, d, days[0], days[5], false); err != nil || plan.FilesUpToDate != 6 {
			t.Errorf("%+v %v", plan, err)
		}

		// a day that is downloaded again replaces its file, which stays an hour
		files := func(l *Lake) []object {
			list, err := l.remote.bucket.list(ctx, "lake/stocks_day/")
			if err != nil {
				t.Fatal(err)
			}
			return slices.DeleteFunc(list, func(o object) bool { return !strings.HasSuffix(o.Name, ".parquet") })
		}
		before := len(files(a))
		plan, _ := sync1.Plan(ctx, d, days[0], days[0], true)
		if err := sync1.Run(ctx, plan, &Progress{}); err != nil {
			t.Fatal(err)
		}
		s, err := a.remote.readShard(ctx, "stocks_day")
		if err != nil || len(files(a)) != before+1 || len(s.Garbage) != before+1-6 {
			t.Errorf("%d files, %d before, %+v %v", len(files(a)), before, s.Garbage, err)
		}
		if err := a.remote.editShard(ctx, "stocks_day", func(s *shard) error {
			for i := range s.Garbage {
				s.Garbage[i].Since = time.Now().Add(-2 * time.Hour)
			}
			// these must never be deleted
			s.Garbage = append(s.Garbage, garbage{dayPath("stocks_day", days[1]) + "/" + s.Days[days[1]].Files[0], time.Time{}},
				garbage{"lake/other/year=2025/month=01/date=2025-01-02/x.parquet", time.Time{}}, garbage{"state/manifest/stocks_day.json", time.Time{}})
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := a.remote.clean(ctx, "stocks_day"); err != nil {
			t.Error(err)
		}
		if n := len(files(a)); n != 6 {
			t.Errorf("%d files stay", n)
		}
		if s, err := a.remote.readShard(ctx, "stocks_day"); err != nil || len(s.Garbage) != 3 || len(s.Days) != 6 {
			t.Errorf("%+v %v", s, err)
		}
		again(t, a)
		if v, err := a.Verify(ctx, false); err != nil || len(v.Issues) != 0 {
			t.Errorf("%+v %v", v, err)
		}

		// large files go in parts
		big := make([]byte, 12<<20+5)
		for i := range big {
			big[i] = byte(i >> 8 * i)
		}
		path := filepath.Join(t.TempDir(), "big")
		os.WriteFile(path, big, 0o644)
		if err := a.remote.bucket.upload(ctx, path, "tmp/a b+c/big"); err != nil {
			t.Fatal(err)
		}
		if got, err := a.remote.bucket.read(ctx, "tmp/a b+c/big"); err != nil || string(got) != string(big) {
			t.Errorf("%d bytes, %v", len(got), err)
		}
		if err := a.remote.bucket.delete(ctx, "tmp/a b+c/big"); err != nil {
			t.Error(err)
		}
		if _, err := a.remote.bucket.size(ctx, "tmp/a b+c/big"); err != errNotFound {
			t.Error(err)
		}
		if list, _ := a.remote.bucket.list(ctx, "state/check"); len(list) != 0 {
			t.Error("the checks left", list)
		}
	})
}

func TestLiveInBucket(t *testing.T) {
	buckets(t, func(t *testing.T, c *cloud, url string, o BucketOptions) {
		ctx := context.Background()
		at := time.Date(2025, 1, 2, 15, 0, 0, 0, time.UTC)
		u := massive(t, "", bar("AM", "sym", "AAPL", at, 1))
		l, other := inBucket(t, c, url, o), inBucket(t, c, url, o)
		run := func(l *Lake) (LiveStatus, error) {
			x, err := l.StartLive(LiveOptions{Key: "key", URL: u, Feeds: []string{"stocks_minute"}})
			if err != nil {
				return LiveStatus{}, err
			}
			until(t, x, func(s LiveStatus) bool { return s.Feeds[0].Buffered == 1 })
			return x.Stop(), nil
		}
		for range 2 {
			if s, err := run(l); err != nil || s.Error != nil || s.Feeds[0].Written != 1 {
				t.Fatalf("%+v %v", s, err)
			}
		}
		count := func(want string) {
			t.Helper()
			again(t, l)
			if r := query(t, l, "SELECT count(*), sum(close) FROM stocks_minute"); fmt.Sprint(r.Rows) != want {
				t.Error(r.Rows)
			}
		}
		count("[[2 2]]")
		if _, err := run(other); err == nil || !strings.Contains(err.Error(), "another program") {
			t.Error(err)
		}

		// the flat file replaces them
		dir := t.TempDir()
		write(t, filepath.Join(dir, "us_stocks_sip/minute_aggs_v1/2025/01/2025-01-02.csv.gz"),
			fmt.Sprintf("ticker,volume,open,close,high,low,window_start,transactions\nAAPL,1,7,7,7,7,%d,3\nSPY,1,8,8,8,8,%[1]d,3\n", at.UnixNano()))
		s := &Syncer{Lake: l, Source: &Source{Endpoint: "file://" + dir}, MemoryMB: 512, Jobs: 1}
		download(t, s, "stocks_minute", "2025-01-02", "2025-01-02")
		count("[[2 15]]")
		if s, err := run(l); err != nil || s.Feeds[0].Skipped != 1 {
			t.Errorf("%+v %v", s, err)
		}
		count("[[2 15]]")
		if s, err := l.remote.readShard(ctx, "stocks_minute"); err != nil || len(s.Garbage) != 2 {
			t.Errorf("%+v %v", s, err)
		}
	})
}

// A write whose answer gets lost isn't done twice, and nothing is deleted that
// a manifest may have.
func TestLostAnswers(t *testing.T) {
	t.Parallel()
	c := newCloud(t)
	c.writes = true
	ctx := context.Background()
	l := c.lake(t, "gs://b", BucketOptions{Anonymous: true, Write: true})
	if err := l.remote.writable(ctx); err != nil {
		t.Fatal(err)
	}
	first := map[string]bool{}
	c.set(func() {
		c.lose = func(r *http.Request) bool {
			k := r.Method + r.URL.String()
			defer func() { first[k] = true }()
			return !first[k]
		}
	})
	file := filepath.Join(t.TempDir(), "part-00000.parquet")
	os.WriteFile(file, []byte("rows"), 0o644)
	for range 2 {
		if ok, err := l.appendDay(ctx, file, "live-x-1.parquet", "stocks_minute", "2025-01-02", 1, 4); !ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	if e := again(t, l).Tables["stocks_minute"]["2025-01-02"]; e.Rows != 1 || len(e.Files) != 1 {
		t.Errorf("%+v", e)
	}
	if err := l.commit(ctx, filepath.Dir(file), "stocks_minute", "2025-01-02", Entry{Key: "flat", Rows: 5, ParquetBytes: 4}); err != nil {
		t.Fatal(err)
	}
	if e := again(t, l).Tables["stocks_minute"]["2025-01-02"]; e.Rows != 5 || len(e.Files) != 1 || !strings.HasSuffix(e.Files[0], "-part-00000.parquet") {
		t.Errorf("%+v", e)
	}
}

func TestBucketsThatCannotBeWritten(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c := newCloud(t)
	c.writes, c.loose = true, true
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "part-00000.parquet"), []byte("x"), 0o644)
	commit := func(l *Lake) error { return l.commit(ctx, dir, "stocks_day", "2025-01-02", Entry{Rows: 1}) }
	for _, u := range []string{"gs://b", "s3://b"} {
		o := BucketOptions{Write: true, Anonymous: true}
		if err := commit(c.lake(t, u, o)); err == nil || !strings.Contains(err.Error(), "ignores the conditions") {
			t.Error(u, err)
		}
	}
	if len(c.objects) != 0 {
		t.Error("something stays", len(c.objects))
	}
	c.set(func() { c.loose = false; c.objects[oldManifest] = []byte(`{"tables":{}}`) })
	if err := commit(c.lake(t, "s3://b", BucketOptions{Write: true, Anonymous: true})); err == nil || !strings.Contains(err.Error(), "old massive-mcp") {
		t.Error(err)
	}
	// a manifest that can't be read is never replaced
	c.set(func() { delete(c.objects, oldManifest); c.objects["state/manifest/stocks_day.json"] = []byte("{half") })
	if err := commit(c.lake(t, "s3://b", BucketOptions{Write: true, Anonymous: true})); err == nil || !strings.Contains(err.Error(), "can't read the manifest") {
		t.Error(err)
	}
	if string(c.objects["state/manifest/stocks_day.json"]) != "{half" {
		t.Error("it was replaced")
	}
	c.set(func() {
		c.fail = func(r *http.Request) int {
			if r.Method == "PUT" {
				return 403
			}
			return 0
		}
	})
	if err := commit(c.lake(t, "s3://b", BucketOptions{Write: true, Anonymous: true})); err == nil || !strings.Contains(err.Error(), "create, change and delete") {
		t.Error(err)
	}
	if err := commit(c.lake(t, "s3://b", BucketOptions{Anonymous: true})); err != ErrReadOnly {
		t.Error(err)
	}
	if _, err := OpenBucket("gs://b", BucketOptions{AccessKey: "a", Write: true}); err == nil {
		t.Error("an HMAC key of Google can write")
	}
}

// The manifest has the names and the order that massive-mcp writes.
func TestShardFormat(t *testing.T) {
	const text = `{"days":{"2025-01-02":{"key":"k","etag":null,"remote_size":0,"rows":1,"parquet_bytes":2,"converted_at":"2025-01-03T00:00:00.123456789Z","files":["a.parquet"]}},"garbage":[{"path":"lake/t/x.parquet","since":"2025-01-03T00:00:00Z"}]}`
	var s shard
	if err := json.Unmarshal([]byte(text), &s); err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(s); string(b) != text {
		t.Error(string(b))
	}
}
