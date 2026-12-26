// Package indicator registers a single MCP tool, "indicator", that
// dispatches to any of the technical-analysis functions registered in
// internal/tools/indicators/talib. The catalog covers the full TA-Lib
// surface plus a community set drawn from Pandas TA, sdcoffey/techan,
// cinar/indicator, Ta-Lib-Rust, and Yatala.
//
// Collapsing many narrow tools into one dispatcher keeps the model's tool
// list small (which is the main driver of selection accuracy and token
// overhead). The catalog of supported indicators is discoverable via
// {"name": "help"} and enumerated in this tool's description.
package indicator

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/tamcp/internal/search"
	"github.com/rangertaha/tamcp/internal/tools"
	"github.com/rangertaha/tamcp/internal/tools/indicators/talib"
)

const Name = "indicator"

type plugin struct{}

func (p *plugin) Name() string { return Name }

// inputSchema is what clients see. The handler accepts more than this, see
// parseInput.
var inputSchema = json.RawMessage(`{
	"type": "object",
	"properties": {
		"name": {"type": "string", "description": "indicator name (TA-Lib convention, lower-cased). Pass 'help' to list the catalog or 'help:<name>' for a single indicator's schema."},
		"args": {"type": "object", "description": "indicator-specific arguments. Shape depends on 'name'; call with name='help:<name>' to see the schema."}
	},
	"required": ["name"]
}`)

var outputSchema = json.RawMessage(`{
	"type": "object",
	"properties": {"result": {}, "summary": {"type": "string"}},
	"required": ["result", "summary"]
}`)

type output struct {
	Result  any    `json:"result"`
	Summary string `json:"summary"`
}

func (p *plugin) Attach(ctx *tools.Context) error {
	ctx.Server.AddTool(&mcp.Tool{
		Name:         Name,
		Description:  buildDescription(),
		InputSchema:  inputSchema,
		OutputSchema: outputSchema,
	}, handle)
	return nil
}

// parseInput reads the name and arguments of a call. Arguments can be in
// "args", also written as JSON text, or next to the name.
func parseInput(raw json.RawMessage) (name string, args map[string]any, err error) {
	in := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return "", nil, fmt.Errorf("the arguments must be an object like {\"name\": \"rsi\", \"args\": {\"values\": [1, 2, 3]}}")
		}
	}
	args = map[string]any{}
	for key, v := range in {
		switch key {
		case "name", "indicator":
			s, ok := v.(string)
			if !ok || name != "" {
				return "", nil, fmt.Errorf("name must be one indicator, like \"rsi\"")
			}
			name = s
		case "args", "arguments", "params":
			if s, ok := v.(string); ok {
				if v = nil; strings.TrimSpace(s) != "" && json.Unmarshal([]byte(s), &v) != nil {
					return "", nil, fmt.Errorf("%s must be an object like {\"values\": [1, 2, 3], \"period\": 14}", key)
				}
			}
			m, ok := v.(map[string]any)
			if !ok && v != nil {
				return "", nil, fmt.Errorf("%s must be an object like {\"values\": [1, 2, 3], \"period\": 14}", key)
			}
			for k, x := range m {
				if _, dup := args[k]; dup {
					return "", nil, fmt.Errorf("%s is given twice", k)
				}
				args[k] = x
			}
		default:
			if _, dup := args[key]; dup {
				return "", nil, fmt.Errorf("%s is given twice", key)
			}
			args[key] = v
		}
	}
	return name, args, nil
}

func handle(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	call, args, err := parseInput(req.Params.Arguments)
	if err != nil {
		return errResult(err.Error())
	}
	name := strings.ToLower(strings.TrimSpace(call))
	if name == "" || name == "help" {
		return helpCatalog()
	}
	if strings.HasPrefix(name, "help:") {
		return helpOne(strings.TrimPrefix(name, "help:"))
	}

	name, args, err = talib.ParseCall(name, args)
	if err != nil {
		return errResult(err.Error())
	}
	entry := talib.Lookup(name)
	if entry == nil {
		hints := talib.SuggestClose(name, 8)
		var msg string
		if len(hints) == 0 {
			msg = fmt.Sprintf("unknown indicator %q; call indicator with name=\"help\" to list supported indicators", name)
		} else {
			msg = fmt.Sprintf("unknown indicator %q; did you mean: %s", name, strings.Join(hints, ", "))
		}
		return errResult(msg)
	}

	out, summary, err := entry.Run(args)
	if err != nil {
		return errResult(err.Error())
	}
	return reply(output{Result: out, Summary: summary})
}

type catalogEntry struct {
	Name        string        `json:"name"`
	Group       string        `json:"group,omitempty"`
	Description string        `json:"description"`
	Params      []talib.Param `json:"params,omitempty"`
}

func helpCatalog() (*mcp.CallToolResult, error) {
	all := talib.Catalog()
	cat := make([]catalogEntry, len(all))
	for i, e := range all {
		cat[i] = catalogEntry{Name: e.Name, Group: e.Group, Description: e.Description}
	}
	summary := fmt.Sprintf("%d indicators available — call indicator with name=\"help:<name>\" for the argument schema.", len(cat))
	return reply(output{
		Result:  map[string]any{"count": len(cat), "indicators": cat},
		Summary: summary,
	})
}

func helpOne(name string) (*mcp.CallToolResult, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	entry := talib.Lookup(name)
	if entry == nil {
		if found := find(name); len(found) > 0 {
			return reply(output{Result: found, Summary: `use {"name": "help:<name>"} for the arguments of one`})
		}
		hints := talib.SuggestClose(name, 8)
		if len(hints) == 0 {
			return errResult(fmt.Sprintf("unknown indicator %q; use name=\"help\" to list them", name))
		}
		return errResult(fmt.Sprintf("unknown indicator %q; did you mean: %s", name, strings.Join(hints, ", ")))
	}
	return reply(output{
		Result: catalogEntry{
			Name:        entry.Name,
			Group:       entry.Group,
			Description: entry.Description,
			Params:      entry.Params,
		},
		Summary: fmt.Sprintf("%s: %s", entry.Name, entry.Description),
	})
}

// find returns the indicators that fit some words, like "moving average".
func find(words string) []catalogEntry {
	all := talib.Catalog()
	titles, texts := make([]string, len(all)), make([]string, len(all))
	for i, e := range all {
		titles[i], texts[i] = e.Name, e.Group+" "+e.Description
	}
	var out []catalogEntry
	for _, i := range search.Find(words, titles, texts) {
		out = append(out, catalogEntry{Name: all[i].Name, Group: all[i].Group, Description: all[i].Description})
	}
	return out
}

func buildDescription() string {
	var b strings.Builder
	b.WriteString("Dispatch to any TA-Lib technical indicator. ")
	b.WriteString("Call with {\"name\": \"<indicator>\", \"args\": {...}}. ")
	b.WriteString("Use {\"name\": \"help\"} for the catalog, {\"name\": \"help:<indicator>\"} for a schema, or words like {\"name\": \"help:moving average\"} to search. ")
	b.WriteString("A null in the output means there isn't enough data yet at that bar.\n\n")
	b.WriteString("Indicators by group:\n")

	groups := map[string][]string{}
	for _, e := range talib.Catalog() {
		g := e.Group
		if g == "" {
			g = "other"
		}
		groups[g] = append(groups[g], e.Name)
	}
	order := make([]string, 0, len(groups))
	for g := range groups {
		order = append(order, g)
	}
	sort.Strings(order)
	for _, g := range order {
		names := groups[g]
		sort.Strings(names)
		b.WriteString("  - ")
		b.WriteString(g)
		b.WriteString(": ")
		b.WriteString(strings.Join(names, ", "))
		b.WriteString("\n")
	}
	return b.String()
}

func reply(o output) (*mcp.CallToolResult, error) {
	b, err := json.Marshal(o)
	if err != nil {
		return nil, err
	}
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: string(b)}},
		StructuredContent: json.RawMessage(b),
	}, nil
}

func errResult(msg string) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
		IsError: true,
	}, nil
}

func init() { tools.Register(&plugin{}) }
