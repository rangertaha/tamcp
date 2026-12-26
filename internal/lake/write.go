package lake

import (
	"bytes"
	"cmp"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	mrand "math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Writing to a bucket follows massive-mcp, so both can write to the same one.
// A bucket has no locks and can't rename a folder. The files of a day are
// uploaded with names that nobody else uses, and then added to the manifest of
// the table. The manifest is only replaced when it is still the version that
// was read, otherwise it is read again. Files that aren't in a manifest don't
// count, and the ones that were replaced are deleted an hour later, when no
// query reads them anymore.

// errConflict means that an object isn't the version that a write expects.
var errConflict = errors.New("another program changed it")

// payload is a part of a file, or bytes, that is sent.
type payload struct {
	from     io.ReaderAt
	at, size int64
	md5, sha string
}

func newPayload(from io.ReaderAt, at, size int64) (*payload, error) {
	m, s := md5.New(), sha256.New()
	if n, err := io.Copy(io.MultiWriter(m, s), io.NewSectionReader(from, at, size)); err != nil || n != size {
		return nil, cmp.Or(err, io.ErrUnexpectedEOF)
	}
	return &payload{from, at, size, base64.StdEncoding.EncodeToString(m.Sum(nil)), hex.EncodeToString(s.Sum(nil))}, nil
}

func (p *payload) set(req *http.Request) {
	req.ContentLength = p.size
	req.Body = http.NoBody
	if p.size > 0 {
		req.Body = io.NopCloser(io.NewSectionReader(p.from, p.at, p.size))
	}
	req.Header.Set("Content-MD5", p.md5) // the bucket refuses damaged data
	req.Header.Set("X-Amz-Content-Sha256", p.sha)
}

// get reads an object and its version, for swap.
func (b *Bucket) get(ctx context.Context, name string) ([]byte, string, error) {
	r, err := b.open(ctx, name)
	if err != nil {
		return nil, "", err
	}
	defer r.Close()
	o := r.(*objectReader)
	version := o.etag
	if b.google {
		version = o.generation
	}
	if version == "" {
		return nil, "", fmt.Errorf("the bucket %s doesn't say which version %s has", b.name, name)
	}
	data, err := io.ReadAll(r)
	return data, version, err
}

// swap writes an object if it still has this version. Without a version it
// must not exist.
func (b *Bucket) swap(ctx context.Context, name string, data []byte, version string) error {
	h := http.Header{"Content-Type": {"application/json"}}
	switch {
	case b.google:
		h["X-Goog-If-Generation-Match"] = []string{cmp.Or(version, "0")}
	case version == "":
		h["If-None-Match"] = []string{"*"}
	default:
		h["If-Match"] = []string{version}
	}
	p, err := newPayload(bytes.NewReader(data), 0, int64(len(data)))
	if err != nil {
		return err
	}
	resp, err := b.send(ctx, http.MethodPut, b.prefix+name, nil, h, p)
	if errors.Is(err, errNotFound) && version != "" {
		return errConflict // it was deleted
	}
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (b *Bucket) delete(ctx context.Context, name string) error {
	resp, err := b.send(ctx, http.MethodDelete, b.prefix+name, nil, nil, nil)
	if errors.Is(err, errNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// partSize is how much of a large file is sent at once.
var partSize int64 = 32 << 20

// upload sends a file, a large one in parts.
func (b *Bucket) upload(ctx context.Context, path, name string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	size, key := info.Size(), b.prefix+name
	if size <= 2*partSize {
		p, err := newPayload(f, 0, size)
		if err != nil {
			return err
		}
		resp, err := b.send(ctx, http.MethodPut, key, nil, nil, p)
		if err != nil {
			return err
		}
		return resp.Body.Close()
	}

	resp, err := b.send(ctx, http.MethodPost, key, url.Values{"uploads": {""}}, nil, nil)
	if err != nil {
		return err
	}
	var start struct{ UploadId string }
	err = xml.NewDecoder(resp.Body).Decode(&start)
	resp.Body.Close()
	if err != nil || start.UploadId == "" {
		return fmt.Errorf("the bucket %s didn't start the upload of %s", b.name, name)
	}
	id := url.Values{"uploadId": {start.UploadId}}
	err = func() error {
		part := max(partSize, size/9000+1) // at most 10000 parts
		n := int((size + part - 1) / part)
		type done struct {
			PartNumber int
			ETag       string
		}
		all := struct {
			XMLName xml.Name `xml:"CompleteMultipartUpload"`
			Part    []done
		}{Part: make([]done, n)}
		list := make([]int, n)
		for i := range list {
			list[i] = i
		}
		if err := parallel(ctx, 3, list, func(ctx context.Context, i int) error {
			at := int64(i) * part
			p, err := newPayload(f, at, min(part, size-at))
			if err != nil {
				return err
			}
			resp, err := b.send(ctx, http.MethodPut, key, url.Values{"partNumber": {fmt.Sprint(i + 1)}, "uploadId": {start.UploadId}}, nil, p)
			if err != nil {
				return err
			}
			all.Part[i] = done{i + 1, resp.Header.Get("ETag")}
			return resp.Body.Close()
		}); err != nil {
			return err
		}
		body, err := xml.Marshal(all)
		if err != nil {
			return err
		}
		p, err := newPayload(bytes.NewReader(body), 0, int64(len(body)))
		if err != nil {
			return err
		}
		resp, err := b.send(ctx, http.MethodPost, key, id, nil, p)
		if err == nil {
			// this can fail after the status was sent
			var end struct {
				XMLName       xml.Name
				Code, Message string
			}
			err = xml.NewDecoder(resp.Body).Decode(&end)
			resp.Body.Close()
			if err == nil && end.XMLName.Local == "Error" {
				err = fmt.Errorf("the bucket %s answered %s %s", b.name, end.Code, end.Message)
			}
		}
		if err != nil {
			// the answer can get lost when it worked
			if n, e := b.size(ctx, name); e == nil && n == size {
				return nil
			}
		}
		return err
	}()
	if err != nil {
		stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if resp, e := b.send(stop, http.MethodDelete, key, id, nil, nil); e == nil {
			resp.Body.Close()
		}
	}
	return err
}

// writable checks once that the bucket can be written to safely. Some services
// ignore the condition of a write, and then two programs would lose days of
// each other.
func (r *remote) writable(ctx context.Context) error {
	if !r.bucket.opts.Write {
		return ErrReadOnly
	}
	r.checking.Lock()
	defer r.checking.Unlock()
	if r.checked {
		return nil
	}
	b := r.bucket
	if _, _, err := b.get(ctx, oldManifest); err == nil {
		return errors.New("the bucket has the layout of an old massive-mcp. Open it once with a new one, which changes it")
	} else if !errors.Is(err, errNotFound) {
		return err
	}
	name := "state/check-" + rand.Text() + ".json"
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		b.delete(ctx, name)
	}()
	if err := b.swap(ctx, name, []byte(`{"n":1}`), ""); err != nil {
		return err
	}
	_, version, err := b.get(ctx, name)
	if err != nil {
		return err
	}
	unsafe := fmt.Errorf("the bucket %s ignores the conditions of a write, so programs could lose each other's data. It can only be read", b.name)
	if err := b.swap(ctx, name, []byte(`{"n":2}`), ""); err == nil {
		return unsafe
	} else if !errors.Is(err, errConflict) {
		return err
	}
	if err := b.swap(ctx, name, []byte(`{"n":3}`), version); err != nil {
		return err
	}
	if err := b.swap(ctx, name, []byte(`{"n":4}`), version); err == nil {
		return unsafe
	} else if !errors.Is(err, errConflict) {
		return err
	}
	r.checked = true
	return nil
}

// edit changes a JSON object so that no change of another program gets lost.
// Change can run more than once. It gets nil when there is no object yet.
func (r *remote) edit(ctx context.Context, name string, change func(old []byte) (any, error)) error {
	if err := r.writable(ctx); err != nil {
		return err
	}
	// the writes of this program wait for each other
	r.writing.Lock()
	defer r.writing.Unlock()
	for try := range 100 {
		old, version, err := r.bucket.get(ctx, name)
		if err != nil && !errors.Is(err, errNotFound) {
			return err
		}
		v, err := change(old)
		if err != nil {
			return err
		}
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if same(old, data) {
			return nil
		}
		err = r.bucket.swap(ctx, name, data, version)
		if err == nil {
			return nil
		}
		if !errors.Is(err, errConflict) {
			return err
		}
		if err := sleep(ctx, time.Duration(10+10*min(try, 20)+mrand.IntN(50))*time.Millisecond); err != nil {
			return err
		}
	}
	return fmt.Errorf("%s changes all the time, try again later", name)
}

// same compares JSON without its spaces.
func same(a, b []byte) bool {
	var x bytes.Buffer
	return json.Compact(&x, a) == nil && bytes.Equal(x.Bytes(), b)
}

// shard is the manifest of one table.
type shard struct {
	Days    map[string]Entry `json:"days"`
	Garbage []garbage        `json:"garbage,omitempty"`
}

// garbage is a file that was replaced.
type garbage struct {
	Path  string    `json:"path"`
	Since time.Time `json:"since"`
}

const garbageAge = time.Hour

func (r *remote) readShard(ctx context.Context, table string) (shard, error) {
	s := shard{}
	b, err := r.bucket.read(ctx, manifests+table+".json")
	if errors.Is(err, errNotFound) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return s, fmt.Errorf("can't read the manifest of %s in the bucket: %w", table, err)
	}
	return s, nil
}

func (r *remote) editShard(ctx context.Context, table string, change func(*shard) error) error {
	err := r.edit(ctx, manifests+table+".json", func(old []byte) (any, error) {
		s := &shard{}
		if old != nil {
			if err := json.Unmarshal(old, s); err != nil {
				return nil, fmt.Errorf("can't read the manifest of %s in the bucket: %w", table, err)
			}
		}
		if s.Days == nil {
			s.Days = map[string]Entry{}
		}
		return s, change(s)
	})
	r.mu.Lock()
	r.at = time.Time{} // read it again
	r.mu.Unlock()
	return err
}

// remove deletes files that no manifest has.
func (r *remote) remove(ctx context.Context, names []string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	for _, n := range names {
		r.bucket.delete(ctx, n)
	}
}

func (r *remote) commit(ctx context.Context, staging, table, day string, e Entry) error {
	if err := r.writable(ctx); err != nil {
		return err
	}
	run := fmt.Sprintf("%x-%x-%d-%s", time.Now().UnixMilli(), os.Getpid(), tmpCount.Add(1), strings.ToLower(rand.Text()[:8]))
	dir := dayPath(table, day) + "/"
	var sent []string
	e.Files = nil
	for _, f := range parquetFiles(staging) {
		name := run + "-" + filepath.Base(f)
		sent = append(sent, dir+name)
		if err := r.bucket.upload(ctx, f, dir+name); err != nil {
			r.remove(ctx, sent)
			return err
		}
		e.Files = append(e.Files, name)
	}
	now := time.Now().UTC()
	// after an error the manifest may still have the files, so they stay
	return r.editShard(context.WithoutCancel(ctx), table, func(s *shard) error {
		drop := func(day string, e Entry, keep []string) {
			for _, f := range e.Files {
				if !slices.Contains(keep, f) {
					s.Garbage = append(s.Garbage, garbage{dayPath(table, day) + "/" + f, now})
				}
			}
		}
		drop(day, s.Days[day], e.Files)
		if snapshotKey(e.Key) {
			for _, d := range sortedKeys(s.Days) {
				if d != day && validDay(d) {
					drop(d, s.Days[d], nil)
					delete(s.Days, d)
				}
			}
		}
		s.Days[day] = e
		return nil
	})
}

// append adds a file to a day. The name is the same when it is tried again, so
// that it can't be added twice.
func (r *remote) append(ctx context.Context, file, name, table, day string, rows, size int64) (bool, error) {
	path := dayPath(table, day) + "/" + name
	complete, there := false, false
	look := func(s *shard) Entry {
		e, ok := s.Days[day]
		complete, there = ok && !strings.HasPrefix(e.Key, livePrefix), slices.Contains(e.Files, name)
		return e
	}
	now, err := r.readShard(ctx, table)
	if err != nil {
		return false, err
	}
	if look(&now); complete || there {
		return there, nil
	}
	if err := r.bucket.upload(ctx, file, path); err != nil {
		return false, err
	}
	if err := r.editShard(ctx, table, func(s *shard) error {
		if e := look(s); !complete && !there {
			s.Days[day] = Entry{Key: livePrefix + table + "/" + day, Rows: e.Rows + rows, ParquetBytes: e.ParquetBytes + size,
				ConvertedAt: time.Now().UTC(), Files: append(slices.Clone(e.Files), name)}
		}
		return nil
	}); err != nil {
		return false, err
	}
	if complete {
		r.remove(ctx, []string{path})
	}
	return !complete, nil
}

// clean deletes the files of a table that were replaced long enough ago.
func (r *remote) clean(ctx context.Context, table string) error {
	s, err := r.readShard(ctx, table)
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for d, e := range s.Days {
		for _, f := range e.Files {
			if validDay(d) {
				used[dayPath(table, d)+"/"+f] = true
			}
		}
	}
	var due []garbage
	for _, g := range s.Garbage {
		m := dataFile.FindStringSubmatch(g.Path)
		if m != nil && m[1] == table && !used[g.Path] && time.Since(g.Since) > garbageAge {
			due = append(due, g)
		}
	}
	if len(due) == 0 {
		return nil
	}
	if err := parallel(ctx, 8, due, func(ctx context.Context, g garbage) error { return r.bucket.delete(ctx, g.Path) }); err != nil {
		return err
	}
	gone := map[string]bool{}
	for _, g := range due {
		gone[g.Path] = true
	}
	return r.editShard(ctx, table, func(s *shard) error {
		s.Garbage = slices.DeleteFunc(s.Garbage, func(g garbage) bool { return gone[g.Path] })
		return nil
	})
}

// liveName is the start of the names of the files that feeds of this folder
// write.
func (l *Lake) liveName() string {
	host, _ := os.Hostname()
	id := sha256.Sum256([]byte(host + "\n" + l.root))
	return "live-" + hex.EncodeToString(id[:4]) + "-"
}

// liveOther says if another computer adds live rows to a table of the bucket.
func (l *Lake) liveOther(table string) error {
	m, err := l.Manifest()
	if err != nil {
		return err
	}
	age := time.Duration(math.MaxInt64)
	for _, e := range m.Tables[table] {
		if n := len(e.Files); n > 0 && strings.HasPrefix(e.Key, livePrefix) && !strings.HasPrefix(e.Files[n-1], l.liveName()) {
			age = min(age, time.Since(e.ConvertedAt))
		}
	}
	if age < 30*time.Minute {
		return fmt.Errorf("another program added live rows to %s of the bucket %d minutes ago. Both would add the same rows, so stop it and wait half an hour", table, int(age.Minutes()))
	}
	return nil
}
