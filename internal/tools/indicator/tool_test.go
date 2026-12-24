package indicator

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/tamcp/internal/tools"
	_ "github.com/rangertaha/tamcp/internal/tools/indicators/all"
)

// connect returns a function that calls the indicator tool through a client.
func connect(t *testing.T) func(args any) (body string, isError bool) {
	t.Helper()
	ctx := context.Background()
	server := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	if err := (&plugin{}).Attach(&tools.Context{Server: server}); err != nil {
		t.Fatal(err)
	}
	st, ct := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return func(args any) (string, bool) {
		t.Helper()
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "indicator", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError && res.StructuredContent == nil {
			t.Error("no structured content")
		}
		return res.Content[0].(*mcp.TextContent).Text, res.IsError
	}
}

// The output of one call, nulls included, is the input of the next.
func TestChainedIndicators(t *testing.T) {
	call := connect(t)
	sma := func(values []any) []any {
		body, isError := call(map[string]any{"name": "sma", "args": map[string]any{"values": values, "period": 2}})
		if isError {
			t.Fatal(body)
		}
		var out struct{ Result struct{ Values []any } }
		if err := json.Unmarshal([]byte(body), &out); err != nil {
			t.Fatal(err)
		}
		return out.Result.Values
	}
	got := sma(sma([]any{1, 3, 5, 9}))
	want := []any{nil, nil, 3.0, 5.5}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %v, want %v", got, want)
			break
		}
	}
}

// Clients write the same call in different ways.
func TestLooselyWrittenCalls(t *testing.T) {
	call := connect(t)
	want, isError := call(json.RawMessage(`{"name": "sma", "args": {"values": [1, 3, 5, 9], "period": 2}}`))
	if isError {
		t.Fatal(want)
	}
	for _, in := range []string{
		`{"name": "SMA", "args": {"close": [1, 3, 5, 9], "period": 2}}`,
		`{"name": "sma", "args": {"Values": ["1", "3", "5", "9"], "period": "2"}}`,
		`{"name": "sma", "args": {"values": "1, 3, 5, 9", "length": 2.0}}`,
		`{"name": "sma", "args": {"values": "[1, 3, 5, 9]", "time_period": 2}}`,
		`{"name": "sma", "args": "{\"values\": [1, 3, 5, 9], \"period\": 2}"}`,
		`{"name": "sma", "values": [1, 3, 5, 9], "period": 2}`,
		`{"indicator": "sma", "params": {"prices": [1, 3, 5, 9], "window": 2}}`,
		`{"name": "sma(2)", "args": {"values": [1, 3, 5, 9]}}`,
		`{"name": "sma(close, 2)", "args": {"close": [1, 3, 5, 9]}}`,
		`{"name": "sma(period=2)", "args": {"values": [1, 3, 5, 9]}}`,
	} {
		if got, _ := call(json.RawMessage(in)); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
	// One value instead of a list, and arguments without a value.
	if got, isError := call(json.RawMessage(`{"name": "sma", "args": {"values": 7, "period": null}}`)); isError {
		t.Error(got)
	}
	// Text arguments by position.
	a, _ := call(json.RawMessage(`{"name": "ma(2, EMA)", "args": {"values": [1, 3, 5, 9]}}`))
	b, isError := call(json.RawMessage(`{"name": "ma", "args": {"values": [1, 3, 5, 9], "period": 2, "ma_type": "ema"}}`))
	if a != b || isError {
		t.Errorf("got %s, want %s", a, b)
	}
}

func TestErrorsSayWhatIsExpected(t *testing.T) {
	call := connect(t)
	for in, want := range map[string]string{
		`{"name": "rsi", "args": {"values": [1, 2], "peroid": 5}}`: `rsi has no argument "peroid", did you mean "period"? It takes values and period`,
		`{"name": "rsi", "args": {"values": [1, 2], "colour": 5}}`: `rsi has no argument "colour". It takes values and period`,
		`{"name": "rsi"}`:                         `rsi needs values, a list of numbers`,
		`{"name": "atr", "args": {"close": [1]}}`: `atr needs high and low, lists of numbers`,
		`{"name": "atr", "args": {"high": [1, 2], "low": [1], "close": [1, 2]}}`: `high has 2 values and low has 1, they must have the same length`,
		`{"name": "rsi", "args": {"values": [1, "x"]}}`:                          `values[1] is "x", it must be a number`,
		`{"name": "rsi", "args": {"values": [1, "12abc"]}}`:                      `values[1] is "12abc", it must be a number`,
		`{"name": "rsi", "args": {"values": [1, null, 2], "period": 1}}`:         `values[1] is null, only the start of a series can be`,
		`{"name": "rsi", "args": {"values": [1], "period": 0}}`:                  `period is 0, it must be a whole number, 1 or more`,
		`{"name": "rsi", "args": {"values": [1], "period": 2.5}}`:                `period is 2.5, it must be a whole number, 1 or more`,
		`{"name": "rsi", "args": {"values": [1], "close": [1]}}`:                 `values is given twice, as "close" and "values"`,
		`{"name": "rsi(5)", "args": {"values": [1], "period": 5}}`:               `period is given twice in "rsi(5)"`,
		`{"name": "rsi(5, 6)", "args": {"values": [1]}}`:                         `rsi doesn't take "6" in "rsi(5, 6)"`,
		`{"name": "rsi(5", "args": {"values": [1]}}`:                             `"rsi(5" has no closing parenthesis`,
		`{"name": "ma", "args": {"values": [1], "matype": "foo"}}`:               `unknown moving average "foo", use SMA, EMA, WMA, DEMA, TEMA, TRIMA, KAMA or T3`,
		`{"name": "supertrnd"}`:                                                  `unknown indicator "supertrnd"; did you mean: supertrend`,
		`{"name": 5}`:                                                            `name must be one indicator, like "rsi"`,
		`{"name": "rsi", "args": [1, 2]}`:                                        `args must be an object like {"values": [1, 2, 3], "period": 14}`,
	} {
		got, isError := call(json.RawMessage(in))
		if !isError || got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
}
