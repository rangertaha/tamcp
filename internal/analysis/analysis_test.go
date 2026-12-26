package analysis

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

type call struct {
	Name string
	Args map[string]any
	Want any
}

func plain(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// close compares numbers up to rounding.
func close(got, want any) bool {
	switch w := want.(type) {
	case float64:
		g, ok := got.(float64)
		return ok && math.Abs(g-w) <= 1e-9*max(1, math.Abs(w))
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return false
		}
		for i := range w {
			if !close(g[i], w[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range w {
			if !close(g[k], v) {
				return false
			}
		}
		return true
	case string:
		g, _ := got.(string)
		a, err1 := time.Parse(time.RFC3339, g)
		b, err2 := time.Parse(time.RFC3339, strings.TrimSuffix(w, "Z")+"Z")
		return g == w || err1 == nil && err2 == nil && a.Equal(b)
	}
	return got == want
}

// turn gives the singular vectors the signs of the wanted ones, both signs are
// right. They are the columns or the rows.
func turn(got, want any, columns bool) {
	g, ok1 := got.([]any)
	w, ok2 := want.([]any)
	if !ok1 || !ok2 || len(g) != len(w) || len(g) == 0 {
		return
	}
	at := func(m []any, vector, i int) *any {
		if columns {
			vector, i = i, vector
		}
		return &m[vector].([]any)[i]
	}
	vectors, n := len(g), len(g[0].([]any))
	if columns {
		vectors, n = n, vectors
	}
	for v := range vectors {
		s := 0.0
		for i := range n {
			s += (*at(g, v, i)).(float64) * (*at(w, v, i)).(float64)
		}
		for i := range n {
			if x := at(g, v, i); s < 0 {
				*x = -(*x).(float64)
			}
		}
	}
}

func reference(t *testing.T) []call {
	t.Helper()
	b, err := os.ReadFile("testdata/reference.json")
	if err != nil {
		t.Fatal(err)
	}
	var calls []call
	if err := json.Unmarshal(b, &calls); err != nil {
		t.Fatal(err)
	}
	return calls
}

func TestReference(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range reference(t) {
		fn := Lookup(c.Name)
		if fn == nil {
			t.Errorf("there is no %s", c.Name)
			continue
		}
		seen[c.Name] = true
		got, err := fn.Call(c.Args)
		if err != nil {
			t.Errorf("%s(%v): %v", c.Name, c.Args, err)
			continue
		}
		g := plain(t, got)
		switch c.Name {
		case "svd_u":
			turn(g, c.Want, true)
		case "svd_vt":
			turn(g, c.Want, false)
		case "find_minimum", "find_maximum":
			// a search on values only knows x to about half the digits
			if x, ok := g.(float64); ok && math.Abs(x-c.Want.(float64)) < 1e-7 {
				continue
			}
		}
		if !close(g, c.Want) {
			t.Errorf("%s(%v)\n got %v\nwant %v", c.Name, c.Args, g, c.Want)
		}
	}
	for _, f := range Catalog() {
		if !seen[f.Name] {
			t.Errorf("%s isn't in reference.json", f.Name)
		}
	}
}

// Every function has to take empty, short and missing input without a crash.
func TestOddInput(t *testing.T) {
	values := map[Kind][]any{
		Number:   {0.0, -1.0, 2.5, 1e300, "Infinity"},
		Vector:   {[]any{}, []any{1.0}, []any{nil, nil, nil}, []any{1.0, 2.0, 3.0}, []any{0.0, 0.0}, []any{1e200, -1e200, 1e200}},
		Matrix:   {[]any{}, []any{[]any{}}, []any{[]any{1.0}}, []any{[]any{1.0, 2.0}, []any{3.0}}, []any{[]any{nil, 1.0}, []any{1.0, 1.0}}, []any{[]any{0.0, 0.0}, []any{0.0, 0.0}}},
		Text:     {"", " ", "a", "\u00e9\u2019\u4e16", "...!"},
		Formula:  {"x", "1/0", "ln(x)", "z", "x^-1"},
		Formulas: {[]any{"x"}, []any{"1/x", "y"}, []any{"x", "y", "z"}},
		Times:    {[]any{}, []any{1.0}, []any{nil, 1.0, "2026-01-01"}, []any{3.0, 2.0, 1.0}},
	}
	for _, f := range Catalog() {
		for i := range 30 {
			args, shape := map[string]any{}, i
			for _, p := range f.Params {
				if p.Default != nil && i%2 == 0 {
					continue
				}
				v := values[p.Kind]
				args[p.Name] = v[shape%len(v)]
				shape += 1 + i/6
			}
			got, err := f.Call(args)
			if err != nil && strings.Contains(err.Error(), "failed on") {
				t.Errorf("%s(%v): %v", f.Name, args, err)
			}
			if _, err := json.Marshal(got); err != nil {
				t.Errorf("%s(%v): %v", f.Name, args, err)
			}
		}
	}
}

func TestErrors(t *testing.T) {
	for _, c := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"t_test", map[string]any{}, "needs x"},
		{"t_test", map[string]any{"x": []any{1.0}, "mu": 1.0}, `no argument "mu"`},
		{"t_test", map[string]any{"x": []any{"a"}}, "array of numbers"},
		{"mat_det", map[string]any{"a": []any{1.0}}, "list of rows"},
		{"deriv", map[string]any{"f": "x +", "x": 1.0}, "ends too early"},
		{"deriv", map[string]any{"f": "(x", "x": 1.0}, `missing ")"`},
		{"deriv", map[string]any{"f": "x y", "x": 1.0}, "unexpected"},
		{"deriv", map[string]any{"f": "sinus(x)", "x": 1.0}, "unknown function"},
		{"deriv", map[string]any{"f": "w", "x": 1.0}, "unknown name"},
		{"deriv", map[string]any{"f": "1.2.3", "x": 1.0}, "not a number"},
		{"deriv", map[string]any{"f": strings.Repeat("(", 100) + "x", "x": 1.0}, "nested"},
		{"deriv", map[string]any{"f": strings.Repeat("x+", 600) + "x", "x": 1.0}, "longer than"},
		{"integral", map[string]any{"x": []any{1.0, 2.0}, "time": []any{1.0}}, "time has 1"},
		{"integral", map[string]any{"x": []any{1.0}, "time": []any{"yesterday"}}, "seconds since 1970"},
	} {
		if _, err := Lookup(c.name).Call(c.args); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s(%v): %v, want %q", c.name, c.args, err, c.want)
		}
	}
	if Lookup("nope") != nil || len(Search("")) != 0 || len(Search("correlation rank")) == 0 {
		t.Error("wrong search results")
	}
}

func TestMatDiagonalOfAnyShape(t *testing.T) {
	got, err := Lookup("mat_diagonal").Call(map[string]any{"a": []any{[]any{1.0, 2.0, 3.0}, []any{4.0, 7.0, 6.0}}})
	if err != nil || !close(plain(t, got), []any{1.0, 7.0}) {
		t.Errorf("got %v, %v", got, err)
	}
}
