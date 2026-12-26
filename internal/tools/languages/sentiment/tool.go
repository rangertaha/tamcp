// Package sentiment registers the "sentiment" tool, which scores the finance
// words of a text.
package sentiment

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/tamcp/internal/analysis"
	"github.com/rangertaha/tamcp/internal/tools"
)

// Name of the plugin and its tool.
const Name = "sentiment"

type plugin struct{}

func (p *plugin) Name() string { return Name }

func (p *plugin) Attach(ctx *tools.Context) error {
	local := false
	mcp.AddTool(ctx.Server, &mcp.Tool{
		Name: Name,
		Description: "Sentiment of an English text about finance, like a headline: positive, neutral or negative, with a score from -1 to 1 " +
			"and the words behind it. It uses a list of words with negation, it doesn't understand context.",
		Annotations: &mcp.ToolAnnotations{Title: "Sentiment", ReadOnlyHint: true, OpenWorldHint: &local},
	}, handle)
	return nil
}

type input struct {
	Text string `json:"text" jsonschema:"text to classify"`
}

type word struct {
	Word   string  `json:"word"`
	Weight float64 `json:"weight"`
}

type output struct {
	Label string  `json:"label"`
	Score float64 `json:"score"`
	Words []word  `json:"words"`
}

func handle(_ context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, output, error) {
	score, list := analysis.Sentiment(in.Text)
	out := output{Label: analysis.Label(score), Score: score, Words: []word{}}
	for _, w := range list {
		out.Words = append(out.Words, word{w.Text, w.Weight})
	}
	return nil, out, nil
}

func init() { tools.Register(&plugin{}) }
