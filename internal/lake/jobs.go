package lake

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

// Status is a job as the tools show it.
type Status struct {
	ID         string   `json:"job_id"`
	Name       string   `json:"name" jsonschema:"the table or folder"`
	State      string   `json:"state" jsonschema:"running, done, failed or canceled"`
	Days       int      `json:"days"`
	DaysDone   int64    `json:"days_done"`
	DaysFailed int64    `json:"days_failed"`
	Bytes      int64    `json:"bytes"`
	BytesDone  int64    `json:"bytes_done"`
	Rows       int64    `json:"rows"`
	Started    string   `json:"started"`
	Seconds    int      `json:"seconds"`
	Error      string   `json:"error,omitempty"`
	Errors     []string `json:"errors,omitempty"`
}

type job struct {
	id, kind, name string
	days           int
	bytes          int64
	start          time.Time
	progress       Progress
	cancel         context.CancelFunc
	done           chan struct{}

	mu    sync.Mutex
	state string
	err   error
	end   time.Time
}

// Jobs runs downloads and exports in the background. They end with the
// server.
type Jobs struct {
	mu   sync.Mutex
	list []*job
	next int
}

// Start runs f in the background. MaxBytes limits what the running jobs of a
// kind can add up to, 0 is no limit. A name can only run once at a time.
func (j *Jobs) Start(kind, name string, days int, bytes, maxBytes int64, f func(context.Context, *Progress) error) (string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	total := bytes
	for _, x := range j.list {
		if x.kind != kind || x.status().State != "running" {
			continue
		}
		if x.name == name {
			return "", fmt.Errorf("job %s for %s is still running", x.id, name)
		}
		total += x.bytes
	}
	if maxBytes > 0 && total > maxBytes {
		return "", fmt.Errorf("this is %.1f GB with what is running, more than max_sync_gb in the config (%.0f), use a shorter time", float64(total)/1e9, float64(maxBytes)/1e9)
	}
	j.next++
	ctx, cancel := context.WithCancel(context.Background())
	x := &job{id: fmt.Sprintf("%s-%d", kind, j.next), kind: kind, name: name, days: days, bytes: bytes, start: time.Now(),
		cancel: cancel, done: make(chan struct{}), state: "running"}
	j.list = append(j.list, x)
	go func() {
		defer close(x.done)
		defer cancel()
		err := func() (err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("internal error: %v", r)
				}
			}()
			return f(ctx, &x.progress)
		}()
		x.mu.Lock()
		defer x.mu.Unlock()
		x.end, x.err, x.state = time.Now(), err, "done"
		if errors.Is(err, context.Canceled) {
			x.err, x.state = nil, "canceled"
		} else if err != nil {
			x.state = "failed"
		}
	}()
	return x.id, nil
}

func (x *job) status() Status {
	x.mu.Lock()
	defer x.mu.Unlock()
	end := x.end
	if end.IsZero() {
		end = time.Now()
	}
	s := Status{ID: x.id, Name: x.name, State: x.state, Days: x.days, DaysDone: x.progress.Files.Load(), DaysFailed: x.progress.Failed.Load(),
		Bytes: x.bytes, BytesDone: x.progress.Bytes.Load(), Rows: x.progress.Rows.Load(), Started: x.start.UTC().Format(time.RFC3339),
		Seconds: int(end.Sub(x.start).Seconds()), Errors: x.progress.Errors()}
	if x.err != nil {
		s.Error = x.err.Error()
	}
	return s
}

func (j *Jobs) find(kind, id string) (*job, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	i := slices.IndexFunc(j.list, func(x *job) bool { return x.id == id && x.kind == kind })
	if i < 0 {
		return nil, fmt.Errorf("there is no job %q", id)
	}
	return j.list[i], nil
}

// Status returns one job, or all of a kind when id is empty, the newest
// first.
func (j *Jobs) Status(kind, id string) ([]Status, error) {
	if id != "" {
		x, err := j.find(kind, id)
		if err != nil {
			return nil, err
		}
		return []Status{x.status()}, nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	out := []Status{}
	for _, x := range slices.Backward(j.list) {
		if x.kind == kind {
			out = append(out, x.status())
		}
	}
	return out, nil
}

// Cancel stops a job and waits for it, at most 10 seconds.
func (j *Jobs) Cancel(kind, id string) (Status, error) {
	x, err := j.find(kind, id)
	if err != nil {
		return Status{}, err
	}
	x.cancel()
	select {
	case <-x.done:
	case <-time.After(10 * time.Second):
	}
	return x.status(), nil
}
