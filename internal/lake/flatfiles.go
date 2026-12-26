package lake

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Defaults of the Massive flat files.
const (
	DefaultEndpoint = "https://files.massive.com"
	DefaultBucket   = "flatfiles"
)

// Source is where the daily files come from: an S3 bucket, or a folder with
// the same layout when the endpoint is a file:// URL.
type Source struct {
	Endpoint  string
	Bucket    string
	AccessKey string
	SecretKey string
	HTTP      *http.Client
}

// RemoteFile is one day of a dataset.
type RemoteFile struct {
	Key  string
	Day  string
	Size int64
	ETag string
}

// ErrNoAccess means the keys can't read a file, usually because the plan
// doesn't have it.
var ErrNoAccess = errors.New("your Massive plan or keys don't allow this file")

func (s *Source) dir() (string, bool) { return strings.CutPrefix(s.Endpoint, "file://") }

func (s *Source) ready() error {
	if _, ok := s.dir(); ok {
		return nil
	}
	if s.AccessKey == "" || s.SecretKey == "" {
		return errors.New("the flat files need access_key and secret_key in the s3 block of tool \"lake\" in the config, " +
			"they are at https://massive.com/dashboard/keys")
	}
	return nil
}

func dayOfKey(key string) (string, bool) {
	name := key[strings.LastIndex(key, "/")+1:]
	day, ok := strings.CutSuffix(name, ".csv.gz")
	return day, ok && validDay(day)
}

// List returns the days of a dataset between two days, both included.
func (s *Source) List(ctx context.Context, prefix, from, to string) ([]RemoteFile, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	var out []RemoteFile
	for y := from[:4]; y <= to[:4]; y = nextYear(y) {
		files, err := s.list(ctx, prefix+"/"+y+"/")
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if f.Day >= from && f.Day <= to {
				out = append(out, f)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day < out[j].Day })
	return out, nil
}

func nextYear(y string) string {
	t, err := time.Parse("2006", y)
	if err != nil {
		return "9999"
	}
	return t.AddDate(1, 0, 0).Format("2006")
}

func (s *Source) list(ctx context.Context, prefix string) ([]RemoteFile, error) {
	var out []RemoteFile
	if dir, ok := s.dir(); ok {
		err := filepath.WalkDir(filepath.Join(dir, filepath.FromSlash(prefix)), func(path string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(dir, path)
			key := filepath.ToSlash(rel)
			if day, ok := dayOfKey(key); ok {
				info, err := d.Info()
				if err != nil {
					return err
				}
				out = append(out, RemoteFile{key, day, info.Size(), fmt.Sprintf("%q", fmt.Sprintf("%x-%x", info.ModTime().UnixNano(), info.Size()))})
			}
			return nil
		})
		return out, err
	}
	token := ""
	for {
		q := url.Values{"list-type": {"2"}, "prefix": {prefix}}
		if token != "" {
			q.Set("continuation-token", token)
		}
		resp, err := s.get(ctx, "", q, nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			Contents []struct {
				Key  string
				Size int64
				ETag string
			}
			IsTruncated           bool
			NextContinuationToken string
		}
		err = xml.NewDecoder(resp.Body).Decode(&page)
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("can't read the list of files: %w", err)
		}
		for _, c := range page.Contents {
			if day, ok := dayOfKey(c.Key); ok {
				out = append(out, RemoteFile{c.Key, day, c.Size, c.ETag})
			}
		}
		if !page.IsTruncated || page.NextContinuationToken == "" {
			return out, nil
		}
		token = page.NextContinuationToken
	}
}

// Download writes a file to path. After a dropped connection it goes on where
// it stopped, and it never mixes two versions of a file.
func (s *Source) Download(ctx context.Context, f RemoteFile, path string, progress func(int64)) error {
	if dir, ok := s.dir(); ok {
		in, err := os.Open(filepath.Join(dir, filepath.FromSlash(f.Key)))
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(path)
		if err != nil {
			return err
		}
		n, err := io.Copy(out, in)
		progress(n)
		return errors.Join(err, out.Close())
	}
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	defer out.Close()
	var done int64
	for fails := 0; ; {
		n, err := s.download(ctx, f, done, out, progress)
		done += n
		if err == nil && done == f.Size {
			return out.Close()
		}
		if err == nil {
			err = fmt.Errorf("%s ended after %d of %d bytes", f.Key, done, f.Size)
		}
		if n > 0 {
			fails = 0
		}
		fails++
		var status *statusError
		if ctx.Err() != nil || errors.Is(err, ErrNoAccess) || done > f.Size || fails > 5 ||
			errors.As(err, &status) && status.code < 500 && status.code != http.StatusTooManyRequests {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond << fails):
		}
	}
}

func (s *Source) download(ctx context.Context, f RemoteFile, at int64, out io.Writer, progress func(int64)) (int64, error) {
	h := http.Header{}
	if at > 0 {
		h.Set("Range", fmt.Sprintf("bytes=%d-", at))
	}
	if f.ETag != "" {
		h.Set("If-Match", f.ETag)
	}
	resp, err := s.get(ctx, f.Key, nil, h)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if at > 0 && resp.StatusCode != http.StatusPartialContent {
		return 0, fmt.Errorf("the server can't continue %s", f.Key)
	}
	return io.Copy(out, io.TeeReader(resp.Body, counter(progress)))
}

type counter func(int64)

func (c counter) Write(p []byte) (int, error) { c(int64(len(p))); return len(p), nil }

// CanRead says if the keys can read a file.
func (s *Source) CanRead(ctx context.Context, f RemoteFile) (bool, error) {
	if _, ok := s.dir(); ok {
		return true, nil
	}
	resp, err := s.get(ctx, f.Key, nil, http.Header{"Range": {"bytes=0-0"}})
	if errors.Is(err, ErrNoAccess) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	resp.Body.Close()
	return true, nil
}

type statusError struct {
	code int
	msg  string
}

func (e *statusError) Error() string { return e.msg }

func (s *Source) get(ctx context.Context, key string, q url.Values, h http.Header) (*http.Response, error) {
	u, err := url.Parse(strings.TrimRight(s.Endpoint, "/"))
	if err != nil {
		return nil, fmt.Errorf("the endpoint of the flat files isn't a URL")
	}
	u.Path += "/" + s.Bucket
	if key != "" {
		u.Path += "/" + key
	}
	u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	for k, v := range h {
		req.Header[k] = v
	}
	sign(req, s.AccessKey, s.SecretKey, time.Now().UTC())
	c := s.HTTP
	if c == nil {
		c = http.DefaultClient
	}
	resp, err := c.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("can't reach the flat files: %w", err)
	}
	if resp.StatusCode/100 == 2 {
		return resp, nil
	}
	defer resp.Body.Close()
	var body struct{ Code, Message string }
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	xml.Unmarshal(b, &body)
	if resp.StatusCode == http.StatusForbidden {
		if body.Code == "SignatureDoesNotMatch" || body.Code == "InvalidAccessKeyId" {
			return nil, &statusError{403, "the access_key or secret_key of the flat files is wrong"}
		}
		return nil, ErrNoAccess
	}
	if resp.StatusCode == http.StatusPreconditionFailed {
		return nil, &statusError{412, "the file changed while it was downloaded, start again"}
	}
	return nil, &statusError{resp.StatusCode, strings.TrimSpace(fmt.Sprintf("the flat files answered %d %s", resp.StatusCode, body.Message))}
}

// sign signs a request for the flat files.
func sign(req *http.Request, access, secret string, now time.Time) {
	signer{access, secret, "", "us-east-1"}.sign(req, now)
}

type signer struct{ access, secret, token, region string }

// sign adds an AWS signature, version 4. A request with a body has its hash
// already.
func (s signer) sign(req *http.Request, now time.Time) {
	hash := req.Header.Get("X-Amz-Content-Sha256")
	if hash == "" {
		hash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	}
	stamp, day := now.Format("20060102T150405Z"), now.Format("20060102")
	req.Header.Set("X-Amz-Date", stamp)
	req.Header.Set("X-Amz-Content-Sha256", hash)

	names := []string{"host"}
	if req.Header.Get("Range") != "" {
		names = append(names, "range")
	}
	names = append(names, "x-amz-content-sha256", "x-amz-date")
	if s.token != "" {
		req.Header.Set("X-Amz-Security-Token", s.token)
		names = append(names, "x-amz-security-token")
	}
	var headers strings.Builder
	for _, n := range names {
		v := req.Header.Get(n)
		if n == "host" {
			v = req.URL.Host
		}
		fmt.Fprintf(&headers, "%s:%s\n", n, strings.TrimSpace(v))
	}
	signed := strings.Join(names, ";")
	canonical := strings.Join([]string{req.Method, req.URL.EscapedPath(), req.URL.RawQuery, headers.String(), signed, hash}, "\n")
	scope := day + "/" + s.region + "/s3/aws4_request"
	sum := sha256.Sum256([]byte(canonical))
	toSign := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + hex.EncodeToString(sum[:])
	key := []byte("AWS4" + s.secret)
	for _, p := range []string{day, s.region, "s3", "aws4_request", toSign} {
		m := hmac.New(sha256.New, key)
		m.Write([]byte(p))
		key = m.Sum(nil)
	}
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.access, scope, signed, hex.EncodeToString(key)))
}
