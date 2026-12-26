package lake

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/duckdb/duckdb-go/v2"
)

// Options limit what a query can use.
type Options struct {
	MemoryMB int
	Timeout  time.Duration
}

// Engine runs SQL over the tables of a lake. Queries can only read, and only
// the folder of the lake.
type Engine struct {
	lake *Lake
	opts Options

	mu    sync.Mutex
	db    *sql.DB
	views map[string]string // table -> version of its files
	bad   map[string]string
	known map[string]string // functions of DuckDB
}

func NewEngine(l *Lake, o Options) *Engine {
	if o.MemoryMB <= 0 {
		o.MemoryMB = 4096
	}
	if o.Timeout <= 0 {
		o.Timeout = time.Minute
	}
	return &Engine{lake: l, opts: o}
}

// openDB starts DuckDB in memory. Dirs are the only folders it can use, none
// means no limit. Base is the address of a bucket's files.
func openDB(memoryMB int, spill string, dirs ...string) (*sql.DB, error) {
	return openDBAt(memoryMB, spill, "", "", dirs...)
}

func openDBAt(memoryMB int, spill, base, extensions string, dirs ...string) (*sql.DB, error) {
	c, err := duckdb.NewConnector("", nil)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(c)
	set := []string{
		"SET TimeZone='UTC'",
		fmt.Sprintf("SET memory_limit='%dMiB'", memoryMB),
		"SET temp_directory=" + quote(spill),
		"SET autoinstall_known_extensions=false",
		"SET autoload_known_extensions=false",
		"SET allow_persistent_secrets=false",
	}
	if base != "" {
		// files over HTTP are an extension of DuckDB, downloaded once
		set = append(set, "SET extension_directory="+quote(extensions), "INSTALL httpfs", "LOAD httpfs",
			// DuckDB would use HTTP_PROXY for this address too, so the address is
			// the proxy
			"SET http_proxy="+quote(strings.Split(base, "/")[2]), fmt.Sprintf("SET threads=%d", max(16, runtime.NumCPU())))
		dirs = append(dirs, base)
	}
	if len(dirs) > 0 {
		q := make([]string, len(dirs))
		for i, d := range dirs {
			q[i] = quote(d)
		}
		set = append(set, "SET allowed_directories=["+strings.Join(q, ", ")+"]", "SET enable_external_access=false")
	}
	for _, s := range set {
		// TimeZone is per connection
		if strings.HasPrefix(s, "SET ") {
			s = "SET GLOBAL " + strings.TrimPrefix(s, "SET ")
		}
		if _, err := db.Exec(s); err != nil {
			db.Close()
			if s == "INSTALL httpfs" {
				return nil, fmt.Errorf("a bucket needs the extension httpfs of DuckDB, and it can't be downloaded: %w", clean(err))
			}
			return nil, fmt.Errorf("can't start DuckDB: %w", err)
		}
	}
	if len(dirs) > 0 {
		if _, err := db.Exec("SET GLOBAL lock_configuration=true"); err != nil {
			db.Close()
			return nil, fmt.Errorf("can't start DuckDB: %w", err)
		}
	}
	return db, nil
}

// open returns the database with a view for every table there is now.
func (e *Engine) open(ctx context.Context) (*sql.DB, error) {
	db, err := e.prepare(ctx)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, errors.New("opening the tables took too long. What was read is kept, so try again, or set a longer timeout in tool \"lake\"")
	}
	return db, err
}

func (e *Engine) prepare(ctx context.Context) (*sql.DB, error) {
	if err := e.lake.Refresh(ctx); err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.db == nil {
		base, tables := "", e.lake.TablesDir()
		if r := e.lake.remote; r != nil {
			s, err := r.start()
			if err != nil {
				return nil, err
			}
			base, tables = s.base, e.lake.ExportsDir()
		}
		db, err := openDBAt(e.opts.MemoryMB, filepath.Join(e.lake.tmpDir(), "duckdb"), base, e.lake.extensionDir(), tables, e.lake.ExportsDir())
		if err != nil {
			return nil, err
		}
		if e.known, err = addIndicators(ctx, db); err != nil {
			db.Close()
			return nil, err
		}
		e.db, e.views = db, map[string]string{}
	}
	now := map[string]bool{}
	e.bad = map[string]string{}
	version := e.lake.versions()
	var missing []string
	for _, t := range e.lake.Tables() {
		now[t] = true
		if v, ok := e.views[t]; !ok || v != version[t] {
			missing = append(missing, t)
		}
	}
	n := 1
	if e.lake.remote != nil {
		n = 16
	}
	var mu sync.Mutex
	if err := parallel(ctx, n, missing, func(ctx context.Context, t string) error {
		err := e.view(ctx, t)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			e.bad[t] = e.fail(err).Error()
		} else {
			e.views[t] = version[t]
		}
		return nil
	}); err != nil {
		return nil, err
	}
	for t := range e.views {
		if !now[t] {
			if _, err := e.db.ExecContext(ctx, "DROP VIEW IF EXISTS "+ident(t)); err != nil {
				return nil, err
			}
			delete(e.views, t)
		}
	}
	return e.db, nil
}

func (e *Engine) view(ctx context.Context, table string) error {
	files := quote(filepath.ToSlash(filepath.Join(e.lake.TablesDir(), table)) + "/year=*/month=*/date=*/*.parquet")
	if r := e.lake.remote; r != nil {
		files = r.view(r.share.base, table)
	}
	from := "read_parquet(" + files + ", hive_partitioning=true, hive_types={'year': INTEGER, 'month': INTEGER, 'date': DATE})"
	cols, err := describe(ctx, e.db, "SELECT * FROM "+from)
	if err != nil {
		return err
	}
	_, err = e.db.ExecContext(ctx, "CREATE OR REPLACE VIEW "+ident(table)+" AS SELECT "+readable(cols)+" FROM "+from)
	return err
}

// readable selects all columns. The driver can't read one type, times with
// nanoseconds and a zone. They are UTC, and stay UTC without the zone.
func readable(cols []Column) string {
	var r []string
	for _, c := range cols {
		if c.Type == "TIMESTAMPTZ_NS" {
			r = append(r, ident(c.Name)+"::TIMESTAMP_NS AS "+ident(c.Name))
		}
	}
	if len(r) == 0 {
		return "*"
	}
	return "* REPLACE (" + strings.Join(r, ", ") + ")"
}

// Column is a column of a table or a result.
type Column struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

func describe(ctx context.Context, db *sql.DB, q string) ([]Column, error) {
	rows, err := db.QueryContext(ctx, "SELECT column_name, column_type FROM (DESCRIBE "+q+"\n)")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Column
	for rows.Next() {
		var c Column
		if err := rows.Scan(&c.Name, &c.Type); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Columns lists the columns of a table.
func (e *Engine) Columns(ctx context.Context, table string) ([]Column, error) {
	db, err := e.open(ctx)
	if err != nil {
		return nil, err
	}
	if err := e.Check(table); err != nil {
		return nil, err
	}
	return describe(ctx, db, "SELECT * FROM "+ident(table))
}

// Unavailable says which tables can't be read, and why.
func (e *Engine) Unavailable(ctx context.Context) (map[string]string, error) {
	if _, err := e.open(ctx); err != nil {
		return nil, err
	}
	return e.bad, nil
}

// Check says if a table exists.
func (e *Engine) Check(table string) error {
	tables := e.lake.Tables()
	for _, t := range tables {
		if t == table {
			return nil
		}
	}
	if len(tables) == 0 {
		if e.lake.ReadOnly() {
			return fmt.Errorf("%s has no tables", e.lake.Location())
		}
		return errors.New("there is no local data yet, download some with sync_plan and sync_start")
	}
	return fmt.Errorf("unknown table %q, there is %s", table, strings.Join(tables, ", "))
}

// Result is a table of values that can be written as JSON.
type Result struct {
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	RowCount  int      `json:"row_count"`
	Truncated bool     `json:"truncated" jsonschema:"there are more rows than these"`
}

// CSV is the result as text.
func (r Result) CSV() string {
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.Write(r.Columns)
	line := make([]string, len(r.Columns))
	for _, row := range r.Rows {
		for i, v := range row {
			line[i] = ""
			if v != nil {
				line[i] = fmt.Sprint(v)
			}
		}
		w.Write(line)
	}
	w.Flush()
	return b.String()
}

// selectOnly makes sure that q is one SELECT, and makes its indicators work.
func (e *Engine) selectOnly(ctx context.Context, db *sql.DB, q string) (string, error) {
	q = strings.TrimRight(strings.TrimSpace(q), "; \n\t")
	if q == "" {
		return "", errors.New("the query is empty")
	}
	var bad bool
	var msg sql.NullString
	var n sql.NullInt64
	err := db.QueryRowContext(ctx, "SELECT (j->>'$.error')::BOOLEAN, j->>'$.error_message', json_array_length(j, '$.statements') "+
		"FROM (SELECT json_serialize_sql("+quote(q)+") AS j)").Scan(&bad, &msg, &n)
	if err != nil {
		return "", clean(err)
	}
	if bad {
		if strings.Contains(msg.String, "Only SELECT") {
			return "", errors.New("only SELECT queries can be run")
		}
		return "", errors.New(msg.String)
	}
	if n.Int64 != 1 {
		return "", errors.New("give one query, not more")
	}
	return (&rewriter{ctx: ctx, db: db, known: e.known}).rewrite(q)
}

// Summary describes every column of the result of a SELECT, over all rows.
func (e *Engine) Summary(ctx context.Context, q string) (Result, error) {
	db, err := e.open(ctx)
	if err != nil {
		return Result{}, err
	}
	if q, err = e.selectOnly(ctx, db, q); err != nil {
		return Result{}, err
	}
	return e.Query(ctx, "SELECT column_name AS \"column\", count AS \"rows\", round(null_percentage, 2) AS null_percent, "+
		"approx_unique, min, max, avg AS mean FROM (SUMMARIZE "+q+"\n)", 1000)
}

// Query runs one SELECT and returns at most limit rows.
func (e *Engine) Query(ctx context.Context, q string, limit int) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, e.opts.Timeout)
	defer cancel()
	db, err := e.open(ctx)
	if err != nil {
		return Result{}, err
	}
	if q, err = e.selectOnly(ctx, db, q); err != nil {
		return Result{}, err
	}
	r, err := e.run(ctx, db, q, limit)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return r, fmt.Errorf("the query took longer than %s, filter on date or ask for less", e.opts.Timeout)
	}
	return r, e.fail(err)
}

func (e *Engine) run(ctx context.Context, db *sql.DB, q string, limit int) (Result, error) {
	cols, err := describe(ctx, db, q)
	if err != nil {
		return Result{}, err
	}
	rows, err := db.QueryContext(ctx, fmt.Sprintf("SELECT %s FROM (%s\n) LIMIT %d", readable(cols), q, limit+1))
	if err != nil {
		return Result{}, err
	}
	defer rows.Close()
	r := Result{Rows: [][]any{}}
	if r.Columns, err = rows.Columns(); err != nil {
		return r, err
	}
	for rows.Next() {
		if len(r.Rows) == limit {
			r.Truncated = true
			break
		}
		v, p := make([]any, len(r.Columns)), make([]any, len(r.Columns))
		for i := range v {
			p[i] = &v[i]
		}
		if err := rows.Scan(p...); err != nil {
			return r, err
		}
		for i := range v {
			if b, ok := v[i].([]byte); ok && cols[i].Type == "UUID" && len(b) == 16 {
				v[i] = fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
				continue
			}
			v[i] = plain(v[i], cols[i].Type == "DATE")
		}
		r.Rows = append(r.Rows, v)
	}
	r.RowCount = len(r.Rows)
	return r, rows.Err()
}

// Export writes the whole result of a SELECT to a file in the exports folder.
// The ending of the name is the format.
func (e *Engine) Export(ctx context.Context, q, name string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*e.opts.Timeout)
	defer cancel()
	if name != filepath.Base(name) || strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") {
		return "", errors.New("export must be a file name without folders, like result.parquet")
	}
	format := map[string]string{
		".parquet": "FORMAT parquet, COMPRESSION zstd", ".csv": "FORMAT csv, HEADER true", ".json": "FORMAT json, ARRAY true",
	}[strings.ToLower(filepath.Ext(name))]
	if format == "" {
		return "", errors.New("export must end with .parquet, .csv or .json")
	}
	db, err := e.open(ctx)
	if err != nil {
		return "", err
	}
	if q, err = e.selectOnly(ctx, db, q); err != nil {
		return "", err
	}
	if err := os.MkdirAll(e.lake.ExportsDir(), 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(e.lake.ExportsDir(), name)
	tmp := filepath.Join(e.lake.ExportsDir(), fmt.Sprintf(".%d-%d-%s", os.Getpid(), tmpCount.Add(1), name))
	if _, err := db.ExecContext(ctx, "COPY ("+q+"\n) TO "+quote(tmp)+" ("+format+")"); err != nil {
		os.Remove(tmp)
		return "", e.fail(err)
	}
	return path, os.Rename(tmp, path)
}

// fail is clean, and says what the bucket answered.
func (e *Engine) fail(err error) error {
	if r := e.lake.remote; r != nil && err != nil && strings.Contains(err.Error(), "HTTP") {
		if cause := r.share.failed(); cause != nil {
			return cause
		}
	}
	return clean(err)
}

// clean leaves out the part of an error that shows the internal query.
func clean(err error) error {
	if err == nil {
		return nil
	}
	msg, _, _ := strings.Cut(err.Error(), "\n\nLINE ")
	return errors.New(strings.TrimSpace(msg))
}

// plain turns a value of the database into one that JSON has.
func plain(v any, day bool) any {
	switch x := v.(type) {
	case time.Time:
		if day {
			return x.Format(DayFormat)
		}
		return x.UTC().Format(time.RFC3339Nano)
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil
		}
	case float32:
		return plain(float64(x), false)
	case duckdb.Decimal:
		return x.Float64()
	case *big.Int:
		if x.IsInt64() {
			return x.Int64()
		}
		return x.String()
	case []byte:
		return string(x)
	case duckdb.Interval:
		return fmt.Sprintf("%d months %d days %s", x.Months, x.Days, time.Duration(x.Micros)*time.Microsecond)
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = plain(x[i], false)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, y := range x {
			out[k] = plain(y, false)
		}
		return out
	case duckdb.OrderedMap:
		out := make(map[string]any, x.Len())
		keys, values := x.Keys(), x.Values()
		for i := range keys {
			out[fmt.Sprint(plain(keys[i], false))] = plain(values[i], false)
		}
		return out
	case fmt.Stringer:
		return x.String()
	}
	return v
}
