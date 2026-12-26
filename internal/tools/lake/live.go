package lake

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rangertaha/tamcp/internal/config"
	"github.com/rangertaha/tamcp/internal/lake"
)

type liveConfig struct {
	Feeds      []string `hcl:"feeds,optional"`
	Flush      int      `hcl:"flush,optional"`
	Delayed    []string `hcl:"delayed,optional"`
	URL        string   `hcl:"url,optional"`
	DelayedURL string   `hcl:"delayed_url,optional"`
}

// feeds holds the feeds that this program runs.
type feeds struct {
	mu   sync.Mutex
	live *lake.Live
}

func (p *plugin) startLive(names []string, log func(string)) (*lake.Live, error) {
	c := liveConfig{}
	if p.cfg.Live != nil {
		c = *p.cfg.Live
	}
	if len(names) == 0 {
		names = c.Feeds
	}
	if len(names) == 0 {
		names = []string{"stocks_minute", "crypto_minute", "forex_minute"}
	}
	for _, f := range lake.Feeds() {
		if d, err := lake.FindDataset(f.Table); err == nil && slices.Contains(names, f.Name) && p.allowed(d) != nil {
			return nil, fmt.Errorf("the feed %s is gigabytes per day, set allow_tick_data in the config to use it", f.Name)
		}
	}
	delayed := c.Delayed
	if delayed == nil {
		delayed = []string{"stocks", "indices"}
	}
	return p.lake.StartLive(lake.LiveOptions{Key: p.sync.REST.Key, URL: c.URL, DelayedURL: c.DelayedURL, Delayed: delayed,
		Feeds: names, Flush: time.Duration(c.Flush) * time.Second, Log: log})
}

type liveInput struct {
	Feeds []string `json:"feeds,omitempty" jsonschema:"see live_status, default the feeds of the config"`
}

type liveOutput struct {
	Running   bool             `json:"running"`
	Where     string           `json:"where,omitempty" jsonschema:"this server, or another program"`
	Status    *lake.LiveStatus `json:"status,omitempty" jsonschema:"the last state when it isn't running"`
	Available []lake.Feed      `json:"available_feeds"`
	Notes     []string         `json:"notes,omitempty"`
}

func (p *plugin) liveState() (liveOutput, string, error) {
	o := liveOutput{Available: lake.Feeds()}
	if p.feeds.live != nil {
		s := p.feeds.live.Status()
		o.Running, o.Where, o.Status = true, "this server", &s
	} else {
		var err error
		if o.Running, o.Status, err = p.lake.LiveElsewhere(); err != nil {
			return o, "", err
		}
		if o.Running {
			o.Where = "another program"
		}
	}
	if o.Running {
		o.Notes = append(o.Notes, "New rows are in the normal tables after each write, filter on the date of today. "+
			"The flat file of a day replaces them when it is downloaded.")
	}
	return o, "", nil
}

func (p *plugin) liveStatus(context.Context, none) (liveOutput, string, error) {
	p.feeds.mu.Lock()
	defer p.feeds.mu.Unlock()
	return p.liveState()
}

func (p *plugin) liveStart(ctx context.Context, in liveInput) (liveOutput, string, error) {
	p.feeds.mu.Lock()
	defer p.feeds.mu.Unlock()
	if p.feeds.live != nil {
		return liveOutput{}, "", errors.New("the feeds already run in this server, use live_stop first to change them")
	}
	x, err := p.startLive(in.Feeds, nil)
	if err != nil {
		return liveOutput{}, "", err
	}
	p.feeds.live = x
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	x.Ready(ctx)
	o, text, err := p.liveState()
	o.Notes = append(o.Notes, "They end with this server. `tamcp live` runs them without it.")
	return o, text, err
}

func (p *plugin) liveStop(context.Context, none) (liveOutput, string, error) {
	p.feeds.mu.Lock()
	defer p.feeds.mu.Unlock()
	if p.feeds.live == nil {
		o, text, err := p.liveState()
		if err == nil && o.Running {
			err = fmt.Errorf("another program runs the feeds, process %d", o.Status.PID)
		}
		return o, text, err
	}
	s := p.feeds.live.Stop()
	p.feeds.live = nil
	o := liveOutput{Status: &s, Available: lake.Feeds()}
	if s.Error != nil {
		return o, "", fmt.Errorf("stopped, but the last rows couldn't be written: %s", *s.Error)
	}
	return o, "", nil
}

// Close writes the rows of the feeds before the server ends.
func (p *plugin) Close() {
	p.feeds.mu.Lock()
	defer p.feeds.mu.Unlock()
	if p.feeds.live != nil {
		p.feeds.live.Stop()
		p.feeds.live = nil
	}
}

// RunLive runs the feeds without a server, until ctx ends.
func RunLive(ctx context.Context, cfg *config.Config, names []string) error {
	p := &plugin{}
	if err := p.setup(cfg); err != nil {
		return err
	}
	x, err := p.startLive(names, func(s string) {
		fmt.Fprintln(os.Stderr, time.Now().Format(time.DateTime), s)
	})
	if err != nil {
		return err
	}
	var list []string
	for _, f := range x.Status().Feeds {
		list = append(list, f.Feed)
	}
	fmt.Fprintf(os.Stderr, "%s go to %s, Ctrl-C to stop\n", strings.Join(list, ", "), p.lake.Location())
	<-ctx.Done()
	if s := x.Stop(); s.Error != nil {
		return errors.New(cmp.Or(*s.Error, "the last rows couldn't be written"))
	}
	return nil
}
