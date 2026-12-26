package lake

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Plan is what a download would do.
type Plan struct {
	Dataset       Dataset      `json:"-"`
	Files         []RemoteFile `json:"-"`
	Table         string       `json:"table"`
	From          string       `json:"from"`
	To            string       `json:"to"`
	FilesToFetch  int          `json:"files_to_fetch"`
	FilesUpToDate int          `json:"files_up_to_date"`
	DownloadBytes int64        `json:"download_bytes"`
	Missing       []string     `json:"missing,omitempty" jsonschema:"days to download, as ranges"`
}

// Syncer downloads days into a lake.
type Syncer struct {
	Lake     *Lake
	Source   *Source
	REST     *REST
	MemoryMB int
	Jobs     int
}

// Plan lists the days between from and to that aren't here, or that changed.
func (s *Syncer) Plan(ctx context.Context, d Dataset, from, to string, force bool) (Plan, error) {
	p := Plan{Dataset: d, Table: d.Table, From: from, To: to}
	if from > to {
		return p, fmt.Errorf("from is after to: %s, %s", from, to)
	}
	if d.LiveOnly() {
		return p, nil // there is nothing to download
	}
	if err := s.Lake.Refresh(ctx); err != nil {
		return p, err
	}
	m, err := s.Lake.Manifest()
	if err != nil {
		return p, err
	}
	if d.rest != nil {
		s.planREST(&p, m.Tables[d.Table], force)
		return p, nil
	}
	files, err := s.Source.List(ctx, d.Prefix, from, to)
	if err != nil {
		return p, err
	}
	var all, missing []string
	for _, f := range files {
		all = append(all, f.Day)
		e, ok := m.Tables[d.Table][f.Day]
		if ok && !force && e.ETag != nil && *e.ETag == f.ETag && e.RemoteSize == f.Size &&
			(e.Rows == 0 || s.Lake.hasFiles(d.Table, f.Day, e)) {
			p.FilesUpToDate++
			continue
		}
		p.Files = append(p.Files, f)
		p.DownloadBytes += f.Size
		missing = append(missing, f.Day)
	}
	p.FilesToFetch = len(p.Files)
	p.Missing = ranges(all, missing)
	return p, nil
}

// ranges joins days that follow each other in all, like "2025-01-02 to
// 2025-01-06".
func ranges(all, days []string) []string {
	at := map[string]int{}
	for i, d := range all {
		at[d] = i
	}
	var out []string
	for i := 0; i < len(days); {
		j := i
		for j+1 < len(days) && at[days[j+1]] == at[days[j]]+1 {
			j++
		}
		if i == j {
			out = append(out, days[i])
		} else {
			out = append(out, days[i]+" to "+days[j])
		}
		i = j + 1
	}
	return out
}

// Progress of a running download.
type Progress struct {
	Files, Failed, Rows, Bytes atomic.Int64

	mu     sync.Mutex
	errors []string
}

func (p *Progress) fail(day string, err error) {
	p.Failed.Add(1)
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.errors) < 20 {
		p.errors = append(p.errors, day+": "+err.Error())
	}
}

// Errors are the first errors of the days that failed.
func (p *Progress) Errors() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.errors...)
}

// Run downloads the files of a plan. A day that fails doesn't stop the
// others, and days that are done stay when it is canceled.
func (s *Syncer) Run(ctx context.Context, plan Plan, p *Progress) error {
	if s.Lake.ReadOnly() {
		return ErrReadOnly
	}
	if r := s.Lake.remote; r != nil {
		if err := r.writable(ctx); err != nil {
			return err
		}
		// what can't be deleted now is deleted the next time
		defer r.clean(ctx, plan.Table)
	}
	tmp := filepath.Join(s.Lake.tmpDir(), plan.Table)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	removeStale(tmp)
	memory := s.MemoryMB
	if memory <= 0 {
		memory = 4096
	}
	db, err := openDB(memory, filepath.Join(s.Lake.tmpDir(), "duckdb"))
	if err != nil {
		return err
	}
	defer db.Close()

	files := make(chan RemoteFile)
	var convert sync.Mutex // one at a time, it uses every core
	var wg sync.WaitGroup
	for range max(1, min(s.Jobs, len(plan.Files))) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range files {
				rows, err := func() (int64, error) {
					dir, err := os.MkdirTemp(tmp, f.Day+"-*.tmp")
					if err != nil {
						return 0, err
					}
					defer os.RemoveAll(dir)
					out := filepath.Join(dir, "day")
					if err := os.Mkdir(out, 0o755); err != nil {
						return 0, err
					}
					if plan.Dataset.rest != nil {
						return s.runREST(ctx, db, &convert, plan.Dataset, f, dir, out, p)
					}
					csv := filepath.Join(dir, "day.csv.gz")
					if err := s.Source.Download(ctx, f, csv, func(n int64) { p.Bytes.Add(n) }); err != nil {
						return 0, err
					}
					convert.Lock()
					defer convert.Unlock()
					rows, size, err := s.Lake.convert(ctx, db, plan.Dataset, csv, out)
					if err != nil {
						return 0, clean(err)
					}
					e := Entry{Key: f.Key, ETag: &f.ETag, RemoteSize: f.Size, Rows: rows, ParquetBytes: size, ConvertedAt: time.Now().UTC()}
					return rows, s.Lake.commit(ctx, out, plan.Table, f.Day, e)
				}()
				switch {
				case ctx.Err() != nil:
				case err != nil:
					p.fail(f.Day, err)
				default:
					p.Files.Add(1)
					p.Rows.Add(rows)
				}
			}
		}()
	}
feed:
	for _, f := range plan.Files {
		select {
		case files <- f:
		case <-ctx.Done():
			break feed
		}
	}
	close(files)
	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if n := p.Failed.Load(); n > 0 {
		return fmt.Errorf("%d of %d days failed", n, len(plan.Files))
	}
	return nil
}

// removeStale removes what an interrupted download left, after a day.
func removeStale(dir string) {
	list, _ := os.ReadDir(dir)
	for _, d := range list {
		if info, err := d.Info(); err == nil && filepath.Ext(d.Name()) == ".tmp" && time.Since(info.ModTime()) > 24*time.Hour {
			os.RemoveAll(filepath.Join(dir, d.Name()))
		}
	}
}

// Report is the result of Verify.
type Report struct {
	Tables int     `json:"tables"`
	Days   int     `json:"days"`
	Files  int     `json:"files"`
	Rows   int64   `json:"rows"`
	Issues []Issue `json:"issues"`
}

// Verify compares the manifest with the files. Deep also opens every file and
// counts its rows.
func (l *Lake) Verify(ctx context.Context, deep bool) (Report, error) {
	if l.remote != nil {
		if deep {
			return Report{}, errors.New("deep would read every file of the bucket, it is only for a lake in a folder")
		}
		return l.remote.check(ctx)
	}
	r := Report{Issues: []Issue{}}
	m, err := l.Manifest()
	if err != nil {
		return r, err
	}
	names := map[string]bool{}
	for t := range m.Tables {
		names[t] = true
	}
	for _, t := range l.Tables() {
		names[t] = true
	}
	r.Tables = len(names)
	db, err := openDB(1024, filepath.Join(l.tmpDir(), "duckdb"), l.TablesDir())
	if err != nil {
		return r, err
	}
	defer db.Close()
	for _, t := range sortedKeys(names) {
		for _, day := range sortedKeys(m.Tables[t]) {
			if ctx.Err() != nil {
				return r, ctx.Err()
			}
			e := m.Tables[t][day]
			r.Days++
			files := parquetFiles(l.dayDir(t, day))
			r.Files += len(files)
			if len(files) == 0 {
				if e.Rows > 0 {
					r.Issues = append(r.Issues, Issue{"missing", t, day, "in the manifest but there is no file"})
				}
				continue
			}
			if !deep {
				r.Rows += e.Rows
				continue
			}
			var rows int64
			for _, f := range files {
				var n int64
				if err = db.QueryRowContext(ctx, "SELECT coalesce(sum(num_rows), 0)::BIGINT FROM parquet_file_metadata("+quote(f)+")").Scan(&n); err != nil {
					r.Issues = append(r.Issues, Issue{"unreadable", t, day, filepath.Base(f) + ": " + clean(err).Error()})
					break
				}
				rows += n
			}
			r.Rows += rows
			if err == nil && rows != e.Rows {
				r.Issues = append(r.Issues, Issue{"row_mismatch", t, day, fmt.Sprintf("%d rows in the files, the manifest says %d", rows, e.Rows)})
			}
			err = nil
		}
		for _, day := range l.Days(t) {
			if _, ok := m.Tables[t][day]; !ok {
				r.Issues = append(r.Issues, Issue{"orphan", t, day, "there are files but it isn't in the manifest"})
			}
		}
	}
	tmp, err := os.ReadDir(l.tmpDir())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return r, err
	}
	for _, d := range tmp {
		if list, _ := os.ReadDir(filepath.Join(l.tmpDir(), d.Name())); len(list) > 0 && d.Name() != "duckdb" {
			r.Issues = append(r.Issues, Issue{"stale_tmp", d.Name(), "", fmt.Sprintf("%d items in tmp, normal only during a download", len(list))})
		}
	}
	return r, nil
}
