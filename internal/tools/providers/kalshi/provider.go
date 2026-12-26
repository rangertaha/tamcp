// Package kalshi exposes Kalshi's prediction-market API as MCP tools.
//
// HCL config block:
//
//	provider "kalshi" {
//	  enabled = true
//	  url     = "https://api.elections.kalshi.com/trade-api/v2"
//	  apikey  = ""
//	}
package kalshi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/hcl/v2/gohcl"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/tamcp/internal/tools"
)

const (
	Name           = "kalshi"
	defaultBaseURL = "https://api.elections.kalshi.com/trade-api/v2"
)

// Config is the HCL shape of the `provider "kalshi" { ... }` block.
type Config struct {
	URL    string `hcl:"url,optional"`
	APIKey string `hcl:"apikey,optional"`
}

type plugin struct {
	cfg  Config
	http *http.Client
}

func (p *plugin) Name() string { return Name }

func (p *plugin) Attach(ctx *tools.Context) error {
	if ctx.Config != nil {
		if blk := ctx.Config.GetProvider(Name); blk != nil && blk.Body != nil {
			if diags := gohcl.DecodeBody(blk.Body, nil, &p.cfg); diags.HasErrors() {
				return fmt.Errorf("decode kalshi config: %s", diags.Error())
			}
		}
	}
	if strings.TrimSpace(p.cfg.URL) == "" {
		p.cfg.URL = defaultBaseURL
	}
	p.http = &http.Client{Timeout: 30 * time.Second}

	mcp.AddTool(ctx.Server, &mcp.Tool{
		Name:        "kalshi_markets",
		Description: "List Kalshi markets. Returns ticker, title, status, yes/no bid/ask in cents, volume, and close time.",
	}, p.handleMarkets)

	mcp.AddTool(ctx.Server, &mcp.Tool{
		Name:        "kalshi_events",
		Description: "List Kalshi events (groups of related markets). Returns event ticker, title, category, and member market tickers.",
	}, p.handleEvents)
	return nil
}

// ── markets ──────────────────────────────────────────────────

type marketsInput struct {
	Limit       int    `json:"limit,omitempty" jsonschema:"max markets (default 100, max 1000)"`
	Status      string `json:"status,omitempty" jsonschema:"open, closed, settled (default open)"`
	EventTicker string `json:"event_ticker,omitempty" jsonschema:"filter to a specific event"`
	Cursor      string `json:"cursor,omitempty" jsonschema:"pagination cursor returned by a prior call"`
}

type marketsOutput struct {
	Count   int             `json:"count"`
	Markets []*KalshiMarket `json:"markets"`
	Cursor  string          `json:"cursor,omitempty"`
}

// KalshiMarket is the partial Kalshi market shape we surface. Prices are in cents and can have a
// fraction. A number Kalshi didn't send is null.
type KalshiMarket struct {
	Ticker         string   `json:"ticker"`
	EventTicker    string   `json:"event_ticker"`
	Title          string   `json:"title"`
	Status         string   `json:"status"`
	YesBid         *float64 `json:"yes_bid"`
	YesAsk         *float64 `json:"yes_ask"`
	NoBid          *float64 `json:"no_bid"`
	NoAsk          *float64 `json:"no_ask"`
	LastPrice      *float64 `json:"last_price"`
	Volume         *float64 `json:"volume"`
	OpenInterest   *float64 `json:"open_interest"`
	CloseTime      string   `json:"close_time,omitempty"`
	YesProbability float64  `json:"yes_probability,omitempty"`
}

type marketsResp struct {
	Markets []rawMarket `json:"markets"`
	Cursor  string      `json:"cursor"`
}

// rawMarket is what Kalshi sends: prices in dollars, and all numbers as text.
type rawMarket struct {
	Ticker       string   `json:"ticker"`
	EventTicker  string   `json:"event_ticker"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	YesBid       *float64 `json:"yes_bid_dollars,string"`
	YesAsk       *float64 `json:"yes_ask_dollars,string"`
	NoBid        *float64 `json:"no_bid_dollars,string"`
	NoAsk        *float64 `json:"no_ask_dollars,string"`
	LastPrice    *float64 `json:"last_price_dollars,string"`
	Volume       *float64 `json:"volume_fp,string"`
	OpenInterest *float64 `json:"open_interest_fp,string"`
	CloseTime    string   `json:"close_time"`
}

func (p *plugin) handleMarkets(_ context.Context, _ *mcp.CallToolRequest, in marketsInput) (*mcp.CallToolResult, marketsOutput, error) {
	q := url.Values{}
	limit := in.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	q.Set("limit", strconv.Itoa(limit))
	if in.Status != "" {
		q.Set("status", in.Status)
	} else {
		q.Set("status", "open")
	}
	if in.EventTicker != "" {
		q.Set("event_ticker", in.EventTicker)
	}
	if in.Cursor != "" {
		q.Set("cursor", in.Cursor)
	}

	var resp marketsResp
	if err := p.getJSON("/markets", q, &resp); err != nil {
		return nil, marketsOutput{}, err
	}
	out := marketsOutput{Count: len(resp.Markets), Cursor: resp.Cursor, Markets: make([]*KalshiMarket, 0, len(resp.Markets))}
	for _, r := range resp.Markets {
		out.Markets = append(out.Markets, normalize(r))
	}
	return marshalResult(out)
}

// ── events ───────────────────────────────────────────────────

type eventsInput struct {
	Limit  int    `json:"limit,omitempty" jsonschema:"max events (default 100, max 200)"`
	Status string `json:"status,omitempty" jsonschema:"open, closed, settled (default open)"`
	Cursor string `json:"cursor,omitempty"`
}

type eventsOutput struct {
	Count  int            `json:"count"`
	Events []*KalshiEvent `json:"events"`
	Cursor string         `json:"cursor,omitempty"`
}

type KalshiEvent struct {
	EventTicker string   `json:"event_ticker"`
	Title       string   `json:"title"`
	Category    string   `json:"category"`
	Markets     []string `json:"markets,omitempty"`
}

type eventsResp struct {
	Events []rawEvent `json:"events"`
	Cursor string     `json:"cursor"`
}

type rawEvent struct {
	EventTicker string      `json:"event_ticker"`
	Title       string      `json:"title"`
	Category    string      `json:"category"`
	Markets     []rawMarket `json:"markets"`
}

func (p *plugin) handleEvents(_ context.Context, _ *mcp.CallToolRequest, in eventsInput) (*mcp.CallToolResult, eventsOutput, error) {
	q := url.Values{}
	limit := in.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 200 {
		limit = 200
	}
	q.Set("limit", strconv.Itoa(limit))
	if in.Status != "" {
		q.Set("status", in.Status)
	} else {
		q.Set("status", "open")
	}
	if in.Cursor != "" {
		q.Set("cursor", in.Cursor)
	}

	// Kalshi leaves the markets out by default.
	q.Set("with_nested_markets", "true")

	var resp eventsResp
	if err := p.getJSON("/events", q, &resp); err != nil {
		return nil, eventsOutput{}, err
	}
	out := eventsOutput{Count: len(resp.Events), Cursor: resp.Cursor, Events: make([]*KalshiEvent, 0, len(resp.Events))}
	for _, r := range resp.Events {
		ev := &KalshiEvent{
			EventTicker: r.EventTicker,
			Title:       r.Title,
			Category:    r.Category,
		}
		for _, m := range r.Markets {
			ev.Markets = append(ev.Markets, m.Ticker)
		}
		out.Events = append(out.Events, ev)
	}
	return marshalResultEvents(out)
}

// ── HTTP ─────────────────────────────────────────────────────

func (p *plugin) getJSON(path string, q url.Values, out any) error {
	u, err := url.Parse(strings.TrimRight(p.cfg.URL, "/") + path)
	if err != nil {
		return err
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequest("GET", u.String(), nil)
	if err != nil {
		return err
	}
	if p.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)
	}
	resp, err := p.http.Do(req)
	if err != nil {
		return tools.RequestError(Name, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return tools.StatusError(Name, path, resp.StatusCode, body)
	}
	return json.Unmarshal(body, out)
}

func normalize(r rawMarket) *KalshiMarket {
	m := &KalshiMarket{
		Ticker:       r.Ticker,
		EventTicker:  r.EventTicker,
		Title:        r.Title,
		Status:       r.Status,
		YesBid:       cents(r.YesBid),
		YesAsk:       cents(r.YesAsk),
		NoBid:        cents(r.NoBid),
		NoAsk:        cents(r.NoAsk),
		LastPrice:    cents(r.LastPrice),
		Volume:       r.Volume,
		OpenInterest: r.OpenInterest,
		CloseTime:    r.CloseTime,
	}
	// Mid yes-price as a probability in [0,1]. With no orders the bid is 0 and the ask is 0 or 1,
	// and the middle of that says nothing.
	if r.YesBid != nil && r.YesAsk != nil {
		bid, ask := *r.YesBid, *r.YesAsk
		if bid > 0 || (ask > 0 && ask < 1) {
			m.YesProbability = math.Round((bid+ask)/2*1e6) / 1e6
		}
	}
	return m
}

// cents converts dollars, rounded so 0.29 is 29 and not 28.999999999999996.
func cents(dollars *float64) *float64 {
	if dollars == nil {
		return nil
	}
	c := math.Round(*dollars*1e6) / 1e4
	return &c
}

func marshalResult(o marketsOutput) (*mcp.CallToolResult, marketsOutput, error) {
	b, err := json.Marshal(o)
	if err != nil {
		return nil, o, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, o, nil
}

func marshalResultEvents(o eventsOutput) (*mcp.CallToolResult, eventsOutput, error) {
	b, err := json.Marshal(o)
	if err != nil {
		return nil, o, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, o, nil
}

func init() { tools.Register(&plugin{}) }
