package indicator

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/tamcp/internal/tools"
	_ "github.com/rangertaha/tamcp/internal/tools/indicators/all"
)

// The output of one call, nulls included, is the input of the next.
func TestChainedIndicators(t *testing.T) {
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
	defer client.Close()

	sma := func(values []any) []any {
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "indicator", Arguments: map[string]any{
			"name": "sma", "args": map[string]any{"values": values, "period": 2},
		}})
		if err != nil {
			t.Fatal(err)
		}
		body := res.Content[0].(*mcp.TextContent).Text
		if res.IsError {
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
