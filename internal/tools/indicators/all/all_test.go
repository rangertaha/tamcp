package all

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"testing"

	"github.com/rangertaha/tamcp/internal/tools/indicators/talib"
)

// bars returns n bars of every series e takes.
func bars(e *talib.Entry, n int) map[string]any {
	in := map[string]any{}
	for _, k := range []string{"open", "high", "low", "close", "volume", "values", "a", "b", "periods"} {
		if !slices.ContainsFunc(e.Params, func(p talib.Param) bool { return p.Name == k }) {
			continue
		}
		x := make([]float64, n)
		for i := range x {
			t := float64(i)
			x[i] = 100 + 6*math.Sin(t*0.11) + 3*math.Cos(t*0.37)
			switch k {
			case "high":
				x[i] += 1.5
			case "low":
				x[i] -= 1.5
			case "open", "b":
				x[i] += math.Sin(t)
			case "volume":
				x[i] *= 1000
			case "periods":
				x[i] = float64(5 + i%10)
			}
		}
		in[k] = x
	}
	return in
}

// Every indicator has to return something that can be sent as JSON, and must
// not panic, whatever the series length and numeric arguments are.
func TestEveryIndicatorRuns(t *testing.T) {
	for _, e := range talib.Catalog() {
		t.Run(e.Name, func(t *testing.T) {
			t.Parallel()
			for _, n := range []int{0, 1, 3, 120} {
				for _, p := range []any{nil, 1, -3, 500} {
					run(t, e, n, p)
				}
			}
		})
	}
}

func run(t *testing.T, e *talib.Entry, n int, param any) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%d bars, params %v: panic: %v\n%s", n, param, r, debug.Stack())
		}
	}()
	if param == 500 && (e.Name == "hmm" || e.Name == "lstm") {
		param = 3 // model size, 500 takes minutes to train
	}
	args, invalid := bars(e, n), false
	for _, p := range e.Params {
		if p.Type == "number[]" || p.Type == "string" || param == nil || p.Name == "epochs" || p.Name == "max_iter" {
			continue
		}
		args[p.Name] = param
		invalid = invalid || p.Type == "int" && param == -3
	}
	out, _, err := e.Run(args)
	if invalid != (err != nil) && e.Name != "lstm" { // lstm fails when training diverges
		t.Errorf("%d bars, params %v: error %v", n, param, err)
	}
	if err != nil {
		return
	}
	if _, err := json.Marshal(out); err != nil {
		t.Errorf("%d bars, params %v: %v", n, param, err)
	}
}

// Null means there isn't enough data yet, so it can only come before the first
// value. Cutting the series short must not change that either: the last bar of
// a short series is the same as that bar in the full one.
func TestNullsOnlyBeforeFirstValue(t *testing.T) {
	skip := []string{
		"fcb", "fractal", "ichimoku", // look at later bars
		"acos", "asin", // no answer for prices above 1
		"bsts", "garch", "hmm", "lstm", // fitted to the whole series
	}
	const n = 150
	for _, e := range talib.Catalog() {
		if slices.Contains(skip, e.Name) {
			continue
		}
		t.Run(e.Name, func(t *testing.T) {
			t.Parallel()
			for _, p := range []any{nil, 2, 3, 6} {
				full := outputs(t, e, n, p)
				for name, s := range full {
					i := slices.IndexFunc(s, func(v any) bool { return v != nil })
					if i < 0 {
						continue
					}
					if j := slices.Index(s[i:], nil); j >= 0 {
						t.Errorf("params %v: %s is null at %d, after the first value at %d", p, name, i+j, i)
					}
				}
				for k := 1; k < n; k++ {
					for name, s := range outputs(t, e, k, p) {
						got, want := s[k-1], full[name][k-1]
						if (got == nil) != (want == nil) {
							t.Fatalf("params %v: %s with %d bars ends in %v, want %v", p, name, k, got, want)
						}
						if got != nil && math.Abs(got.(float64)-want.(float64)) > 1e-6 {
							t.Fatalf("params %v: %s with %d bars ends in %v, want %v", p, name, k, got, want)
						}
					}
				}
			}
		})
	}
}

// outputs runs e and returns its series, with nil for null.
func outputs(t *testing.T, e *talib.Entry, n int, param any) map[string][]any {
	t.Helper()
	args := bars(e, n)
	for _, p := range e.Params {
		if param != nil && p.Type == "int" {
			args[p.Name] = param
		}
	}
	out, _, err := e.Run(args)
	if err != nil {
		t.Fatal(err)
	}
	series := map[string][]any{}
	for name, v := range out.(map[string]any) {
		switch s := v.(type) {
		case []any:
			series[name] = s
		case []float64:
			for _, f := range s {
				series[name] = append(series[name], f)
			}
		default:
			t.Fatalf("%s is %T", name, v)
		}
	}
	return series
}

// An argument that isn't in Params is refused, so every argument an indicator
// reads has to be there.
func TestParamsListEveryArgument(t *testing.T) {
	files, err := filepath.Glob("../*/tool.go")
	if err != nil || len(files) < 300 {
		t.Fatalf("found %d indicators, %v", len(files), err)
	}
	nameRE := regexp.MustCompile(`RegisterEntry\(&talib\.Entry\{\s*Name:\s*"(\w+)"`)
	argRE := regexp.MustCompile(`talib\.Arg\w+\(\w+, "(\w+)"`)
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		name := nameRE.FindSubmatch(src)
		if name == nil {
			t.Errorf("no indicator in %s", file)
			continue
		}
		e := talib.Lookup(string(name[1]))
		if len(e.Params) == 0 {
			t.Errorf("%s has no Params", e.Name)
		}
		for _, arg := range argRE.FindAllSubmatch(src, -1) {
			if !slices.ContainsFunc(e.Params, func(p talib.Param) bool { return p.Name == string(arg[1]) }) {
				t.Errorf("%s reads %q, which isn't in its Params", e.Name, arg[1])
			}
		}
	}
}
