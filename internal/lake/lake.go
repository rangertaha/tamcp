// Package lake keeps market data in a folder of Parquet files and queries it
// with SQL. The layout is the one of massive-mcp, so both can use the same
// folder:
//
//	<root>/lake/<table>/year=YYYY/month=MM/date=YYYY-MM-DD/part-00000.parquet
//	<root>/lake/<table>/_table.json   where the table comes from and its types
//	<root>/state/manifest.json        what was downloaded, per table and day
//	<root>/tmp/                       days being written
//	<root>/exports/                   query results written to files
package lake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

// DayFormat is how days are written, in the manifest and everywhere else.
// Days are strings, they sort by date.
const DayFormat = "2006-01-02"

// Lake is a folder with tables, or a bucket.
type Lake struct {
	root   string
	remote *remote // nil for a folder
}

// Entry is one downloaded day of a table.
type Entry struct {
	Key          string    `json:"key"`
	ETag         *string   `json:"etag"`
	RemoteSize   int64     `json:"remote_size"`
	Rows         int64     `json:"rows"`
	ParquetBytes int64     `json:"parquet_bytes"`
	ConvertedAt  time.Time `json:"converted_at"`
	Files        []string  `json:"files,omitempty"` // only in a bucket
}

// Manifest is table -> day -> entry.
type Manifest struct {
	Tables map[string]map[string]Entry `json:"tables"`
}

// Meta is a table's _table.json.
type Meta struct {
	Prefix    string            `json:"prefix"`
	SortedBy  []string          `json:"sorted_by"`
	Columns   map[string]string `json:"columns"`
	SortKnown bool              `json:"sort_known"`
}

var tableName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_\-]*$`)

// Open uses the folder root, which is made when something is written to it.
func Open(root string) (*Lake, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	return &Lake{root: abs}, nil
}

// Location is where the tables are.
func (l *Lake) Location() string {
	if l.remote != nil {
		return l.remote.bucket.URL()
	}
	return l.root
}

func (l *Lake) Root() string       { return l.root }
func (l *Lake) TablesDir() string  { return filepath.Join(l.root, "lake") }
func (l *Lake) ExportsDir() string { return filepath.Join(l.root, "exports") }
func (l *Lake) tmpDir() string     { return filepath.Join(l.root, "tmp") }
func (l *Lake) manifestPath() string {
	return filepath.Join(l.root, "state", "manifest.json")
}

func (l *Lake) dayDir(table, day string) string {
	return filepath.Join(l.TablesDir(), table, "year="+day[:4], "month="+day[5:7], "date="+day)
}

func parquetFiles(dir string) []string {
	m, _ := filepath.Glob(filepath.Join(escapeGlob(dir), "*.parquet"))
	return m
}

func escapeGlob(s string) string {
	if os.PathSeparator == '\\' {
		return s // Windows has no escape
	}
	return regexp.MustCompile(`([*?\[\\])`).ReplaceAllString(s, `\$1`)
}

// Manifest reads what was downloaded.
func (l *Lake) Manifest() (Manifest, error) {
	if r := l.remote; r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.manifest, nil
	}
	m := Manifest{Tables: map[string]map[string]Entry{}}
	b, err := os.ReadFile(l.manifestPath())
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("can't read %s: %w", l.manifestPath(), err)
	}
	if m.Tables == nil {
		m.Tables = map[string]map[string]Entry{}
	}
	return m, nil
}

// update changes the manifest under a lock that other processes respect.
func (l *Lake) update(change func(*Manifest) error) error {
	if l.remote != nil {
		return ErrReadOnly
	}
	unlock, err := lockFile(filepath.Join(l.root, "state", "manifest.lock"))
	if err != nil {
		return err
	}
	defer unlock()
	m, err := l.Manifest()
	if err != nil {
		return err
	}
	if err := change(&m); err != nil {
		return err
	}
	return writeJSON(l.manifestPath(), m)
}

var tmpCount atomic.Int64

func tmpName(path string) string {
	return fmt.Sprintf("%s.%d-%d-%d.tmp", path, os.Getpid(), tmpCount.Add(1), time.Now().Nanosecond())
}

// writeJSON replaces a file in one step.
func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := tmpName(path)
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func (l *Lake) metaPath(table string) string {
	return filepath.Join(l.TablesDir(), table, "_table.json")
}

// Meta reads a table's _table.json. It is nil when there is none.
func (l *Lake) Meta(table string) (*Meta, error) {
	var b []byte
	var err error
	if l.remote != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		b, err = l.remote.bucket.read(ctx, "lake/"+table+"/_table.json")
	} else {
		b, err = os.ReadFile(l.metaPath(table))
	}
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m := Meta{SortKnown: true}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("can't read %s: %w", l.metaPath(table), err)
	}
	return &m, nil
}

// updateMeta changes a table's _table.json under the lock.
func (l *Lake) updateMeta(table string, change func(*Meta)) (Meta, error) {
	if l.remote != nil {
		var m Meta
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		err := l.remote.edit(ctx, "lake/"+table+"/_table.json", func(old []byte) (any, error) {
			m = Meta{SortKnown: old != nil}
			if old != nil {
				if err := json.Unmarshal(old, &m); err != nil {
					return nil, fmt.Errorf("can't read _table.json of %s in the bucket: %w", table, err)
				}
			}
			m.edit(change)
			return m, nil
		})
		return m, err
	}
	unlock, err := lockFile(filepath.Join(l.root, "state", "manifest.lock"))
	if err != nil {
		return Meta{}, err
	}
	defer unlock()
	m, err := l.Meta(table)
	if err != nil {
		return Meta{}, err
	}
	if m == nil {
		m = &Meta{}
	}
	m.edit(change)
	return *m, writeJSON(l.metaPath(table), m)
}

func (m *Meta) edit(change func(*Meta)) {
	if m.Columns == nil {
		m.Columns = map[string]string{}
	}
	if m.SortedBy == nil {
		m.SortedBy = []string{}
	}
	change(m)
}

// Tables lists the tables that have a Parquet file.
func (l *Lake) Tables() []string {
	if r := l.remote; r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		return sortedKeys(r.days)
	}
	dirs, _ := os.ReadDir(l.TablesDir())
	out := []string{}
	for _, d := range dirs {
		if d.IsDir() && tableName.MatchString(d.Name()) && hasParquet(filepath.Join(l.TablesDir(), d.Name())) {
			out = append(out, d.Name())
		}
	}
	return out
}

func hasParquet(dir string) bool {
	found := false
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".parquet") {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// Days lists the days of a table that have a file, the oldest first.
func (l *Lake) Days(table string) []string {
	if r := l.remote; r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		return slices.Clone(r.days[table])
	}
	out := []string{}
	base := filepath.Join(l.TablesDir(), table)
	years, _ := os.ReadDir(base)
	for _, y := range years {
		months, _ := os.ReadDir(filepath.Join(base, y.Name()))
		for _, m := range months {
			days, _ := os.ReadDir(filepath.Join(base, y.Name(), m.Name()))
			for _, d := range days {
				day, ok := strings.CutPrefix(d.Name(), "date=")
				if !ok || !validDay(day) {
					continue
				}
				if len(parquetFiles(filepath.Join(base, y.Name(), m.Name(), d.Name()))) > 0 {
					out = append(out, day)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

func validDay(s string) bool {
	_, err := time.Parse(DayFormat, s)
	return err == nil
}

// commit puts a written day in place and records it. The day is never half
// there: the folder is swapped in one step, and put back when that fails.
func (l *Lake) commit(ctx context.Context, staging, table, day string, e Entry) error {
	if l.remote != nil {
		return l.remote.commit(ctx, staging, table, day, e)
	}
	dest := l.dayDir(table, day)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	old := ""
	// a snapshot replaces the ones before it
	var gone []string
	// the swap is under the lock too, or a live feed could add to the new files
	err := l.update(func(m *Manifest) error {
		if _, err := os.Stat(dest); err == nil {
			old = tmpName(filepath.Join(l.tmpDir(), table, "old-"+day))
			if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
				return err
			}
			if err := os.Rename(dest, old); err != nil {
				old = ""
				return err
			}
		}
		if err := os.Rename(staging, dest); err != nil {
			if old != "" {
				if back := os.Rename(old, dest); back != nil {
					err = fmt.Errorf("%w, and the previous files stay in %s: %v", err, old, back)
				}
				old = ""
			}
			return err
		}
		if m.Tables[table] == nil {
			m.Tables[table] = map[string]Entry{}
		}
		if snapshotKey(e.Key) {
			for d := range m.Tables[table] {
				if d != day {
					gone = append(gone, d)
					delete(m.Tables[table], d)
				}
			}
		}
		m.Tables[table][day] = e
		return nil
	})
	if old != "" {
		os.RemoveAll(old)
	}
	if err != nil {
		return err
	}
	for _, d := range gone {
		if err := os.RemoveAll(l.dayDir(table, d)); err != nil {
			return err
		}
	}
	return nil
}

// appendDay adds a file of a live feed to a day. It is false when the day came
// from somewhere else, then it is complete and nothing is added.
// The name has to be the same when it is tried again.
func (l *Lake) appendDay(ctx context.Context, file, name, table, day string, rows, size int64) (added bool, err error) {
	if l.remote != nil {
		return l.remote.append(ctx, file, name, table, day, rows, size)
	}
	dir := l.dayDir(table, day)
	err = l.update(func(m *Manifest) error {
		e, ok := m.Tables[table][day]
		if ok && !strings.HasPrefix(e.Key, livePrefix) || !ok && len(parquetFiles(dir)) > 0 {
			return nil
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := os.Rename(file, filepath.Join(dir, name)); err != nil {
			return err
		}
		added = true
		if m.Tables[table] == nil {
			m.Tables[table] = map[string]Entry{}
		}
		m.Tables[table][day] = Entry{Key: livePrefix + table + "/" + day, Rows: e.Rows + rows, ParquetBytes: e.ParquetBytes + size, ConvertedAt: time.Now().UTC()}
		return nil
	})
	if err != nil && added {
		os.Remove(filepath.Join(dir, name)) // it will be written again
	}
	return added && err == nil, err
}

// Issue is something wrong with a day.
type Issue struct {
	Kind   string `json:"kind"`
	Table  string `json:"table"`
	Day    string `json:"date,omitempty"`
	Detail string `json:"detail"`
}
