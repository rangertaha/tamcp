// Package recipes has complete examples of the tools by task, as the tool
// "recipes" and the resource tamcp://recipes.
package recipes

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/tamcp/internal/search"
	"github.com/rangertaha/tamcp/internal/tools"
)

// Name of the plugin and its tool.
const Name = "recipes"

// URI of the resource.
const URI = "tamcp://recipes"

//go:embed recipes.md
var text string

type recipe struct {
	Title string `json:"title"`
	Text  string `json:"text,omitempty" jsonschema:"notes and the calls in markdown"`
}

// parse splits the file into its introduction and the recipes.
func parse() (intro string, list []recipe) {
	parts := strings.Split(text, "\n## ")
	for _, p := range parts[1:] {
		title, body, _ := strings.Cut(p, "\n")
		list = append(list, recipe{title, strings.TrimSpace(body)})
	}
	_, intro, _ = strings.Cut(parts[0], "\n")
	return strings.TrimSpace(intro), list
}

type input struct {
	Search string `json:"search,omitempty" jsonschema:"words of the task, like portfolio or compare two groups. Without it: the titles"`
}

type output struct {
	Recipes []recipe `json:"recipes"`
	Notes   string   `json:"notes"`
}

// most is the number of recipes in one answer.
const most = 3

func find(_ context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, output, error) {
	intro, all := parse()
	titles, texts := make([]string, len(all)), make([]string, len(all))
	for i, r := range all {
		titles[i], texts[i] = r.Title, r.Text
	}
	o := output{Recipes: []recipe{}, Notes: intro}
	if strings.TrimSpace(in.Search) != "" {
		found := search.Find(in.Search, titles, texts)
		for _, i := range found[:min(len(found), most)] {
			o.Recipes = append(o.Recipes, all[i])
		}
		if len(found) > 0 {
			return nil, o, nil
		}
		o.Notes = fmt.Sprintf("No recipe has the words %q, these are all the titles.", in.Search)
	}
	for _, t := range titles {
		o.Recipes = append(o.Recipes, recipe{Title: t})
	}
	return nil, o, nil
}

type plugin struct{}

func (p *plugin) Name() string { return Name }

func (p *plugin) Attach(ctx *tools.Context) error {
	local := false
	mcp.AddTool(ctx.Server, &mcp.Tool{
		Name: Name,
		Description: "Complete examples of these tools by task: risk, tests, correlation, pairs, portfolios, options, forecasts, signals, clusters, text, models. " +
			"Look here before combining tools for an analysis.",
		Annotations: &mcp.ToolAnnotations{Title: "Recipes", ReadOnlyHint: true, OpenWorldHint: &local},
	}, find)
	ctx.Server.AddResource(&mcp.Resource{
		Name:        Name,
		Title:       "Analysis recipes",
		Description: "Complete examples of the tools by task",
		URI:         URI,
		MIMEType:    "text/markdown",
	}, func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: URI, MIMEType: "text/markdown", Text: text}}}, nil
	})
	return nil
}

func init() { tools.Register(&plugin{}) }
