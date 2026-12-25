//go:build e2e

package e2e

import (
	"encoding/json"
	"flag"
	"math"
	"os"
	"slices"
	"strconv"
	"testing"
)

var update = flag.Bool("update", false, "write testdata/tamcp.json again")

type param struct {
	Name     string
	Type     string
	Required bool
}

type entry struct {
	Name        string
	Group       string
	Description string
	Params      []param
}

// known is testdata/talib.json, the values TA-Lib has for the same prices.
type known struct {
	Symbol     string
	Bars       int
	Indicators map[string]struct {
		Args   map[string]any
		Series map[string]struct {
			First int
			At    map[string]float64
		}
	}
}

func readKnown(t *testing.T) known {
	t.Helper()
	b, err := os.ReadFile("testdata/talib.json")
	if err != nil {
		t.Fatal(err)
	}
	var k known
	if err := json.Unmarshal(b, &k); err != nil {
		t.Fatal(err)
	}
	return k
}

// bars are the first n bars of a symbol, by argument name.
func (s *server) bars(t *testing.T, symbol string, n int) map[string][]float64 {
	t.Helper()
	var csv struct{ Series map[string][]float64 }
	s.ok(t, "csv_bars", map[string]any{"symbol": symbol}, &csv)
	in := map[string][]float64{"volume": csv.Series["vol"][:n], "periods": make([]float64, n)}
	for _, k := range []string{"open", "high", "low", "close"} {
		in[k] = csv.Series[k][:n]
	}
	in["values"], in["a"], in["b"] = in["close"], in["high"], in["low"]
	for i := range in["periods"] {
		in["periods"][i] = float64(5 + i%10)
	}
	return in
}

func (s *server) help(t *testing.T, name string) entry {
	t.Helper()
	var out struct{ Result entry }
	s.ok(t, "indicator", map[string]any{"name": "help:" + name}, &out)
	return out.Result
}

// run calls an indicator with the bars and other arguments it takes.
func (s *server) run(t *testing.T, e entry, in map[string][]float64, extra map[string]any, result any) {
	t.Helper()
	args := map[string]any{}
	for _, p := range e.Params {
		if v, ok := in[p.Name]; ok {
			args[p.Name] = v
		}
	}
	for k, v := range extra {
		args[k] = v
	}
	out := struct{ Result any }{result}
	s.ok(t, "indicator", map[string]any{"name": e.Name, "args": args}, &out)
}

func TestIndicatorsMatchTALib(t *testing.T) {
	t.Parallel()
	k := readKnown(t)
	s := start(t, prices())
	in := s.bars(t, k.Symbol, k.Bars)
	for name, want := range k.Indicators {
		t.Run(name, func(t *testing.T) {
			in := in
			if name == "acos" || name == "asin" { // only defined up to 1
				in = map[string][]float64{"values": slices.Clone(in["close"])}
				for i := range in["values"] {
					in["values"][i] /= 1000
				}
			}
			var got map[string][]*float64
			s.run(t, s.help(t, name), in, want.Args, &got)
			for key, w := range want.Series {
				series, ok := got[key]
				if !ok || len(series) != k.Bars {
					t.Errorf("%s has %d values, want %d", key, len(series), k.Bars)
					continue
				}
				if first := slices.IndexFunc(series, func(v *float64) bool { return v != nil }); first < 0 || first > w.First {
					t.Errorf("%s starts at %d, want %d or before", key, first, w.First)
				}
				for at, v := range w.At {
					i, _ := strconv.Atoi(at)
					if series[i] == nil {
						t.Errorf("%s is null at %d, want %v", key, i, v)
					} else if math.Abs(*series[i]-v) > 1e-6*max(1, math.Abs(v)) {
						t.Errorf("%s is %v at %d, want %v", key, *series[i], i, v)
					}
				}
			}
		})
	}
}

// Every indicator has to run with its defaults, and give the values of
// testdata/tamcp.json. It has the ones that TA-Lib doesn't have a value for.
// Write it again with: go test -tags e2e ./e2e -run EveryIndicator -update
func TestEveryIndicator(t *testing.T) {
	t.Parallel()
	const file = "testdata/tamcp.json"
	k := readKnown(t)
	s := start(t, prices())
	in := s.bars(t, k.Symbol, k.Bars)

	var list struct{ Result struct{ Indicators []entry } }
	s.ok(t, "indicator", map[string]any{"name": "help"}, &list)
	if len(list.Result.Indicators) < 330 {
		t.Fatalf("help lists %d indicators, want 330 or more", len(list.Result.Indicators))
	}
	got := map[string]any{}
	for _, e := range list.Result.Indicators {
		if _, ok := k.Indicators[e.Name]; ok {
			continue
		}
		e := s.help(t, e.Name)
		if e.Description == "" || e.Group == "" {
			t.Errorf("%s has no description or group", e.Name)
		}
		var result any
		s.run(t, e, in, nil, &result)
		got[e.Name] = last(result)
	}
	if *update {
		b, err := json.MarshalIndent(got, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	compare(t, "", got, want)
}

// last keeps the length and the last value of every list.
func last(v any) any {
	switch v := v.(type) {
	case []any:
		if len(v) == 0 {
			return "0 values"
		}
		return map[string]any{"count": float64(len(v)), "last": last(v[len(v)-1])}
	case map[string]any:
		for k := range v {
			v[k] = last(v[k])
		}
	}
	return v
}

func compare(t *testing.T, at string, got, want any) {
	t.Helper()
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			t.Errorf("%s is %v, want %v", at, got, want)
			return
		}
		for k := range w {
			compare(t, at+"."+k, g[k], w[k])
		}
		for k := range g {
			if _, ok := w[k]; !ok {
				t.Errorf("%s.%s isn't in tamcp.json", at, k)
			}
		}
	case float64:
		if g, ok := got.(float64); !ok || math.Abs(g-w) > 1e-6*max(1, math.Abs(w)) {
			t.Errorf("%s is %v, want %v", at, got, want)
		}
	default:
		if got != want {
			t.Errorf("%s is %v, want %v", at, got, want)
		}
	}
}
