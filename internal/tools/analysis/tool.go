// Package analysis registers the "analysis" tool, which runs the functions of
// internal/analysis by name.
package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/tamcp/internal/analysis"
	"github.com/rangertaha/tamcp/internal/tools"
)

// Name of the plugin and its tool.
const Name = "analysis"

type plugin struct{}

func (p *plugin) Name() string { return Name }

var inputSchema = json.RawMessage(`{
	"type": "object",
	"properties": {
		"name": {"type": "string", "description": "function name, 'help' for all functions, or 'help:<name or words>' for the arguments"},
		"args": {"type": "object", "description": "arguments of the function by name, like {\"x\": [1, 2, 3]}"}
	},
	"required": ["name"]
}`)

var outputSchema = json.RawMessage(`{
	"type": "object",
	"properties": {"result": {}, "summary": {"type": "string"}},
	"required": ["result", "summary"]
}`)

func (p *plugin) Attach(ctx *tools.Context) error {
	ctx.Server.AddTool(&mcp.Tool{
		Name:         Name,
		Description:  description(),
		InputSchema:  inputSchema,
		OutputSchema: outputSchema,
		Annotations:  &mcp.ToolAnnotations{Title: "Analysis functions", ReadOnlyHint: true},
	}, handle)
	return nil
}

// groups returns the function names by group, in the order of the catalog.
func groups() (order []string, names map[string][]string) {
	names = map[string][]string{}
	for _, f := range analysis.Catalog() {
		if names[f.Group] == nil {
			order = append(order, f.Group)
		}
		names[f.Group] = append(names[f.Group], f.Name)
	}
	return order, names
}

func description() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Run one of %d functions on numbers, arrays, matrices, formulas or text. ", len(analysis.Catalog()))
	b.WriteString(`Call with {"name": "t_test", "args": {"x": [1.2, 0.8, 1.1], "mean": 1}}. `)
	b.WriteString(`Use {"name": "help:t_test"} for the arguments of a function, or a topic like {"name": "help:compare two groups"} to search. `)
	b.WriteString("The tool recipes has complete examples by task. ")
	b.WriteString("Formulas are text in x, y and z like \"x^2 * sin(y)\". A null in the result means there is no answer.\n\nFunctions by group:\n")
	order, names := groups()
	for _, g := range order {
		fmt.Fprintf(&b, "  - %s: %s\n", g, strings.Join(names[g], ", "))
	}
	return b.String()
}

// parse reads the name and arguments of a call. Arguments can be in "args",
// also as JSON text, or next to the name.
func parse(raw json.RawMessage) (string, map[string]any, error) {
	bad := fmt.Errorf(`use {"name": "vec_dot", "args": {"x": [1, 2], "y": [3, 4]}}`)
	in := map[string]any{}
	if len(raw) > 0 && json.Unmarshal(raw, &in) != nil {
		return "", nil, bad
	}
	name, ok := in["name"].(string)
	if !ok && in["name"] != nil {
		return "", nil, bad
	}
	delete(in, "name")
	list, ok := in["args"]
	if !ok {
		return name, in, nil
	}
	delete(in, "args")
	if s, ok := list.(string); ok && json.Unmarshal([]byte(s), &list) != nil {
		return "", nil, bad
	}
	args, ok := list.(map[string]any)
	if !ok && list != nil {
		return "", nil, bad
	}
	for k, v := range args {
		if _, twice := in[k]; twice {
			return "", nil, fmt.Errorf("%s is given twice", k)
		}
		in[k] = v
	}
	return name, in, nil
}

func handle(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	name, args, err := parse(req.Params.Arguments)
	if err != nil {
		return refuse(err)
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" || name == "help" {
		order, names := groups()
		return reply(map[string]any{"groups": names, "order": order}, fmt.Sprintf(`%d functions, use {"name": "help:<name or words>"} for the arguments`, len(analysis.Catalog())))
	}
	if words, ok := strings.CutPrefix(name, "help:"); ok {
		return help(strings.TrimSpace(words))
	}
	f := analysis.Lookup(name)
	if f == nil {
		return refuse(unknown(name))
	}
	v, err := f.Call(args)
	if err != nil {
		return refuse(err)
	}
	return reply(v, fmt.Sprintf("%s: %s", f.Signature, f.Doc))
}

type entry struct {
	Name      string `json:"name"`
	Group     string `json:"group"`
	Signature string `json:"signature"`
	Doc       string `json:"description"`
}

func help(words string) (*mcp.CallToolResult, error) {
	found := analysis.Search(words)
	if f := analysis.Lookup(words); f != nil {
		found = []*analysis.Function{f}
	}
	if len(found) == 0 {
		return refuse(unknown(words))
	}
	list := make([]entry, len(found))
	for i, f := range found {
		list[i] = entry{f.Name, f.Group, f.Signature, f.Doc}
	}
	return reply(list, "x is a number, x[] an array of numbers, x[][] a list of rows, x=1 has a default. time[] are seconds since 1970 or text like 2026-01-31T09:30:00Z")
}

func unknown(name string) error {
	var near []string
	for _, f := range analysis.Catalog() {
		if len(name) > 2 && (strings.Contains(f.Name, name) || strings.Contains(name, f.Name)) {
			near = append(near, f.Name)
		}
	}
	if len(near) == 0 {
		return fmt.Errorf(`there is no function %q, use {"name": "help"} to list them`, name)
	}
	return fmt.Errorf("there is no function %q, did you mean %s", name, strings.Join(near[:min(len(near), 8)], ", "))
}

func reply(result any, summary string) (*mcp.CallToolResult, error) {
	b, err := json.Marshal(map[string]any{"result": result, "summary": summary})
	if err != nil {
		return nil, err
	}
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: string(b)}},
		StructuredContent: json.RawMessage(b),
	}, nil
}

func refuse(err error) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}, IsError: true}, nil
}

func init() { tools.Register(&plugin{}) }
