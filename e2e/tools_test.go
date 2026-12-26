//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestPlots(t *testing.T) {
	t.Parallel()
	s := start(t, plots)
	csv := filepath.Join(root, "examples", "prices.csv")
	series := []any{
		map[string]any{"name": "close", "y": []any{nil, 2, 3.5, 3, 5}},
		map[string]any{"name": "sma", "y": []any{nil, nil, 2.5, 3, 4}},
	}
	for name, args := range map[string]map[string]any{
		"plot_line":          {"title": "Close", "series": series},
		"plot_scatter":       {"series": series},
		"plot_histogram":     {"values": []any{1, 2, 2, 3, 3, 3}, "bins": 3},
		"plot_bar":           {"labels": []any{"a", "b"}, "values": []any{1, 2}},
		"plot_csv_line":      {"path": csv, "symbol": "ABJ", "y_cols": []any{"close", "open"}},
		"plot_csv_scatter":   {"path": csv, "symbol": "ABJ", "x_col": "open", "y_cols": []any{"close"}},
		"plot_csv_histogram": {"path": csv, "symbol": "ABJ", "column": "close"},
	} {
		t.Run(name, func(t *testing.T) {
			args["filename"] = name
			var out struct{ Path string }
			res := s.ok(t, name, args, &out)
			if want := "plots/" + name + ".png"; ours(out.Path) != want {
				t.Errorf("path is %q, want %q", out.Path, want)
			}
			file, err := os.ReadFile(filepath.Join(s.dir, "plots", name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := png.Decode(bytes.NewReader(file)); err != nil {
				t.Error(err)
			}
			i := slices.IndexFunc(res.Content, func(c mcp.Content) bool { _, ok := c.(*mcp.ImageContent); return ok })
			if i < 0 || !bytes.Equal(res.Content[i].(*mcp.ImageContent).Data, file) {
				t.Error("the answer doesn't have the image of the file")
			}
		})
	}

	var out struct{ Chart string }
	s.ok(t, "plot_terminal", map[string]any{"title": "Prices", "series": series}, &out)
	for _, want := range []string{"[1] close", "[2] sma", "Prices"} {
		if !strings.Contains(out.Chart, want) {
			t.Errorf("%q isn't in the chart", want)
		}
	}

	s.fails(t, "plot_line", map[string]any{"series": []any{}}, "series")
	s.fails(t, "plot_line", map[string]any{"series": series, "filename": "../out.png"}, "has a folder")
	s.fails(t, "plot_csv_line", map[string]any{"path": "none.csv", "y_cols": []any{"close"}}, "none.csv")
	s.fails(t, "plot_csv_histogram", map[string]any{"path": csv, "column": "nope"}, "nope")
	if _, err := os.Stat(filepath.Join(s.dir, "out.png")); err == nil {
		t.Error("a plot was written outside output_dir")
	}
}

func TestCSV(t *testing.T) {
	t.Parallel()
	s := start(t, prices())
	var out struct {
		Count  int
		Series map[string][]float64
	}
	s.ok(t, "csv_bars", map[string]any{"symbol": "abj", "fields": []any{"close"}}, &out)
	if out.Count == 0 || len(out.Series) != 1 || len(out.Series["close"]) != out.Count {
		t.Errorf("count is %d, with %d columns and %d closes", out.Count, len(out.Series), len(out.Series["close"]))
	}
	s.fails(t, "csv_bars", map[string]any{"symbol": "NOPE"}, "NOPE")
	s.fails(t, "csv_bars", map[string]any{"symbol": "ABJ", "fields": []any{"nope"}}, "nope")
}

const key = "secret-key"

// The requests go to a local server. It answers by path, and keeps the last request.
type api struct {
	*httptest.Server
	answers map[string]string
	status  int
	last    *http.Request
}

func newAPI(t *testing.T, answers map[string]string) *api {
	a := &api{answers: answers}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.last = r
		if a.status != 0 {
			http.Error(w, "refused", a.status)
			return
		}
		body, ok := a.answers[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, body)
	}))
	t.Cleanup(a.Close)
	return a
}

// asked checks the query of the last request.
func (a *api) asked(t *testing.T, want url.Values) {
	t.Helper()
	if got := a.last.URL.Query(); !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("%s was asked for %v, want %v", a.last.URL.Path, got, want)
	}
}

// refuses checks the errors for the answers of an API that don't have data.
func (a *api) refuses(t *testing.T, s *server, tool string, args map[string]any) {
	t.Helper()
	for _, status := range []int{401, 429, 500} {
		a.status = status
		s.fails(t, tool, args, fmt.Sprint(status))
	}
	a.Close()
	s.fails(t, tool, args)
	if got := text(s.call(t, tool, args)); got == "" || strings.Contains(got, key) {
		t.Errorf("%s: error is %q", tool, got)
	}
}

func TestMassive(t *testing.T) {
	t.Parallel()
	const bars = `{"ticker":"AAPL","resultsCount":3,"results":[{"t":%d,"o":1,"h":4,"l":0.5,"c":3,"v":100.5,"vw":2,"n":7},{"t":%d,"c":2},{"t":%d,"c":1}]}`
	first, second, third := int64(1735794000000), int64(1735880400000), int64(1736139600000)
	a := newAPI(t, map[string]string{
		"/v2/aggs/ticker/AAPL/range/1/day/2025-01-02/2025-01-31":         fmt.Sprintf(bars, first, second, third),
		"/v2/aggs/ticker/AAPL/range/1/day/2025-01-12/2025-01-31":         fmt.Sprintf(bars, third, second, first),
		"/v2/aggs/ticker/X:BTCUSD/range/4/hour/1735794000000/2025-01-31": `{"resultsCount":0}`,
		// The sample answer in Massive's documentation.
		"/v2/last/nbbo/AAPL":    `{"results":{"P":127.98,"S":7,"T":"AAPL","X":19,"p":127.96,"q":83480742,"s":1,"t":1617827221349730300,"x":11,"y":1617827221349366000,"z":3},"status":"OK"}`,
		"/v2/last/nbbo/BACpA":   `{"status":"OK"}`,
		"/v3/reference/tickers": `{"results":[{"ticker":"AAPL","name":"Apple","market":"stocks","active":true}]}`,
	})
	s := start(t, fmt.Sprintf("provider \"massive\" {\n enabled = true\n rest {\n url = %q\n apikey = %q\n }\n}\n", a.URL, key))

	type result struct {
		Symbol string
		Count  int
		Bars   []struct {
			Time          string
			Close, Volume float64
		}
	}
	// The first bars after from.
	var got result
	args := map[string]any{"symbol": "aapl", "from": "2025-01-02", "to": "2025-01-31", "limit": 2}
	s.ok(t, "massive_bars", args, &got)
	if got.Count != 2 || got.Bars[0].Time != "2025-01-02T05:00:00Z" || got.Bars[0].Close != 3 || got.Bars[0].Volume != 100.5 || got.Bars[1].Close != 2 {
		t.Errorf("bars are %+v", got)
	}
	a.asked(t, url.Values{"sort": {"asc"}, "limit": {"3"}, "apikey": {key}})

	// The newest bars, also with the oldest first. 19 days are enough for 6 bars.
	got = result{}
	s.ok(t, "massive_bars", map[string]any{"symbol": "AAPL", "to": "2025-01-31", "limit": 6}, &got)
	if got.Count != 3 || got.Bars[0].Close != 1 || got.Bars[2].Close != 3 {
		t.Errorf("bars are %+v", got)
	}
	a.asked(t, url.Values{"sort": {"desc"}, "limit": {"7"}, "apikey": {key}})

	// The limit of the API is in minutes here, and the market is in front of the symbol.
	got = result{}
	s.ok(t, "massive_bars", map[string]any{"symbol": "btcusd", "market": "crypto", "interval": "4h", "from": "2025-01-02T05:00:00Z", "to": "2025-01-31", "limit": 9}, &got)
	if got.Symbol != "X:BTCUSD" || got.Count != 0 || got.Bars == nil {
		t.Errorf("bars are %+v", got)
	}
	a.asked(t, url.Values{"sort": {"asc"}, "limit": {"2400"}, "apikey": {key}})

	for name, bad := range map[string]map[string]any{
		"symbol is empty": {"symbol": " "},
		"interval":        {"symbol": "AAPL", "interval": "fast"},
		"market":          {"symbol": "AAPL", "market": "bonds"},
		"at most 832":     {"symbol": "AAPL", "interval": "1h", "limit": 833},
		"is after":        {"symbol": "AAPL", "from": "2025-02-01", "to": "2025-01-31"},
		"is not a date":   {"symbol": "AAPL", "from": "yesterday"},
	} {
		s.fails(t, "massive_bars", bad, name)
	}

	var quote struct {
		Bid, Ask  float64
		BidSize   float64 `json:"bid_size"`
		AskSize   float64 `json:"ask_size"`
		Timestamp string
	}
	s.ok(t, "massive_quote", map[string]any{"symbol": "AAPL"}, &quote)
	if quote.Bid != 127.96 || quote.Ask != 127.98 || quote.BidSize != 1 || quote.AskSize != 7 || quote.Timestamp != "2021-04-07T20:27:01.3497303Z" {
		t.Errorf("quote is %+v", quote)
	}
	s.fails(t, "massive_quote", map[string]any{"symbol": "BACpA"}, "no quote for BACpA")
	s.fails(t, "massive_quote", map[string]any{"symbol": "BTCUSD", "market": "crypto"}, "only stocks")

	var tickers struct {
		Tickers []struct{ Symbol, Name string }
	}
	s.ok(t, "massive_tickers", map[string]any{"search": "app", "limit": 5000}, &tickers)
	if len(tickers.Tickers) != 1 || tickers.Tickers[0].Name != "Apple" {
		t.Errorf("tickers are %+v", tickers)
	}
	a.asked(t, url.Values{"search": {"app"}, "limit": {"1000"}, "active": {"true"}, "apikey": {key}})

	a.refuses(t, s, "massive_bars", args)
}

func TestPolymarket(t *testing.T) {
	t.Parallel()
	a := newAPI(t, map[string]string{
		"/markets": `[{"id":"1","slug":"rain","question":"Rain?","active":true,"volume":"12.5","outcomePrices":"[\"0.6\",\"0.4\"]"}]`,
	})
	s := start(t, fmt.Sprintf("provider \"polymarket\" {\n enabled = true\n url = %q\n apikey = %q\n}\n", a.URL, key))

	type market struct {
		Slug              string
		Volume            float64
		YesPrice, NoPrice float64
	}
	want := market{"rain", 12.5, 0.6, 0.4}
	var list struct{ Markets []market }
	s.ok(t, "polymarket_markets", map[string]any{"category": "weather"}, &list)
	if len(list.Markets) != 1 || list.Markets[0] != want {
		t.Errorf("markets are %+v", list)
	}
	a.asked(t, url.Values{"category": {"weather"}, "limit": {"50"}, "active": {"true"}})
	if got := a.last.Header.Get("Authorization"); got != "Bearer "+key {
		t.Errorf("Authorization is %q", got)
	}

	var one market
	s.ok(t, "polymarket_market", map[string]any{"slug": "rain"}, &one)
	if one != want {
		t.Errorf("market is %+v", one)
	}
	a.answers["/markets"] = "[]"
	s.fails(t, "polymarket_market", map[string]any{"slug": "snow"}, "snow")
	s.fails(t, "polymarket_market", map[string]any{}, "slug")
	a.refuses(t, s, "polymarket_markets", map[string]any{})
}

func TestKalshi(t *testing.T) {
	t.Parallel()
	a := newAPI(t, map[string]string{
		// The first one is how Kalshi answers, the second has no orders and the third no numbers.
		"/markets": `{"cursor":"next","markets":[
			{"ticker":"RAIN-1","yes_bid_dollars":"0.2900","yes_ask_dollars":"0.3150","no_bid_dollars":"0.6850",
			 "no_ask_dollars":"0.7100","last_price_dollars":"0.3000","volume_fp":"6800.34","open_interest_fp":"6674.12"},
			{"ticker":"RAIN-2","yes_bid_dollars":"0.0000","yes_ask_dollars":"1.0000"},
			{"ticker":"RAIN-3"}]}`,
		"/events": `{"events":[{"event_ticker":"RAIN","title":"Rain","markets":[{"ticker":"RAIN-1","yes_bid_dollars":"0.2900"}]}]}`,
	})
	s := start(t, fmt.Sprintf("provider \"kalshi\" {\n enabled = true\n url = %q\n apikey = %q\n}\n", a.URL, key))

	var markets struct {
		Cursor  string
		Markets []map[string]any
	}
	s.ok(t, "kalshi_markets", map[string]any{"event_ticker": "RAIN"}, &markets)
	if markets.Cursor != "next" || len(markets.Markets) != 3 {
		t.Fatalf("markets are %+v", markets)
	}
	for name, want := range map[string]float64{
		"yes_bid": 29, "yes_ask": 31.5, "no_bid": 68.5, "no_ask": 71, "last_price": 30,
		"volume": 6800.34, "open_interest": 6674.12, "yes_probability": 0.3025,
	} {
		if got := markets.Markets[0][name]; got != want {
			t.Errorf("%s is %v, want %v", name, got, want)
		}
	}
	if got, ok := markets.Markets[1]["yes_probability"]; ok {
		t.Errorf("a market with no orders has the probability %v", got)
	}
	if got, ok := markets.Markets[2]["yes_bid"]; !ok || got != nil {
		t.Errorf("a missing price is %v, want null", got)
	}
	a.asked(t, url.Values{"event_ticker": {"RAIN"}, "limit": {"100"}, "status": {"open"}})

	var events struct{ Events []struct{ Markets []string } }
	s.ok(t, "kalshi_events", map[string]any{"status": "closed", "limit": 900}, &events)
	if len(events.Events) != 1 || !slices.Equal(events.Events[0].Markets, []string{"RAIN-1"}) {
		t.Errorf("events are %+v", events)
	}
	a.asked(t, url.Values{"limit": {"200"}, "status": {"closed"}, "with_nested_markets": {"true"}})
	a.refuses(t, s, "kalshi_events", map[string]any{})
}

// Tools that aren't finished have to say so. No other tool may be missing here.
func TestEveryToolIsTested(t *testing.T) {
	t.Parallel()
	s := start(t, prices()+plots+"provider \"massive\" {\n enabled = true\n}\nprovider \"polymarket\" {\n enabled = true\n}\nprovider \"kalshi\" {\n enabled = true\n}\n"+
		"broker \"polymarket\" {\n enabled = true\n}\nbroker \"kalshi\" {\n enabled = true\n}\nbroker \"coinbase\" {\n enabled = true\n}\n")
	list, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	tested := strings.Fields(`analysis sentiment ner list_datasets describe_table query get_bars find_tickers market_overview screen analyze_tickers
		verify_lake list_remote_datasets find_gaps sync_plan sync_start backfill_start sync_status sync_cancel live_status live_start live_stop doctor
		export_plan export_start export_status export_cancel train_model predict list_models delete_model indicator csv_bars massive_bars massive_quote massive_tickers polymarket_markets polymarket_market
		kalshi_markets kalshi_events plot_line plot_scatter plot_histogram plot_bar plot_terminal
		plot_csv_line plot_csv_scatter plot_csv_histogram recipes`)
	for _, tool := range list.Tools {
		if tool.Description == "" || tool.InputSchema == nil {
			t.Errorf("%s has no description or arguments", tool.Name)
		}
		if i := slices.Index(tested, tool.Name); i >= 0 {
			tested = slices.Delete(tested, i, i+1)
			continue
		}
		if !strings.HasPrefix(tool.Description, "PLACEHOLDER") {
			t.Errorf("%s has no test", tool.Name)
			continue
		}
		args := map[string]any{}
		if schema, ok := tool.InputSchema.(map[string]any); ok {
			props, _ := schema["properties"].(map[string]any)
			required, _ := schema["required"].([]any)
			for _, name := range required {
				p, _ := props[name.(string)].(map[string]any)
				switch p["type"] {
				case "string":
					args[name.(string)] = "x"
				case "number", "integer":
					args[name.(string)] = 1
				}
			}
		}
		var out struct{ Status string }
		if s.ok(t, tool.Name, args, &out); out.Status != "not_implemented" {
			t.Errorf("%s has the status %q", tool.Name, out.Status)
		}
	}
	if len(tested) > 0 {
		t.Errorf("the server doesn't have %v", tested)
	}
}

func TestPrompts(t *testing.T) {
	t.Parallel()
	s := start(t, "")
	ctx := context.Background()
	list, err := s.ListPrompts(ctx, nil)
	if err != nil || len(list.Prompts) == 0 {
		t.Fatalf("%d prompts: %v", len(list.Prompts), err)
	}
	for _, p := range list.Prompts {
		if len(p.Arguments) != 1 {
			t.Fatalf("%s has %d arguments", p.Name, len(p.Arguments))
		}
		value := "does AAPL rise"
		if p.Arguments[0].Name == "symbol" {
			value = "aapl"
		}
		res, err := s.GetPrompt(ctx, &mcp.GetPromptParams{Name: p.Name, Arguments: map[string]string{p.Arguments[0].Name: value}})
		if err != nil {
			t.Errorf("%s: %v", p.Name, err)
			continue
		}
		if c, ok := res.Messages[0].Content.(*mcp.TextContent); !ok || !strings.Contains(c.Text, "AAPL") {
			t.Errorf("%s doesn't have the symbol", p.Name)
		}
		if _, err := s.GetPrompt(ctx, &mcp.GetPromptParams{Name: p.Name}); err == nil {
			t.Errorf("%s works without its argument", p.Name)
		}
	}
}

func TestCommands(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, args := range [][]string{{"version"}, {"--help"}, {"init", "--user"}} {
		if out, err := command(dir, args...).CombinedOutput(); err != nil {
			t.Errorf("tamcp %v: %v\n%s", args, err, out)
		}
	}
	// the server starts with the config that init wrote, and the config of a
	// project can turn on what is off there
	if err := os.WriteFile(filepath.Join(dir, "project.hcl"), []byte("logging {}\nprovider \"kalshi\" {\n enabled = true\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"server"}, {"--config", "project.hcl", "server"}} {
		s, err := mcp.NewClient(&mcp.Implementation{Name: "e2e"}, nil).Connect(t.Context(), &mcp.CommandTransport{Command: command(dir, args...)}, nil)
		if err != nil {
			t.Fatalf("tamcp %v: %v", args, err)
		}
		list, err := s.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		has := func(name string) bool {
			return slices.ContainsFunc(list.Tools, func(t *mcp.Tool) bool { return t.Name == name })
		}
		if has("kalshi_markets") != (len(args) > 1) || has("kalshi_place_order") || has("coinbase_balance") || !has("indicator") {
			t.Errorf("tamcp %v has the wrong tools", args)
		}
		s.Close()
	}
	if out, err := command(dir, "--config", "none.hcl", "server").CombinedOutput(); err == nil {
		t.Errorf("the server started without its config\n%s", out)
	}
}
