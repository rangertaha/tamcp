package lake

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// BucketOptions are the ways to sign in to a bucket. Without any, Google uses
// the application default credentials and S3 the AWS_* variables.
type BucketOptions struct {
	CredentialsFile string // gs: a service account key
	AccessKey       string // s3, or an HMAC key of gs
	SecretKey       string
	SessionToken    string
	Region          string // s3
	Endpoint        string // for other services with the S3 API
	Anonymous       bool   // a public bucket
	Write           bool   // the lake can be changed
}

// Bucket reads and writes objects of Google Cloud Storage or S3. Both have the same XML
// API for that.
type Bucket struct {
	url      string
	google   bool
	name     string
	prefix   string // of the lake, empty or with a slash at the end
	endpoint string
	opts     BucketOptions
	http     *http.Client

	mu     sync.Mutex
	tokens oauth2.TokenSource
}

// errNotFound means that there is no such object.
var errNotFound = errors.New("not found")

// OpenBucket checks the url, like gs://bucket/folder. It doesn't connect yet.
func OpenBucket(raw string, o BucketOptions) (*Bucket, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.Scheme != "gs" && u.Scheme != "s3" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("url of tool \"lake\" must be like gs://bucket/folder or s3://bucket/folder, not %q", raw)
	}
	if o.Write && u.Scheme == "gs" && o.AccessKey != "" {
		return nil, errors.New("writing to a bucket of Google needs its sign-in or credentials_file, not an access_key")
	}
	b := &Bucket{google: u.Scheme == "gs", name: u.Host, prefix: strings.Trim(u.Path, "/"), opts: o, http: &http.Client{Transport: transport()}}
	b.url = u.Scheme + "://" + b.name
	if b.prefix != "" {
		b.url += "/" + b.prefix
		b.prefix += "/"
	}
	if !b.google && o.AccessKey == "" && !o.Anonymous {
		b.opts.AccessKey, b.opts.SecretKey, b.opts.SessionToken = os.Getenv("AWS_ACCESS_KEY_ID"), os.Getenv("AWS_SECRET_ACCESS_KEY"), os.Getenv("AWS_SESSION_TOKEN")
	}
	for _, r := range []string{os.Getenv("AWS_REGION"), os.Getenv("AWS_DEFAULT_REGION"), "us-east-1"} {
		if b.opts.Region == "" && !b.google {
			b.opts.Region = r
		}
	}
	switch {
	case o.Endpoint != "":
		b.endpoint = strings.TrimRight(o.Endpoint, "/")
	case b.google:
		b.endpoint = "https://storage.googleapis.com"
	default:
		b.endpoint = "https://s3." + b.opts.Region + ".amazonaws.com"
	}
	if b.google {
		b.opts.Region = "auto"
	}
	if e, err := url.Parse(b.endpoint); err != nil || e.Host == "" {
		return nil, errors.New("endpoint of the bucket must be a URL")
	}
	return b, nil
}

// transport keeps enough connections for many small files.
func transport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost = 64
	t.ResponseHeaderTimeout = 30 * time.Second
	return t
}

// URL of the lake.
func (b *Bucket) URL() string { return b.url }

func (b *Bucket) authorize(req *http.Request) error {
	switch {
	case b.opts.Anonymous:
		return nil
	case b.opts.AccessKey != "":
		signer{b.opts.AccessKey, b.opts.SecretKey, b.opts.SessionToken, b.opts.Region}.sign(req, time.Now().UTC())
		return nil
	case !b.google:
		return errors.New("the bucket needs access_key and secret_key in the bucket block of tool \"lake\", or AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.tokens == nil {
		scope := "https://www.googleapis.com/auth/devstorage.read_only"
		if b.opts.Write {
			scope = "https://www.googleapis.com/auth/devstorage.read_write"
		}
		ctx := context.Background() // tokens are renewed later
		var c *google.Credentials
		var err error
		if b.opts.CredentialsFile != "" {
			var key []byte
			if key, err = os.ReadFile(b.opts.CredentialsFile); err != nil {
				return fmt.Errorf("credentials_file of the bucket: %w", err)
			}
			var kind struct{ Type google.CredentialsType }
			if err = json.Unmarshal(key, &kind); err != nil {
				return errors.New("credentials_file of the bucket isn't a key file of Google")
			}
			c, err = google.CredentialsFromJSONWithType(ctx, key, kind.Type, scope)
		} else {
			c, err = google.FindDefaultCredentials(ctx, scope)
		}
		if err != nil {
			return errors.New("no sign-in for Google Cloud found, run gcloud auth application-default login, or set credentials_file in the bucket block of tool \"lake\"")
		}
		b.tokens = c.TokenSource
	}
	t, err := b.tokens.Token()
	if err != nil {
		return fmt.Errorf("can't sign in to Google Cloud: %w", err)
	}
	t.SetAuthHeader(req)
	return nil
}

// escapePath escapes like the signature of S3 needs it, where only a few
// characters stay.
func escapePath(p string) string {
	var b strings.Builder
	for _, c := range []byte(p) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~/", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// do sends a request, again after an error that can pass.
func (b *Bucket) do(ctx context.Context, method, key string, q url.Values, h http.Header) (*http.Response, error) {
	return b.send(ctx, method, key, q, h, nil)
}

func (b *Bucket) send(ctx context.Context, method, key string, q url.Values, h http.Header, body *payload) (*http.Response, error) {
	write := method != http.MethodGet && method != http.MethodHead
	tries := 4
	if write {
		tries = 7 // an object can only change about once a second
	}
	u, err := url.Parse(b.endpoint)
	if err != nil {
		return nil, err
	}
	u.Path += "/" + b.name
	if key != "" {
		u.Path += "/" + key
	}
	u.RawPath = escapePath(u.Path)
	u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
	for try := 1; ; try++ {
		req, err := http.NewRequestWithContext(ctx, method, u.String(), nil)
		if err != nil {
			return nil, err
		}
		for k, v := range h {
			req.Header[k] = v
		}
		req.Header.Set("Accept-Encoding", "identity")
		if body != nil {
			body.set(req)
			if b.google {
				req.Header.Del("X-Amz-Content-Sha256") // only for a signature
			}
		}
		if err := b.authorize(req); err != nil {
			return nil, err
		}
		resp, err := b.http.Do(req)
		if err == nil {
			if resp.StatusCode/100 == 2 {
				return resp, nil
			}
			err = b.refused(resp, write)
			if resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
				return nil, err
			}
		} else {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			err = fmt.Errorf("can't reach the bucket %s: %w", b.name, err)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if try == tries {
			return nil, err
		}
		if err := sleep(ctx, 250*time.Millisecond<<try); err != nil {
			return nil, err
		}
	}
}

func (b *Bucket) refused(resp *http.Response, write bool) error {
	defer resp.Body.Close()
	var body struct{ Code, Message string }
	text, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	xml.Unmarshal(text, &body)
	if r := resp.Header.Get("X-Amz-Bucket-Region"); r != "" && r != b.opts.Region && !b.google {
		return fmt.Errorf("the bucket %s is in the region %s, set region in the bucket block of tool \"lake\"", b.name, r)
	}
	switch resp.StatusCode {
	case http.StatusPreconditionFailed, http.StatusConflict:
		if write {
			return errConflict
		}
	case http.StatusNotFound:
		if body.Code == "NoSuchBucket" {
			return fmt.Errorf("there is no bucket %s", b.name)
		}
		return errNotFound
	case http.StatusUnauthorized, http.StatusForbidden:
		needs := "list and read"
		if write {
			needs = "create, change and delete"
		}
		return fmt.Errorf("no access to the bucket %s (%d %s), the account needs to %s objects", b.name, resp.StatusCode, body.Code, needs)
	}
	return fmt.Errorf("the bucket %s answered %d %s", b.name, resp.StatusCode, strings.TrimSpace(body.Code+" "+body.Message))
}

type object struct {
	Name string // without the prefix of the lake
	Size int64
	ETag string
}

// list returns the objects of a folder of the lake, and of the ones in it.
func (b *Bucket) list(ctx context.Context, folder string) ([]object, error) {
	var out []object
	token := ""
	for {
		q := url.Values{"list-type": {"2"}, "prefix": {b.prefix + folder}}
		if token != "" {
			q.Set("continuation-token", token)
		}
		resp, err := b.do(ctx, http.MethodGet, "", q, nil)
		if errors.Is(err, errNotFound) {
			return nil, fmt.Errorf("there is no bucket %s", b.name)
		}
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
			return nil, fmt.Errorf("can't read the list of the bucket %s: %w", b.name, err)
		}
		for _, c := range page.Contents {
			out = append(out, object{strings.TrimPrefix(c.Key, b.prefix), c.Size, c.ETag})
		}
		if !page.IsTruncated || page.NextContinuationToken == "" {
			return out, nil
		}
		token = page.NextContinuationToken
	}
}

// size of an object.
func (b *Bucket) size(ctx context.Context, name string) (int64, error) {
	resp, err := b.do(ctx, http.MethodHead, b.prefix+name, nil, nil)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	if resp.ContentLength < 0 {
		return 0, fmt.Errorf("the bucket doesn't say how large %s is", name)
	}
	return resp.ContentLength, nil
}

// open reads an object. When the connection drops it goes on where it was.
func (b *Bucket) open(ctx context.Context, name string) (io.ReadCloser, error) {
	resp, err := b.do(ctx, http.MethodGet, b.prefix+name, nil, nil)
	if err != nil {
		return nil, err
	}
	return &objectReader{ctx: ctx, b: b, name: name, etag: resp.Header.Get("ETag"), generation: resp.Header.Get("X-Goog-Generation"), size: resp.ContentLength, body: resp.Body}, nil
}

func (b *Bucket) read(ctx context.Context, name string) ([]byte, error) {
	r, err := b.open(ctx, name)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

type objectReader struct {
	ctx        context.Context
	b          *Bucket
	name       string
	etag       string
	generation string // the version of an object of Google
	size       int64  // -1 when unknown
	at         int64
	fails      int
	body       io.ReadCloser
}

func (d *objectReader) Close() error { return d.body.Close() }

func (d *objectReader) Read(p []byte) (int, error) {
	n, err := d.body.Read(p)
	d.at += int64(n)
	if n > 0 {
		d.fails = 0
	}
	if err == nil || err == io.EOF && (d.size < 0 || d.at == d.size) || d.ctx.Err() != nil {
		return n, err
	}
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	if d.fails++; d.fails > 4 || d.size < 0 || d.at >= d.size {
		return n, fmt.Errorf("%s: %w", d.name, err)
	}
	h := http.Header{"Range": {fmt.Sprintf("bytes=%d-", d.at)}}
	if d.etag != "" {
		h.Set("If-Match", d.etag) // never two versions of a file
	}
	resp, again := d.b.do(d.ctx, http.MethodGet, d.b.prefix+d.name, nil, h)
	if again != nil {
		return n, fmt.Errorf("%s: %w", d.name, again)
	}
	if resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return n, fmt.Errorf("the bucket can't continue %s", d.name)
	}
	d.body.Close()
	d.body = resp.Body
	return n, nil
}
