//go:build e2e

package e2e

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// bucketServer keeps objects in memory, with the conditions of a write.
func bucketServer(t *testing.T) *httptest.Server {
	type object struct {
		data    string
		version int
	}
	var mu sync.Mutex
	objects := map[string]object{}
	count := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		name := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/b"), "/")
		o, there := objects[name]
		switch {
		case r.Method == "DELETE":
			delete(objects, name)
		case r.Method == "PUT":
			if g := r.Header.Get("X-Goog-If-Generation-Match"); g != "" && g != fmt.Sprint(o.version) {
				w.WriteHeader(412)
				return
			}
			data, _ := io.ReadAll(r.Body)
			count++
			objects[name] = object{string(data), count}
		case name == "":
			var names []string
			for n := range objects {
				if strings.HasPrefix(n, r.URL.Query().Get("prefix")) {
					names = append(names, n)
				}
			}
			slices.Sort(names)
			fmt.Fprint(w, "<ListBucketResult>")
			for _, n := range names {
				fmt.Fprintf(w, "<Contents><Key>%s</Key><Size>%d</Size><ETag>&quot;%d&quot;</ETag></Contents>", html.EscapeString(n), len(objects[n].data), objects[n].version)
			}
			fmt.Fprint(w, "</ListBucketResult>")
		case !there:
			w.WriteHeader(404)
		default:
			w.Header().Set("ETag", fmt.Sprintf(`"%d"`, o.version))
			w.Header().Set("X-Goog-Generation", fmt.Sprint(o.version))
			w.Header().Set("Content-Length", fmt.Sprint(len(o.data)))
			if r.Method == "GET" {
				io.WriteString(w, o.data)
			}
		}
	}))
	t.Cleanup(s.Close)
	return s
}

// With write the downloads go to the bucket.
func TestDownloadToBucket(t *testing.T) {
	t.Parallel()
	mirror := t.TempDir()
	dir := filepath.Join(mirror, "us_stocks_sip/day_aggs_v1/2025/01")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"2025-01-06", "2025-01-07", "2025-01-08"} {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		fmt.Fprint(z, "ticker,volume,open,close,high,low,window_start,transactions\nAAPL,1,1,1,1,1,1736139600000000000,1\n")
		z.Close()
		if err := os.WriteFile(filepath.Join(dir, d+".csv.gz"), b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bucket := bucketServer(t)
	config := fmt.Sprintf("tool \"lake\" {\n enabled = true\n url = \"gs://b/x\"\n s3 {\n  endpoint = %q\n }\n bucket {\n  endpoint = %q\n  anonymous = true\n  write = true\n }\n}\n", "file://"+mirror, bucket.URL)
	s := start(t, config)
	days := map[string]any{"dataset": "stocks_day", "from": "2025-01-06", "to": "2025-01-08"}
	s.ok(t, "sync_start", days, &jobs{})
	if j := s.wait(t, "sync_status"); len(j.Jobs) != 1 || j.Jobs[0].State != "done" || j.Jobs[0].DaysDone != 3 {
		t.Fatalf("the download is %+v", j)
	}
	// another computer has the same days
	other := start(t, config)
	for _, x := range []*server{s, other} {
		var plan struct {
			Fetch int `json:"files_to_fetch"`
		}
		if x.ok(t, "sync_plan", days, &plan); plan.Fetch != 0 {
			t.Error("still to download:", plan.Fetch)
		}
		var report struct {
			Days, Rows int
			Issues     []any
		}
		if x.ok(t, "verify_lake", map[string]any{}, &report); report.Days != 3 || report.Rows != 3 || len(report.Issues) != 0 {
			t.Errorf("%+v", report)
		}
	}
}
