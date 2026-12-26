package lake

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Copy is what an export would do: days of tables that go to another lake.
type Copy struct {
	Dir        string      `json:"dir"`
	Tables     []CopyTable `json:"tables"`
	Days       int         `json:"days_to_copy"`
	DaysThere  int         `json:"days_already_there"`
	Bytes      int64       `json:"bytes"`
	jobs       []copyDay
	target     *Lake
	tableMetas map[string]*Meta
}

type CopyTable struct {
	Table string `json:"table"`
	Days  int    `json:"days_to_copy"`
	Bytes int64  `json:"bytes"`
}

type copyDay struct {
	table, day string
	entry      Entry
}

// PlanCopy lists the days that aren't in dir yet. No tables means all.
func (l *Lake) PlanCopy(dir string, tables []string, from, to string) (Copy, error) {
	c := Copy{Dir: dir, Tables: []CopyTable{}, tableMetas: map[string]*Meta{}}
	if !filepath.IsAbs(dir) {
		return c, errors.New("dir must be a full path, like /media/disk/market-data")
	}
	info, err := os.Stat(filepath.Dir(dir))
	if err != nil || !info.IsDir() {
		return c, fmt.Errorf("%s doesn't exist, is the disk connected?", filepath.Dir(dir))
	}
	if c.target, err = Open(dir); err != nil {
		return c, err
	}
	if c.target.root == l.root || strings.HasPrefix(c.target.root, l.root+string(filepath.Separator)) {
		return c, errors.New("dir is in the lake itself, use another folder")
	}
	here, err := l.Manifest()
	if err != nil {
		return c, err
	}
	there, err := c.target.Manifest()
	if err != nil {
		return c, err
	}
	have := l.Tables()
	if len(tables) == 0 {
		tables = have
	}
	for _, t := range tables {
		if !slices.Contains(have, t) {
			return c, fmt.Errorf("unknown table %q, there is %s", t, strings.Join(have, ", "))
		}
		if c.tableMetas[t], err = l.Meta(t); err != nil {
			return c, err
		}
		ct := CopyTable{Table: t}
		for _, day := range l.Days(t) {
			e, known := here.Tables[t][day]
			if from != "" && day < from || to != "" && day > to || !known {
				continue
			}
			if x, ok := there.Tables[t][day]; ok && x.Key == e.Key && x.Rows == e.Rows && x.ParquetBytes == e.ParquetBytes &&
				len(parquetFiles(c.target.dayDir(t, day))) > 0 {
				c.DaysThere++
				continue
			}
			c.jobs = append(c.jobs, copyDay{t, day, e})
			ct.Days++
			ct.Bytes += e.ParquetBytes
		}
		c.Days += ct.Days
		c.Bytes += ct.Bytes
		c.Tables = append(c.Tables, ct)
	}
	return c, nil
}

// RunCopy copies the days of a plan. The folder is a lake too, and copying
// again only adds what is missing.
func (l *Lake) RunCopy(ctx context.Context, c Copy, p *Progress) error {
	for t, m := range c.tableMetas {
		if m == nil {
			continue
		}
		if _, err := c.target.updateMeta(t, func(x *Meta) {
			if x.Prefix == "" {
				*x = *m
			}
		}); err != nil {
			return err
		}
	}
	for _, j := range c.jobs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := func() error {
			tmp := filepath.Join(c.target.tmpDir(), j.table)
			if err := os.MkdirAll(tmp, 0o755); err != nil {
				return err
			}
			dir, err := os.MkdirTemp(tmp, j.day+"-*.tmp")
			if err != nil {
				return err
			}
			defer os.RemoveAll(dir)
			out := filepath.Join(dir, "day")
			if err := os.Mkdir(out, 0o755); err != nil {
				return err
			}
			files := parquetFiles(l.dayDir(j.table, j.day))
			open := func(name string) (io.ReadCloser, error) { return os.Open(name) }
			if r := l.remote; r != nil {
				files = r.files(j.table, j.day)
				open = func(name string) (io.ReadCloser, error) { return r.bucket.open(ctx, name) }
			}
			for _, f := range files {
				in, err := open(f)
				if err != nil {
					return err
				}
				if err := copyFile(ctx, in, filepath.Join(out, filepath.Base(f)), p); err != nil {
					return err
				}
			}
			j.entry.Files = nil
			return c.target.commit(ctx, out, j.table, j.day, j.entry)
		}()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			p.fail(j.table+" "+j.day, err)
			continue
		}
		p.Files.Add(1)
		p.Rows.Add(j.entry.Rows)
	}
	if n := p.Failed.Load(); n > 0 {
		return fmt.Errorf("%d of %d days failed", n, len(c.jobs))
	}
	return nil
}

type reader func([]byte) (int, error)

func (r reader) Read(b []byte) (int, error) { return r(b) }

func copyFile(ctx context.Context, in io.ReadCloser, to string, p *Progress) error {
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, reader(func(b []byte) (int, error) {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		n, err := in.Read(b)
		p.Bytes.Add(int64(n))
		return n, err
	}))
	return errors.Join(err, out.Close())
}
