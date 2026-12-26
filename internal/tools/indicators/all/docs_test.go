package all

import (
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/rangertaha/tamcp/internal/tools/indicators/talib"
)

var update = flag.Bool("update", false, "write docs/indicators.md")

// escape is for text in a table of markdown.
var escape = strings.NewReplacer("|", `\|`, "*", `\*`, "<", "&lt;")

// fields lists the names of what an indicator returns, "" for one series.
func fields(t *testing.T, e *talib.Entry) string {
	out, _, err := e.Run(bars(e, 600))
	if err != nil {
		t.Fatalf("%s: %v", e.Name, err)
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s: %v", e.Name, err)
	}
	names := slices.Sorted(maps.Keys(m))
	if len(names) == 1 {
		return ""
	}
	return "`" + strings.Join(names, "`, `") + "`"
}

func signature(e *talib.Entry) string {
	var args []string
	for _, p := range e.Params {
		switch {
		case p.Type == "number[]" || p.Default == nil:
			args = append(args, p.Name)
		default:
			args = append(args, fmt.Sprintf("%s=%v", p.Name, p.Default))
		}
	}
	return e.Name + "(" + strings.Join(args, ", ") + ")"
}

func markdown(t *testing.T) string {
	groups := map[string][]*talib.Entry{}
	for _, e := range talib.Catalog() {
		groups[e.Group] = append(groups[e.Group], e)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Indicators\n\nAll %d indicators of the `indicator` tool, with their arguments and defaults. ", len(talib.Catalog()))
	b.WriteString("Arguments without a default are arrays.\n\nThis file is made by `make indicators-md`.\n\n")
	order := slices.Sorted(maps.Keys(groups))
	for _, g := range order {
		fmt.Fprintf(&b, "* [%s](#%s) (%d)\n", g, g, len(groups[g]))
	}
	for _, g := range order {
		fmt.Fprintf(&b, "\n## %s\n\n| Indicator | Description | Outputs |\n|---|---|---|\n", g)
		for _, e := range groups[g] {
			fmt.Fprintf(&b, "| `%s` | %s | %s |\n", signature(e), escape.Replace(e.Description), fields(t, e))
		}
	}
	return b.String()
}

// docs/indicators.md has to be the list of what is there.
func TestDocs(t *testing.T) {
	const path = "../../../../docs/indicators.md"
	want := markdown(t)
	if *update {
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Errorf("docs/indicators.md is not up to date, run make indicators-md (%v)", err)
	}
}

// The table of groups in the README has their size and examples of them.
func TestReadme(t *testing.T) {
	b, err := os.ReadFile("../../../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, text, _ := strings.Cut(string(b), "### indicator\n")
	text, _, _ = strings.Cut(text, "\n### ")
	groups := map[string]int{}
	for _, e := range talib.Catalog() {
		groups[e.Group]++
	}
	if !strings.Contains(text, fmt.Sprintf("All %d indicators", len(talib.Catalog()))) {
		t.Errorf("there are %d indicators", len(talib.Catalog()))
	}
	for g, n := range groups {
		_, row, ok := strings.Cut(text, fmt.Sprintf("\n| %s | %d | ", g, n))
		if !ok {
			t.Errorf("%s has %d indicators", g, n)
			continue
		}
		row, _, _ = strings.Cut(row, " |\n")
		for _, name := range strings.Split(row, ", ") {
			if e := talib.Lookup(strings.Trim(name, "`")); e == nil || e.Group != g {
				t.Errorf("%s is not in the group %s", name, g)
			}
		}
	}
}
