// Package lake registers the tools for market data on disk: downloads of the
// Massive flat files, SQL, bars with indicators, screens and exports.
//
// HCL config:
//
//	tool "lake" {
//	  enabled         = true
//	  dir             = ""     # default: lake in the datadir
//	  url             = ""     # a lake in a bucket, like gs://bucket/folder or s3://bucket/folder
//	  max_rows        = 200    # rows a tool returns
//	  timeout         = 60     # seconds a query can take
//	  memory_mb       = 4096   # memory a query can use
//	  allow_sync      = true   # let agents download data
//	  max_sync_gb     = 50     # for the running downloads together
//	  allow_tick_data = false  # trades and quotes, gigabytes per day
//
//	  s3 { # the flat files of Massive
//	    access_key = ""
//	    secret_key = ""
//	  }
//
//	  live { # prices of today, from the websockets of Massive
//	    feeds   = ["stocks_minute", "crypto_minute", "forex_minute"]
//	    flush   = 300                   # seconds between writes
//	    delayed = ["stocks", "indices"] # markets that are 15 minutes behind in your plan
//	  }
//
//	  bucket { # sign-in for url, not needed with gcloud or the AWS_* variables
//	    credentials_file = ""   # gs: a service account key
//	    access_key       = ""   # s3
//	    secret_key       = ""
//	    session_token    = ""
//	    region           = ""
//	    endpoint         = ""   # other services with the S3 API
//	    anonymous        = false
//	    cache_mb         = 4096 # files kept on disk
//	    write            = false # downloads and live prices go to the bucket
//	  }
//	}
package lake

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/hcl/v2/gohcl"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/tamcp/internal/config"
	"github.com/rangertaha/tamcp/internal/lake"
	"github.com/rangertaha/tamcp/internal/tools"
	"github.com/rangertaha/tamcp/internal/tools/providers/massive"
)

const Name = "lake"

type Config struct {
	Dir           string        `hcl:"dir,optional"`
	MaxRows       int           `hcl:"max_rows,optional"`
	Timeout       int           `hcl:"timeout,optional"`
	MemoryMB      int           `hcl:"memory_mb,optional"`
	AllowSync     *bool         `hcl:"allow_sync,optional"`
	MaxSyncGB     float64       `hcl:"max_sync_gb,optional"`
	AllowTickData bool          `hcl:"allow_tick_data,optional"`
	S3            *s3Config     `hcl:"s3,block"`
	URL           string        `hcl:"url,optional"`
	Bucket        *bucketConfig `hcl:"bucket,block"`
	Live          *liveConfig   `hcl:"live,block"`
}

type bucketConfig struct {
	CredentialsFile string `hcl:"credentials_file,optional"`
	AccessKey       string `hcl:"access_key,optional"`
	SecretKey       string `hcl:"secret_key,optional"`
	SessionToken    string `hcl:"session_token,optional"`
	Region          string `hcl:"region,optional"`
	Endpoint        string `hcl:"endpoint,optional"`
	Anonymous       bool   `hcl:"anonymous,optional"`
	CacheMB         int    `hcl:"cache_mb,optional"`
	Write           bool   `hcl:"write,optional"`
}

type s3Config struct {
	Endpoint  string `hcl:"endpoint,optional"`
	Bucket    string `hcl:"bucket,optional"`
	AccessKey string `hcl:"access_key,optional"`
	SecretKey string `hcl:"secret_key,optional"`
}

type plugin struct {
	cfg    Config
	lake   *lake.Lake
	engine *lake.Engine
	sync   *lake.Syncer
	jobs   lake.Jobs
	feeds  feeds
}

func (p *plugin) Name() string { return Name }

// setup reads the config.
func (p *plugin) setup(cfg *config.Config) error {
	data := "."
	if cfg != nil {
		data = cmp.Or(cfg.DataDir, data)
		if blk := cfg.GetTool(Name); blk != nil && blk.Body != nil {
			if diags := gohcl.DecodeBody(blk.Body, nil, &p.cfg); diags.HasErrors() {
				return fmt.Errorf("decode lake config: %s", diags.Error())
			}
		}
	}
	c := &p.cfg
	c.MaxRows, c.MaxSyncGB = cmp.Or(c.MaxRows, 200), cmp.Or(c.MaxSyncGB, 50)
	s3 := s3Config{}
	if c.S3 != nil {
		s3 = *c.S3
	}
	rest := &lake.REST{URL: "https://api.massive.com"}
	if cfg != nil {
		if blk := cfg.GetProvider("massive"); blk != nil && blk.Body != nil {
			var m massive.Config
			if diags := gohcl.DecodeBody(blk.Body, nil, &m); diags.HasErrors() {
				return fmt.Errorf("decode massive config: %s", diags.Error())
			}
			rest.URL = cmp.Or(m.URL, rest.URL)
			if m.Rest != nil {
				rest.URL, rest.Key = cmp.Or(m.Rest.URL, rest.URL), m.Rest.APIKey
			}
		}
	}
	var err error
	if p.lake, err = lake.Open(cmp.Or(c.Dir, filepath.Join(data, "lake"))); err != nil {
		return err
	}
	if c.URL != "" {
		b := bucketConfig{}
		if c.Bucket != nil {
			b = *c.Bucket
		}
		bucket, err := lake.OpenBucket(c.URL, lake.BucketOptions{CredentialsFile: b.CredentialsFile, AccessKey: b.AccessKey, SecretKey: b.SecretKey,
			SessionToken: b.SessionToken, Region: b.Region, Endpoint: b.Endpoint, Anonymous: b.Anonymous, Write: b.Write})
		if err != nil {
			return err
		}
		p.lake = p.lake.InBucket(bucket, b.CacheMB)
	}
	p.engine = lake.NewEngine(p.lake, lake.Options{MemoryMB: c.MemoryMB, Timeout: time.Duration(c.Timeout) * time.Second})
	p.sync = &lake.Syncer{Lake: p.lake, MemoryMB: c.MemoryMB, Jobs: 4, REST: rest, Source: &lake.Source{
		Endpoint: cmp.Or(s3.Endpoint, lake.DefaultEndpoint), Bucket: cmp.Or(s3.Bucket, lake.DefaultBucket),
		AccessKey: s3.AccessKey, SecretKey: s3.SecretKey,
	}}
	return nil
}

func (p *plugin) Attach(ctx *tools.Context) error {
	if err := p.setup(ctx.Config); err != nil {
		return err
	}
	c, s := &p.cfg, ctx.Server
	add(s, "list_datasets", "List the tables of market data, with their columns, days and size. Start here.", true, p.list)
	add(s, "describe_table", "Show the columns of a table and some rows of its last day.", true, p.describe)
	add(s, "query", "Run a SELECT in DuckDB SQL over the local tables. Indicators are window functions, like "+
		"rsi(close, 14) OVER (PARTITION BY ticker ORDER BY date), and start at the first row that WHERE lets through: read earlier days too and "+
		"cut them off with QUALIFY date >= DATE '...'. Always filter on date, like SELECT ticker, close FROM stocks_day "+
		"WHERE ticker = 'AAPL' AND date >= DATE '2025-01-01' ORDER BY date. Times are UTC and prices aren't adjusted for splits. "+
		"Use summary for statistics of every column, or export to write all rows to a file.", true, p.query)
	add(s, "get_bars", "Bars of local tables with technical indicators, like rsi(close, 14) or macd(close).signal. Without from it returns "+
		"the newest bars. Use summary for one row per column instead of the bars.", true, p.bars)
	add(s, "find_tickers", "Find tickers by symbol or by words of the name. Needs the table tickers, see sync_start.", true, p.find)
	add(s, "market_overview", "Gainers, losers, most active and unusual volume of one day in a daily table.", true, p.market)
	add(s, "screen", "Find the tickers of a daily table that meet every condition on a day, like [\"rsi(close, 14) < 30\", \"close > sma(close, 200)\"].", true, p.screen)
	add(s, "analyze_tickers", "Return, volatility, Sharpe ratio, drawdown and beta of tickers in a daily table, and the correlation of their returns.", true, p.analyze)
	add(s, "verify_lake", "Compare the files of the local tables with the manifest. With deep it opens every file and counts its rows.", true, p.verify)
	add(s, "export_plan", "Show how many days and bytes export_start would copy to a folder.", true, p.exportPlan)
	add(s, "export_start", "Copy tables to a folder, like one on an external disk. The folder has the same layout, and copying again only adds what is missing.", false, p.exportStart)
	add(s, "export_status", "Progress of an export, or of all of them.", true, p.status("export"))
	add(s, "export_cancel", "Stop an export. Days that are done stay.", false, p.cancel("export"))
	add(s, "doctor", "Check the settings: folder or bucket, keys, connection, and with probe_access which datasets the Massive plan has.", true, p.doctor)
	if p.lake.ReadOnly() {
		return nil // something else downloads to the bucket
	}
	add(s, "list_remote_datasets", "List the datasets of Massive that can be downloaded. Stocks, options and indices are from the US.", true, p.remote)
	add(s, "find_gaps", "Find the days that local tables miss, up to today.", true, p.gaps)
	add(s, "sync_plan", "Show which days and how many bytes sync_start would download.", true, p.syncPlan)
	add(s, "live_status", "The live feeds: which ones run, here or in another program, what they wrote, and which feeds there are.", true, p.liveStatus)
	if c.AllowSync == nil || *c.AllowSync {
		add(s, "sync_start", "Download days of a dataset in the background. Call sync_plan first. See sync_status for the progress.", false, p.syncStart)
		add(s, "backfill_start", "Download every day that local tables miss, in the background.", false, p.backfill)
		add(s, "sync_status", "Progress of a download, or of all of them.", true, p.status("sync"))
		add(s, "sync_cancel", "Stop a download. Days that are done stay.", false, p.cancel("sync"))
		add(s, "live_start", "Add the prices of today to the minute tables while this server runs, from the live feeds of Massive. "+
			"New rows can be queried after a few minutes.", false, p.liveStart)
		add(s, "live_stop", "Stop the live feeds that live_start started. The rows that wait are written first.", false, p.liveStop)
	}
	return nil
}

func add[In, Out any](s *mcp.Server, name, desc string, readOnly bool, f func(context.Context, In) (Out, string, error)) {
	no := false
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: desc, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readOnly, DestructiveHint: &no}},
		func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
			out, text, err := f(ctx, in)
			if err != nil {
				return nil, out, err
			}
			if text == "" {
				b, err := json.Marshal(out)
				if err != nil {
					return nil, out, err
				}
				text = string(b)
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, out, nil
		})
}

// ── reading ──────────────────────────────────────────────────

type none struct{}

type tableInfo struct {
	Name    string        `json:"name"`
	Columns []lake.Column `json:"columns"`
	Days    int           `json:"days"`
	First   string        `json:"first_date"`
	Last    string        `json:"last_date"`
	Rows    int64         `json:"rows"`
	Bytes   int64         `json:"bytes"`
}

type listOutput struct {
	Dir         string            `json:"dir"`
	Tables      []tableInfo       `json:"tables"`
	Unavailable map[string]string `json:"unavailable,omitempty" jsonschema:"tables that can't be read"`
	Hint        string            `json:"hint,omitempty"`
}

func (p *plugin) list(ctx context.Context, _ none) (listOutput, string, error) {
	o := listOutput{Dir: p.lake.Location(), Tables: []tableInfo{}}
	if err := p.lake.Refresh(ctx); err != nil {
		return o, "", err
	}
	m, err := p.lake.Manifest()
	if err != nil {
		return o, "", err
	}
	if o.Unavailable, err = p.engine.Unavailable(ctx); err != nil {
		return o, "", err
	}
	for _, t := range p.lake.Tables() {
		if o.Unavailable[t] != "" {
			continue
		}
		i := tableInfo{Name: t}
		if i.Columns, err = p.engine.Columns(ctx, t); err != nil {
			return o, "", err
		}
		days := p.lake.Days(t)
		if i.Days = len(days); i.Days > 0 {
			i.First, i.Last = days[0], days[i.Days-1]
		}
		for _, e := range m.Tables[t] {
			i.Rows += e.Rows
			i.Bytes += e.ParquetBytes
		}
		o.Tables = append(o.Tables, i)
	}
	if len(o.Tables) == 0 {
		if len(o.Unavailable) > 0 {
			o.Hint = "No table can be read, unavailable says why."
			return o, "", nil
		}
		if p.lake.ReadOnly() {
			o.Hint = "The bucket has no tables at this address, check url in the config."
			return o, "", nil
		}
		o.Hint = "There is no local data yet. See list_remote_datasets, then use sync_plan and sync_start."
	}
	return o, "", nil
}

type describeInput struct {
	Table string `json:"table"`
	Rows  int    `json:"sample_rows,omitempty" jsonschema:"default 5, at most 50"`
}

type describeOutput struct {
	Table   string        `json:"table"`
	Columns []lake.Column `json:"columns"`
	Sample  lake.Result   `json:"sample"`
}

func (p *plugin) describe(ctx context.Context, in describeInput) (describeOutput, string, error) {
	o := describeOutput{Table: in.Table}
	var err error
	if o.Columns, err = p.engine.Columns(ctx, in.Table); err != nil {
		return o, "", err
	}
	days := p.lake.Days(in.Table)
	if len(days) == 0 {
		return o, "", errors.New(p.engine.Coverage(in.Table))
	}
	o.Sample, err = p.engine.Query(ctx, fmt.Sprintf(`SELECT * FROM "%s" WHERE date = DATE '%s'`, in.Table, days[len(days)-1]), min(cmp.Or(max(in.Rows, 0), 5), 50))
	return o, "", err
}

type queryInput struct {
	SQL     string `json:"sql" jsonschema:"one SELECT"`
	MaxRows int    `json:"max_rows,omitempty"`
	Summary bool   `json:"summary,omitempty" jsonschema:"min, max, mean and count of every column over all rows, instead of the rows"`
	Export  string `json:"export,omitempty" jsonschema:"write all rows to this file in the exports folder, like result.parquet, .csv or .json"`
}

type queryOutput struct {
	Result *lake.Result `json:"result,omitempty"`
	File   string       `json:"file,omitempty"`
	Notes  []string     `json:"notes,omitempty"`
}

func (p *plugin) rows(n int) int {
	if n <= 0 {
		return p.cfg.MaxRows
	}
	return min(n, p.cfg.MaxRows)
}

func (p *plugin) query(ctx context.Context, in queryInput) (queryOutput, string, error) {
	if in.Export != "" {
		f, err := p.engine.Export(ctx, in.SQL, in.Export)
		return queryOutput{File: f}, "wrote " + f, err
	}
	var r lake.Result
	var err error
	if in.Summary {
		r, err = p.engine.Summary(ctx, in.SQL)
	} else {
		r, err = p.engine.Query(ctx, in.SQL, p.rows(in.MaxRows))
	}
	if err != nil {
		return queryOutput{}, "", err
	}
	o := queryOutput{Result: &r, Notes: more(r)}
	return o, text(r, o.Notes), nil
}

func more(r lake.Result) []string {
	if !r.Truncated {
		return nil
	}
	return []string{fmt.Sprintf("There are more than these %d rows. Ask for less, or use summary.", r.RowCount)}
}

func text(r lake.Result, notes []string) string {
	s := r.CSV()
	for _, n := range notes {
		s += "\nnote: " + n
	}
	return s
}

type barsInput struct {
	Table      string   `json:"table,omitempty" jsonschema:"default stocks_day"`
	Tickers    []string `json:"tickers" jsonschema:"like AAPL, BTCUSD for crypto and EURUSD for forex tables"`
	From       string   `json:"from,omitempty" jsonschema:"a day, or an age like 30d, 6m, 1y"`
	To         string   `json:"to,omitempty" jsonschema:"a day, included"`
	Indicators []string `json:"indicators,omitempty" jsonschema:"like rsi(close, 14), atr(14) or macd(close, 12, 26, 9)"`
	Summary    bool     `json:"summary,omitempty" jsonschema:"first, last, min, max and mean of every column"`
	MaxRows    int      `json:"max_rows,omitempty"`
}

func day(s string) (string, error) {
	if strings.TrimSpace(s) == "" {
		return "", nil
	}
	return lake.ParseDay(s, lake.Today())
}

func days(from, to string) (string, string, error) {
	f, err := day(from)
	t, err2 := day(to)
	return f, t, errors.Join(err, err2)
}

func (p *plugin) bars(ctx context.Context, in barsInput) (queryOutput, string, error) {
	from, to, err := days(in.From, in.To)
	if err != nil {
		return queryOutput{}, "", err
	}
	table := cmp.Or(in.Table, "stocks_day")
	r, err := p.engine.Bars(ctx, lake.BarsRequest{Table: table, Tickers: in.Tickers, From: from, To: to,
		Indicators: in.Indicators, Summary: in.Summary, Limit: p.rows(in.MaxRows)})
	if err != nil {
		return queryOutput{}, "", err
	}
	o := queryOutput{Result: &r, Notes: more(r)}
	if from == "" && r.Truncated {
		o.Notes = []string{"These are the newest bars. Give from and to for older ones, or use summary."}
	}
	if r.RowCount == 0 {
		o.Notes = append(o.Notes, "No bars for these tickers and days. "+p.engine.Coverage(table)+".")
	}
	return o, text(r, o.Notes), nil
}

type findInput struct {
	Query    string `json:"query" jsonschema:"a symbol, or words of the name of a company, fund, coin or index"`
	Market   string `json:"market,omitempty" jsonschema:"stocks, crypto, fx or indices"`
	Delisted bool   `json:"include_delisted,omitempty"`
	Limit    int    `json:"limit,omitempty" jsonschema:"default 20"`
}

func (p *plugin) find(ctx context.Context, in findInput) (queryOutput, string, error) {
	if err := p.lake.Refresh(ctx); err != nil {
		return queryOutput{}, "", err
	}
	r, err := p.engine.FindTickers(ctx, in.Query, in.Market, in.Delisted, p.rows(cmp.Or(max(in.Limit, 0), 20)))
	if err != nil {
		return queryOutput{}, "", err
	}
	o := queryOutput{Result: &r}
	if r.RowCount == 0 {
		o.Notes = []string{"No match. Try fewer words, or include_delisted."}
	}
	return o, text(r, o.Notes), nil
}

type marketInput struct {
	Table     string   `json:"table,omitempty" jsonschema:"default stocks_day"`
	Date      string   `json:"date,omitempty" jsonschema:"default the last day of the table"`
	Top       int      `json:"top,omitempty" jsonschema:"rows per list, default 10"`
	MinPrice  *float64 `json:"min_price,omitempty" jsonschema:"default 1"`
	MinVolume *float64 `json:"min_volume,omitempty" jsonschema:"default 100000"`
}

func or(v *float64, d float64) float64 {
	if v == nil {
		return d
	}
	return *v
}

func (p *plugin) market(ctx context.Context, in marketInput) (lake.Overview, string, error) {
	d, err := day(in.Date)
	if err != nil {
		return lake.Overview{}, "", err
	}
	o, err := p.engine.Market(ctx, cmp.Or(in.Table, "stocks_day"), d, min(cmp.Or(max(in.Top, 0), 10), 100), or(in.MinPrice, 1), or(in.MinVolume, 1e5))
	if err != nil {
		return o, "", err
	}
	s := fmt.Sprintf("%s against %s\n", o.Date, o.PrevDate)
	for _, l := range []struct {
		name string
		r    lake.Result
	}{{"gainers", o.Gainers}, {"losers", o.Losers}, {"most active", o.MostActive}, {"unusual volume", o.UnusualVolume}} {
		s += "\n" + l.name + ":\n" + l.r.CSV()
	}
	for _, w := range o.Warnings {
		s += "\nnote: " + w
	}
	return o, s, nil
}

type screenInput struct {
	Conditions []string `json:"conditions" jsonschema:"all must be true. Columns, indicators, numbers, + - * /, comparisons, AND, OR and NOT"`
	Table      string   `json:"table,omitempty" jsonschema:"a daily table, default stocks_day"`
	Date       string   `json:"date,omitempty" jsonschema:"default the last day of the table"`
	Sort       string   `json:"sort,omitempty" jsonschema:"a column or indicator, like rsi(close, 14)"`
	Descending bool     `json:"descending,omitempty"`
	MinPrice   *float64 `json:"min_price,omitempty" jsonschema:"default 1"`
	MinVolume  *float64 `json:"min_volume,omitempty" jsonschema:"default 100000"`
	Limit      int      `json:"limit,omitempty"`
}

type screenOutput struct {
	Date   string      `json:"date"`
	Result lake.Result `json:"result"`
	Notes  []string    `json:"notes,omitempty"`
}

func (p *plugin) screen(ctx context.Context, in screenInput) (screenOutput, string, error) {
	d, err := day(in.Date)
	if err != nil {
		return screenOutput{}, "", err
	}
	r, d, notes, err := p.engine.Screen(ctx, lake.ScreenRequest{Table: cmp.Or(in.Table, "stocks_day"), Day: d, Conditions: in.Conditions, Sort: in.Sort,
		Descending: in.Descending, MinPrice: or(in.MinPrice, 1), MinVolume: or(in.MinVolume, 1e5), Limit: p.rows(in.Limit)})
	if err != nil {
		return screenOutput{}, "", err
	}
	if r.Truncated {
		notes = append(notes, "More tickers match. Use sort to see the strongest first.")
	}
	if r.RowCount == 0 {
		notes = append(notes, "Nothing matches. Change a condition, or lower min_price or min_volume.")
	}
	return screenOutput{d, r, notes}, d + "\n" + text(r, notes), nil
}

type analyzeInput struct {
	Tickers   []string `json:"tickers"`
	From      string   `json:"from,omitempty" jsonschema:"a day, or an age like 30d, 6m, 1y. Default all days"`
	To        string   `json:"to,omitempty"`
	Table     string   `json:"table,omitempty" jsonschema:"default stocks_day"`
	Benchmark *string  `json:"benchmark,omitempty" jsonschema:"for beta, default SPY for stocks"`
	PerYear   float64  `json:"periods_per_year,omitempty" jsonschema:"default 252, and 365 for crypto"`
}

func (p *plugin) analyze(ctx context.Context, in analyzeInput) (lake.Analysis, string, error) {
	from, to, err := days(in.From, in.To)
	if err != nil {
		return lake.Analysis{}, "", err
	}
	table, bench, year := cmp.Or(in.Table, "stocks_day"), "", in.PerYear
	if strings.HasPrefix(table, "stocks") {
		bench = "SPY"
	}
	if in.Benchmark != nil {
		bench = strings.TrimSpace(*in.Benchmark)
	}
	if year == 0 {
		year = 252
		if strings.HasPrefix(table, "crypto") {
			year = 365
		}
	}
	a, err := p.engine.Analyze(ctx, table, in.Tickers, from, to, bench, year)
	return a, "", err
}

type verifyInput struct {
	Deep bool `json:"deep,omitempty"`
}

func (p *plugin) verify(ctx context.Context, in verifyInput) (lake.Report, string, error) {
	if err := p.lake.Refresh(ctx); err != nil {
		return lake.Report{}, "", err
	}
	r, err := p.lake.Verify(ctx, in.Deep)
	return r, "", err
}

// ── jobs ─────────────────────────────────────────────────────

type jobInput struct {
	ID string `json:"job_id,omitempty"`
}

type jobsOutput struct {
	Jobs []lake.Status `json:"jobs"`
}

func (p *plugin) status(kind string) func(context.Context, jobInput) (jobsOutput, string, error) {
	return func(_ context.Context, in jobInput) (jobsOutput, string, error) {
		j, err := p.jobs.Status(kind, in.ID)
		return jobsOutput{j}, "", err
	}
}

func (p *plugin) cancel(kind string) func(context.Context, jobInput) (lake.Status, string, error) {
	return func(_ context.Context, in jobInput) (lake.Status, string, error) {
		s, err := p.jobs.Cancel(kind, in.ID)
		return s, "", err
	}
}

type exportInput struct {
	Dir    string   `json:"dir" jsonschema:"full path of the folder"`
	Tables []string `json:"tables,omitempty" jsonschema:"default all"`
	From   string   `json:"from,omitempty"`
	To     string   `json:"to,omitempty"`
}

func (p *plugin) exportPlan(ctx context.Context, in exportInput) (lake.Copy, string, error) {
	if err := p.lake.Refresh(ctx); err != nil {
		return lake.Copy{}, "", err
	}
	from, to, err := days(in.From, in.To)
	if err != nil {
		return lake.Copy{}, "", err
	}
	c, err := p.lake.PlanCopy(in.Dir, in.Tables, from, to)
	return c, "", err
}

type startOutput struct {
	Jobs  []lake.Status `json:"jobs"`
	Notes []string      `json:"notes,omitempty"`
}

func (p *plugin) started(kind string, ids []string, notes []string) (startOutput, string, error) {
	o := startOutput{Jobs: []lake.Status{}, Notes: notes}
	for _, id := range ids {
		s, err := p.jobs.Status(kind, id)
		if err != nil {
			return o, "", err
		}
		o.Jobs = append(o.Jobs, s...)
	}
	return o, "", nil
}

func (p *plugin) exportStart(ctx context.Context, in exportInput) (startOutput, string, error) {
	c, _, err := p.exportPlan(ctx, in)
	if err != nil {
		return startOutput{}, "", err
	}
	if c.Days == 0 {
		return p.started("export", nil, []string{"Everything is already there."})
	}
	if free, err := lake.FreeBytes(c.Dir); err == nil && uint64(c.Bytes) > free {
		return startOutput{}, "", fmt.Errorf("this needs %.1f GB and %s has %.1f GB free, use fewer tables or a shorter time", float64(c.Bytes)/1e9, c.Dir, float64(free)/1e9)
	}
	id, err := p.jobs.Start("export", c.Dir, c.Days, c.Bytes, 0, func(ctx context.Context, pr *lake.Progress) error { return p.lake.RunCopy(ctx, c, pr) })
	if err != nil {
		return startOutput{}, "", err
	}
	return p.started("export", []string{id}, nil)
}

// ── downloads ────────────────────────────────────────────────

type remoteTable struct {
	lake.Dataset
	Doc     string `json:"about,omitempty"`
	Whole   bool   `json:"whole,omitempty" jsonschema:"it is downloaded as a whole, the days don't matter"`
	Local   bool   `json:"local" jsonschema:"some of it is on this computer"`
	Allowed bool   `json:"allowed" jsonschema:"false for trades and quotes unless allow_tick_data is set in the config"`
}

type remoteOutput struct {
	Datasets []remoteTable `json:"datasets"`
}

func (p *plugin) remote(context.Context, none) (remoteOutput, string, error) {
	have := p.lake.Tables()
	var o remoteOutput
	for _, d := range lake.Datasets() {
		if d.LiveOnly() {
			continue
		}
		o.Datasets = append(o.Datasets, remoteTable{d, d.Doc(), d.Snapshot(), slices.Contains(have, d.Table), p.allowed(d) == nil})
	}
	return o, "", nil
}

func (p *plugin) allowed(d lake.Dataset) error {
	if d.Ticks() && !p.cfg.AllowTickData {
		return fmt.Errorf("%s has every trade, quote or value, gigabytes per day. Set allow_tick_data in the config to download it", d.Table)
	}
	return nil
}

type syncInput struct {
	Dataset string `json:"dataset" jsonschema:"like stocks_day, see list_remote_datasets"`
	From    string `json:"from,omitempty" jsonschema:"a day, or an age like 30d, 6m, 1y"`
	To      string `json:"to,omitempty" jsonschema:"default today"`
	Force   bool   `json:"force,omitempty" jsonschema:"download days again that are here"`
}

func (p *plugin) plan(ctx context.Context, in syncInput) (lake.Plan, error) {
	d, err := lake.FindDataset(in.Dataset)
	if err != nil {
		return lake.Plan{}, err
	}
	from, to, err := days(in.From, cmp.Or(in.To, "today"))
	if err != nil {
		return lake.Plan{}, err
	}
	if from == "" && d.Snapshot() {
		from = to
	}
	if from == "" {
		return lake.Plan{}, errors.New("give from, like 2025-01-01 or 1y")
	}
	return p.sync.Plan(ctx, d, from, to, in.Force)
}

func (p *plugin) syncPlan(ctx context.Context, in syncInput) (lake.Plan, string, error) {
	o, err := p.plan(ctx, in)
	return o, "", err
}

func (p *plugin) download(plan lake.Plan) (string, error) {
	if err := p.allowed(plan.Dataset); err != nil {
		return "", err
	}
	return p.jobs.Start("sync", plan.Table, plan.FilesToFetch, plan.DownloadBytes, int64(p.cfg.MaxSyncGB*1e9),
		func(ctx context.Context, pr *lake.Progress) error { return p.sync.Run(ctx, plan, pr) })
}

func (p *plugin) syncStart(ctx context.Context, in syncInput) (startOutput, string, error) {
	plan, err := p.plan(ctx, in)
	if err != nil {
		return startOutput{}, "", err
	}
	if plan.FilesToFetch == 0 {
		if plan.FilesUpToDate == 0 {
			return p.started("sync", nil, []string{"There are no files for these days."})
		}
		return p.started("sync", nil, []string{"Every day is already here."})
	}
	id, err := p.download(plan)
	if err != nil {
		return startOutput{}, "", err
	}
	return p.started("sync", []string{id}, nil)
}

type gapsInput struct {
	Datasets []string `json:"datasets,omitempty" jsonschema:"default every local table that can be downloaded"`
	From     string   `json:"from,omitempty" jsonschema:"default the first local day"`
	To       string   `json:"to,omitempty" jsonschema:"default today"`
}

type gapsOutput struct {
	Tables []lake.Plan `json:"tables"`
	Notes  []string    `json:"notes,omitempty"`
}

func (p *plugin) gaps(ctx context.Context, in gapsInput) (gapsOutput, string, error) {
	o := gapsOutput{Tables: []lake.Plan{}}
	from, to, err := days(in.From, cmp.Or(in.To, "today"))
	if err != nil {
		return o, "", err
	}
	have := p.lake.Tables()
	var sets []lake.Dataset
	for _, n := range in.Datasets {
		d, err := lake.FindDataset(n)
		if err != nil {
			return o, "", err
		}
		sets = append(sets, d)
	}
	if len(in.Datasets) == 0 {
		for _, d := range lake.Datasets() {
			if slices.Contains(have, d.Table) && !d.LiveOnly() {
				sets = append(sets, d)
			}
		}
	}
	for _, d := range sets {
		f := from
		if f == "" {
			l := p.lake.Days(d.Table)
			if len(l) == 0 {
				o.Notes = append(o.Notes, d.Table+" isn't here yet, give from")
				continue
			}
			f = l[0]
		}
		plan, err := p.sync.Plan(ctx, d, f, to, false)
		if err != nil {
			return o, "", err
		}
		o.Tables = append(o.Tables, plan)
	}
	if len(sets) == 0 {
		o.Notes = append(o.Notes, "There are no local tables yet, start with sync_start.")
	}
	return o, "", nil
}

func (p *plugin) backfill(ctx context.Context, in gapsInput) (startOutput, string, error) {
	g, _, err := p.gaps(ctx, in)
	if err != nil {
		return startOutput{}, "", err
	}
	var ids []string
	notes := g.Notes
	for _, plan := range g.Tables {
		if plan.FilesToFetch == 0 {
			continue
		}
		id, err := p.download(plan)
		if err != nil {
			notes = append(notes, plan.Table+": "+err.Error())
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 && len(notes) == 0 {
		notes = []string{"Nothing is missing."}
	}
	return p.started("sync", ids, notes)
}

// ── doctor ───────────────────────────────────────────────────

type doctorInput struct {
	Probe bool `json:"probe_access,omitempty" jsonschema:"also try to read the newest file of every dataset"`
}

type check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

type doctorOutput struct {
	OK     bool    `json:"ok"`
	Checks []check `json:"checks"`
}

func (p *plugin) doctor(ctx context.Context, in doctorInput) (doctorOutput, string, error) {
	o := doctorOutput{OK: true}
	add := func(name string, err error, detail string) {
		if err != nil {
			o.OK, detail = false, err.Error()
		}
		o.Checks = append(o.Checks, check{name, err == nil, detail})
	}
	free, err := lake.FreeBytes(p.lake.Root())
	add("folder", err, fmt.Sprintf("%s, %.1f GB free", p.lake.Root(), float64(free)/1e9))
	if p.lake.Remote() {
		mode := ", can be changed"
		if p.lake.ReadOnly() {
			mode = ", only read"
		}
		add("bucket", p.lake.Refresh(ctx), p.lake.Location()+mode)
		if !o.OK {
			return o, "", nil
		}
	}
	bad, err := p.engine.Unavailable(ctx)
	if err == nil && len(bad) > 0 {
		err = fmt.Errorf("%d tables can't be read, see list_datasets", len(bad))
	}
	add("tables", err, fmt.Sprintf("%d tables", len(p.lake.Tables())))
	r, err := p.lake.Verify(ctx, false)
	if err == nil && len(r.Issues) > 0 {
		err = fmt.Errorf("%d issues, see verify_lake", len(r.Issues))
	}
	add("files", err, fmt.Sprintf("%d days", r.Days))
	if p.lake.ReadOnly() {
		return o, "", nil
	}
	week := lake.Today().AddDate(0, 0, -14).Format(lake.DayFormat)
	today := lake.Today().Format(lake.DayFormat)
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	for i, d := range lake.Datasets() {
		if d.Doc() != "" {
			break // the REST API is checked by using it
		}
		if d.LiveOnly() {
			continue
		}
		if i > 0 && !in.Probe {
			break
		}
		files, err := p.sync.Source.List(ctx, d.Prefix, week, today)
		if i == 0 {
			add("flat files", err, "connected")
			if err != nil || !in.Probe {
				break
			}
		}
		detail := "no files in the last two weeks"
		if err == nil && len(files) > 0 {
			var ok bool
			if ok, err = p.sync.Source.CanRead(ctx, files[len(files)-1]); ok {
				detail = "in your plan"
			} else {
				detail = "not in your plan"
			}
		}
		if err != nil {
			detail = err.Error()
		}
		o.Checks = append(o.Checks, check{"access " + d.Table, detail == "in your plan", detail})
	}
	return o, "", nil
}

func init() { tools.Register(&plugin{}) }
