package lake

import (
	"bufio"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
func ident(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

// header reads the column names of a compressed CSV file.
func header(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("the file isn't compressed with gzip: %w", err)
	}
	line, err := bufio.NewReader(z).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	seen := map[string]bool{}
	cols := strings.Split(strings.TrimSpace(line), ",")
	for i, c := range cols {
		c = strings.ToLower(strings.Trim(strings.TrimSpace(c), `"`))
		if c == "" || seen[c] {
			return nil, fmt.Errorf("the first line of the file isn't a list of columns")
		}
		cols[i], seen[c] = c, true
	}
	return cols, nil
}

// guess reads the types of the columns in need from the start of a file.
// Numbers are DOUBLE, a later file can have decimals.
func guess(ctx context.Context, db *sql.DB, path string, need []string) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT column_name, column_type FROM (DESCRIBE SELECT * FROM read_csv("+
		quote(path)+", header=true, delim=',', quote='\"', sample_size=200000))")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]string{}
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			return nil, err
		}
		switch typ {
		case "BIGINT", "DOUBLE", "INTEGER", "HUGEINT":
			typ = "DOUBLE"
		case "BOOLEAN":
		default:
			typ = "VARCHAR"
		}
		found[strings.ToLower(name)] = typ
	}
	out := map[string]string{}
	for _, c := range need {
		switch {
		case numeric[c]:
			out[c] = "DOUBLE"
		case found[c] != "":
			out[c] = found[c]
		default:
			out[c] = "VARCHAR"
		}
	}
	return out, rows.Err()
}

// unit is how many nanoseconds one step of a time column is, read from its
// size. The files have used more than one.
func unit(v int64) int64 {
	switch {
	case v >= 1e17:
		return 1
	case v >= 1e14:
		return 1e3
	case v >= 1e11:
		return 1e6
	}
	return 1e9
}

// convert writes a compressed CSV file as Parquet into dir.
func (l *Lake) convert(ctx context.Context, db *sql.DB, d Dataset, csv, dir string) (rows, bytes int64, err error) {
	cols, err := header(csv)
	if err != nil {
		return 0, 0, err
	}
	meta, err := l.Meta(d.Table)
	if err != nil {
		return 0, 0, err
	}
	stored := map[string]string{}
	if meta != nil {
		stored = meta.Columns
	}
	var need []string
	for _, c := range cols {
		if d.forced(c) == "" && stored[c] == "" {
			need = append(need, c)
		}
	}
	found := map[string]string{}
	if len(need) > 0 {
		if found, err = guess(ctx, db, csv, need); err != nil {
			return 0, 0, err
		}
	}
	// the first file decides the types, every file of a table has the same
	m, err := l.updateMeta(d.Table, func(m *Meta) {
		for c, t := range found {
			if m.Columns[c] == "" {
				m.Columns[c] = typeTags[t]
			}
		}
		if m.Prefix == "" {
			m.Prefix = d.Prefix
		}
		if !d.Bars {
			m.SortedBy = []string{}
		} else if !m.SortKnown {
			m.SortedBy = order(cols)
		}
		m.SortKnown = true
	})
	if err != nil {
		return 0, 0, err
	}

	types := make([]string, len(cols))
	for i, c := range cols {
		t := d.forced(c)
		if t == "" {
			t = tagType(m.Columns[c])
		}
		types[i] = quote(c) + ": " + quote(t)
	}
	from := fmt.Sprintf("read_csv(%s, header=true, delim=',', quote='\"', auto_detect=false, columns={%s})", quote(csv), strings.Join(types, ", "))

	sel := make([]string, len(cols))
	for i, c := range cols {
		sel[i] = ident(c)
		if !isTime(c) {
			continue
		}
		var mid sql.NullFloat64
		q := fmt.Sprintf("SELECT median(v) FROM (SELECT %[1]s AS v FROM %[2]s WHERE %[1]s > 0 LIMIT 1001)", ident(c), from)
		if err := db.QueryRowContext(ctx, q).Scan(&mid); err != nil {
			return 0, 0, err
		}
		n := unit(int64(mid.Float64))
		// a time that doesn't fit is wrong and becomes NULL
		sel[i] = fmt.Sprintf("CASE WHEN abs(%[1]s) <= %[2]d THEN make_timestamp_ns(%[1]s * %[3]d)::TIMESTAMPTZ_NS END AS %[1]s",
			ident(c), int64(9223372036854775806)/n, n)
	}
	by := ""
	if d.Bars {
		if o := order(cols); len(o) > 0 {
			for i := range o {
				o[i] = ident(o[i]) + " NULLS LAST"
			}
			by = " ORDER BY " + strings.Join(o, ", ")
		}
	}
	out := filepath.Join(dir, "part-00000.parquet")
	res, err := db.ExecContext(ctx, fmt.Sprintf("COPY (SELECT %s FROM %s%s) TO %s (FORMAT parquet, COMPRESSION zstd, ROW_GROUP_SIZE 262144)",
		strings.Join(sel, ", "), from, by, quote(out)))
	if err != nil {
		return 0, 0, err
	}
	if rows, err = res.RowsAffected(); err != nil {
		return 0, 0, err
	}
	info, err := os.Stat(out)
	if err != nil {
		return 0, 0, err
	}
	return rows, info.Size(), nil
}

// order is what bars are sorted by.
func order(cols []string) []string {
	out := []string{}
	for _, c := range cols {
		if c == "ticker" {
			out = append(out, c)
		}
	}
	for _, c := range cols {
		if isTime(c) {
			return append(out, c)
		}
	}
	return out
}
