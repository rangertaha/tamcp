package plots

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/tamcp/internal/tools"
)

func call(t *testing.T, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	open := false
	p := &plugin{cfg: Config{OutputDir: t.TempDir(), AutoOpen: &open}}
	server := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	if err := p.Attach(&tools.Context{Server: server}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

// Indicators return null for the first bars.
func TestPlotsAcceptNulls(t *testing.T) {
	y := []any{nil, nil, 3, 4.5, 4, 6, 5}
	series := map[string]any{"series": []any{map[string]any{"name": "sma", "y": y}}}
	for name, args := range map[string]map[string]any{
		"plot_line":      series,
		"plot_scatter":   series,
		"plot_terminal":  series,
		"plot_histogram": {"values": y},
	} {
		if res := call(t, name, args); res.IsError {
			t.Errorf("%s: %s", name, text(res))
		}
	}
}

func TestPlotsWithoutValues(t *testing.T) {
	y := []any{nil, nil}
	series := map[string]any{"series": []any{map[string]any{"name": "sma", "y": y}}}
	for name, args := range map[string]map[string]any{
		"plot_line":      series,
		"plot_terminal":  series,
		"plot_histogram": {"values": y},
	} {
		if res := call(t, name, args); !res.IsError {
			t.Errorf("%s: no error for a series of nulls", name)
		}
	}
}

func TestXKeepsItsPlace(t *testing.T) {
	one, two := 1.0, 2.0
	got := toXYs(Series{Y: []*float64{nil, &one, &two}})
	if len(got) != 2 || got[0].X != 1 || got[1].X != 2 {
		t.Errorf("got %v, want x = 1 and 2", got)
	}
}

func TestCSVErrorsSayWhatIsExpected(t *testing.T) {
	const file = "../../../examples/prices.csv"
	for want, args := range map[string]map[string]any{
		"can't read none.csv: no such file or directory":                                    {"path": "none.csv", "column": "close"},
		file + ` has no column "price", it has timestamp, sym, open, close, high, low, vol`: {"path": file, "column": "price"},
		file + " has no rows for NOPE":                                                      {"path": file, "column": "close", "symbol": "NOPE"},
	} {
		if res := call(t, "plot_csv_histogram", args); !res.IsError || text(res) != want {
			t.Errorf("got %q, want %q", text(res), want)
		}
	}
}

func TestFilenameStaysInOutputDir(t *testing.T) {
	for _, name := range []string{"../x.png", "a/x.png", "/tmp/x.png", `..\x.png`} {
		res := call(t, "plot_histogram", map[string]any{"values": []any{1, 2, 3}, "filename": name})
		if !res.IsError || !strings.Contains(text(res), "has a folder") {
			t.Errorf("%s: %s", name, text(res))
		}
	}
	if res := call(t, "plot_histogram", map[string]any{"values": []any{1, 2, 3}, "filename": "x"}); res.IsError {
		t.Error(text(res))
	}
}
