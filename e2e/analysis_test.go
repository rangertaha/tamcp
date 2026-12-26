//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestAnalysis(t *testing.T) {
	t.Parallel()
	s := start(t, "")
	b, err := os.ReadFile(filepath.Join(root, "internal", "analysis", "testdata", "reference.json"))
	if err != nil {
		t.Fatal(err)
	}
	var calls []struct {
		Name string
		Args map[string]any
		Want any
	}
	if err := json.Unmarshal(b, &calls); err != nil {
		t.Fatal(err)
	}
	// the values have a unit test, here every function has to answer
	seen := map[string]bool{}
	for _, c := range calls {
		if seen[c.Name] {
			continue
		}
		seen[c.Name] = true
		var out struct {
			Result  any
			Summary string
		}
		s.ok(t, "analysis", map[string]any{"name": c.Name, "args": c.Args}, &out)
		if (out.Result == nil) != (c.Want == nil) || out.Summary == "" {
			t.Errorf("%s returns %v, want %v", c.Name, out.Result, c.Want)
		}
	}
	var help struct {
		Result struct{ Groups map[string][]string }
	}
	s.ok(t, "analysis", map[string]any{"name": "help"}, &help)
	n := 0
	for _, names := range help.Result.Groups {
		n += len(names)
	}
	if n != len(seen) {
		t.Errorf("help has %d functions, %d are tested", n, len(seen))
	}
	var found struct {
		Result []struct{ Name, Signature string }
	}
	s.ok(t, "analysis", map[string]any{"name": "help:t_test"}, &found)
	if len(found.Result) != 1 || found.Result[0].Signature != "t_test(x[], mean=0)" {
		t.Errorf("got %+v", found.Result)
	}
	s.ok(t, "analysis", map[string]any{"name": "help:rank correlation"}, &found)
	if !slices.ContainsFunc(found.Result, func(f struct{ Name, Signature string }) bool { return f.Name == "spearman" }) {
		t.Errorf("got %+v", found.Result)
	}
	// other ways to write the arguments
	for _, args := range []map[string]any{
		{"name": "VEC_DOT", "args": `{"x": [1, 2], "y": [3, 4]}`},
		{"name": "vec_dot", "x": []any{1, 2}, "y": "[3, 4]"},
	} {
		var out struct{ Result float64 }
		if s.ok(t, "analysis", args, &out); out.Result != 11 {
			t.Errorf("%v returns %v, want 11", args, out.Result)
		}
	}
	s.fails(t, "analysis", map[string]any{"name": "vec_dott"}, "did you mean vec_dot")
}

func TestSentiment(t *testing.T) {
	t.Parallel()
	s := start(t, "")
	for text, want := range map[string]string{
		"Profits surge to a record":               "positive",
		"The company didn't beat and shares fell": "negative",
		"The meeting is on Monday":                "neutral",
	} {
		var out struct {
			Label string
			Words []struct{ Word string }
		}
		s.ok(t, "sentiment", map[string]any{"text": text}, &out)
		if out.Label != want || (len(out.Words) == 0) != (want == "neutral") {
			t.Errorf("%q is %+v, want %s", text, out, want)
		}
	}
}

func TestNER(t *testing.T) {
	t.Parallel()
	s := start(t, "")
	var out struct {
		Count    int
		Entities []struct{ Text, Label string }
	}
	s.ok(t, "ner", map[string]any{"text": "Tim Cook said Apple ($AAPL) will spend $5 billion in Texas."}, &out)
	want := "[{Tim Cook PERSON} {Apple ORGANIZATION} {AAPL TICKER} {$5 billion MONEY} {Texas LOCATION}]"
	if got := fmt.Sprint(out.Entities); got != want || out.Count != 5 {
		t.Errorf("found %s", got)
	}
}
