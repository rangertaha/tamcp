// Package prompts registers the MCP prompts tamcp exposes. Prompts are
// reusable instruction templates that orchestrate the indicator dispatcher
// and providers into common analytic workflows.
package prompts

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Attach registers every prompt with the MCP server.
func Attach(s *mcp.Server) {
	s.AddPrompt(&mcp.Prompt{
		Name:        "analyze_series",
		Description: "Run a battery of trend, momentum, and volatility indicators on a closing-price series and summarize the result.",
		Arguments: []*mcp.PromptArgument{
			{Name: "symbol", Description: "Ticker label for the series", Required: true},
		},
	}, handleAnalyzeSeries)

	s.AddPrompt(&mcp.Prompt{
		Name:        "detect_patterns",
		Description: "Scan an OHLC series for the canonical TA-Lib candlestick patterns and report which bars triggered which patterns.",
		Arguments: []*mcp.PromptArgument{
			{Name: "symbol", Description: "Ticker label", Required: true},
		},
	}, handleDetectPatterns)

	s.AddPrompt(&mcp.Prompt{
		Name:        "trend_summary",
		Description: "Produce a tight trend summary using SMA(20), SMA(50), RSI(14), MACD, and BBANDS(20, 2, 2) on a close series.",
		Arguments: []*mcp.PromptArgument{
			{Name: "symbol", Description: "Ticker label", Required: true},
		},
	}, handleTrendSummary)

	s.AddPrompt(&mcp.Prompt{
		Name:        "analyze_question",
		Description: "Answer a question with data and statistics, and say how sure the answer is.",
		Arguments: []*mcp.PromptArgument{
			{Name: "question", Description: "like: do small stocks fall more on Mondays?", Required: true},
		},
	}, handleAnalyzeQuestion)

	s.AddPrompt(&mcp.Prompt{
		Name:        "build_model",
		Description: "Train a model, test it on data it has not seen, and compare it with a simple guess.",
		Arguments: []*mcp.PromptArgument{
			{Name: "goal", Description: "what to predict, like: the size of the move of SPY tomorrow", Required: true},
		},
	}, handleBuildModel)
}

// ── analyze_series ────────────────────────────────────────────

func handleAnalyzeSeries(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	sym := required(req.Params.Arguments, "symbol")
	if sym == "" {
		return nil, fmt.Errorf("symbol is required")
	}
	text := fmt.Sprintf(`You are a technical analyst. Produce a concise analytic brief for %[1]s.

You have access to the "indicator" MCP tool, which dispatches to all indicators, the TA-Lib functions among them.
Call indicator with {"name": "help"} first if you need to see what's available.

Steps:
1. Obtain the close-price series (the user has it; ask if needed).
2. Compute these via indicator:
   - sma (period=20), sma (period=50)
   - ema (period=12), ema (period=26)
   - rsi (period=14)
   - macd (fast_period=12, slow_period=26, signal_period=9)
   - bbands (period=20, nbdevup=2, nbdevdn=2)
   - atr if HLC is available (period=14)
3. Summarize in 6–10 bullets:
   - Trend (SMA20 vs SMA50; EMA crossover state)
   - Momentum (RSI zone; MACD histogram direction)
   - Volatility (BBANDS width; ATR if available)
   - One bullish thesis and one bearish thesis in a single sentence each.

Cite the last observed value for each indicator. Numbers to 2–4 decimals.`,
		strings.ToUpper(sym))

	return promptResult(fmt.Sprintf("Analytic brief for %s", strings.ToUpper(sym)), text), nil
}

// ── detect_patterns ───────────────────────────────────────────

func handleDetectPatterns(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	sym := required(req.Params.Arguments, "symbol")
	if sym == "" {
		return nil, fmt.Errorf("symbol is required")
	}
	text := fmt.Sprintf(`Scan the most recent OHLC bars for %[1]s and report any candlestick patterns that fired.

Use the "indicator" MCP tool to call each pattern. Start with the high-signal set:

  cdldoji, cdlhammer, cdlhangingman, cdlinvertedhammer, cdlshootingstar,
  cdlengulfing, cdlharami, cdlharamicross, cdlmorningstar, cdleveningstar,
  cdl3whitesoldiers, cdl3blackcrows, cdlpiercing, cdldarkcloudcover,
  cdlmarubozu, cdlspinningtop

For each pattern, report any bar where the value is non-zero. Output convention:
  +100 = bullish signal, -100 = bearish signal.

Group findings by bar index (most recent first). For each fired pattern, give:
- the bar's date or index
- the pattern name
- bullish/bearish
- one sentence on what the formation typically implies.`, strings.ToUpper(sym))

	return promptResult(fmt.Sprintf("Pattern scan for %s", strings.ToUpper(sym)), text), nil
}

// ── trend_summary ─────────────────────────────────────────────

func handleTrendSummary(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	sym := required(req.Params.Arguments, "symbol")
	if sym == "" {
		return nil, fmt.Errorf("symbol is required")
	}
	text := fmt.Sprintf(`Produce a tight (3–5 sentence) trend summary for %[1]s.

Compute via the "indicator" tool:
  - sma (period=20), sma (period=50)
  - rsi (period=14)
  - macd (12, 26, 9)
  - bbands (period=20, nbdevup=2, nbdevdn=2)

Answer:
  1. Is price above/below SMA(20) and SMA(50)? Are SMAs aligned (uptrend), inverted (downtrend), or tangled?
  2. Is RSI overbought (>70), oversold (<30), or neutral?
  3. MACD histogram positive or negative; is it expanding or contracting?
  4. BBANDS width: tight (squeeze) or wide?
  5. One-line directional bias.

Quote the last value of each indicator with 2–4 decimals.`, strings.ToUpper(sym))

	return promptResult(fmt.Sprintf("Trend summary for %s", strings.ToUpper(sym)), text), nil
}

// ── analyze_question ──────────────────────────────────────────

func handleAnalyzeQuestion(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	question := required(req.Params.Arguments, "question")
	if question == "" {
		return nil, fmt.Errorf("question is required")
	}
	return promptResult("Answer a question with data", fmt.Sprintf(`Answer this question with data: %s

1. Say in one sentence what will be measured, and on which data. If the tool "list_datasets" is there, call it to see the tables and days. Otherwise use the data I gave you or a provider tool, or ask me for data.
2. Call "recipes" with a search for a similar task, and "analysis" with {"name": "help:<topic>"} for the function.
3. Get the data in steps and check each one: number of rows, missing values, and jumps of prices that are really splits.
4. If the answer could be chance, run a test (t_test, corr_test, mann_whitney, ljung_box) and give its p-value. If you tried several variants, say how many.
5. Give the answer first. Then the numbers, the period, the number of observations, the calls that lead to them, and what the data can't show.

Don't make up data. If something is missing, say what.`, question)), nil
}

// ── build_model ───────────────────────────────────────────────

func handleBuildModel(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	goal := required(req.Params.Arguments, "goal")
	if goal == "" {
		return nil, fmt.Errorf("goal is required")
	}
	return promptResult("Train and test a model", fmt.Sprintf(`Build a model for this goal: %s

1. Define the target and 3 to 10 features. The features can only use what is known at that time, the target only what comes after. Call "recipes" with {"search": "train a model"} for an example.
2. Get the rows in time order, at least 100 and better 250 or more. Look at each feature with the function describe of "analysis": missing values, constant columns, outliers.
3. Call "train_model" with a simple kind first (linear or logistic). Set gap to the number of rows the target looks ahead.
4. Train "boost" on the same arrays. Use neural only if boost is clearly better than the simple kind.
5. Compare test_metrics with a simple guess: r2 0, auc 0.5, or the accuracy of always giving the most common answer. A result that is too good, like r2 above 0.5 on returns, nearly always means that a feature sees the future. Look for it.
6. Report the test metrics and not the training metrics, the importance of each feature, the period, the number of kinds and settings you tried, and if the model is better than the simple guess. It is not financial advice.`, goal)), nil
}

// ── helpers ───────────────────────────────────────────────────

func required(args map[string]string, key string) string {
	v, ok := args[key]
	if !ok {
		return ""
	}
	return strings.TrimSpace(v)
}

func promptResult(desc, body string) *mcp.GetPromptResult {
	return &mcp.GetPromptResult{
		Description: desc,
		Messages: []*mcp.PromptMessage{
			{
				Role:    mcp.Role("user"),
				Content: &mcp.TextContent{Text: body},
			},
		},
	}
}
