// Package ner registers the "ner" tool, which finds names, amounts and dates
// in text.
//
// HCL config:
//
//	tool "ner" {
//	  enabled = true
//	}
package ner

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	entities "github.com/rangertaha/tamcp/internal/ner"
	"github.com/rangertaha/tamcp/internal/tools"
)

const Name = "ner"

type plugin struct{}

func (p *plugin) Name() string { return Name }

func (p *plugin) Attach(ctx *tools.Context) error {
	mcp.AddTool(ctx.Server, &mcp.Tool{
		Name: Name,
		Description: "Find people, organizations, locations, tickers, amounts of money, percentages and dates in English text. " +
			"Uses rules and lists of known names, so it can miss or mislabel an unusual name.",
	}, handle)
	return nil
}

type input struct {
	Text string `json:"text" jsonschema:"text to extract entities from"`
}

type output struct {
	Count    int               `json:"count"`
	Entities []entities.Entity `json:"entities" jsonschema:"in the order they appear, start and end count characters"`
}

func handle(_ context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, output, error) {
	if strings.TrimSpace(in.Text) == "" {
		return nil, output{}, fmt.Errorf("text is empty")
	}
	found := entities.Find(in.Text)
	o := output{Count: len(found), Entities: found}
	b, err := json.Marshal(o)
	if err != nil {
		return nil, output{}, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, o, nil
}

func init() { tools.Register(&plugin{}) }
