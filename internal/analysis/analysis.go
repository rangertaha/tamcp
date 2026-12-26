// Package analysis has the functions of the "analysis" tool: statistics, time
// series, matrices, calculus, probability, 3D geometry, machine learning and
// text. They take plain numbers, arrays and text.
//
// A function returns nil when there is no answer, like the inverse of a
// singular matrix.
package analysis

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rangertaha/tamcp/internal/search"
)

// Kind is the type of an argument.
type Kind int

const (
	Number Kind = iota
	Vector
	Matrix
	Text
	Formula
	Formulas
	Times
)

func (k Kind) String() string {
	return [...]string{"number", "number[]", "number[][]", "text", "formula", "formula[]", "time[]"}[k]
}

// Param is an argument. Without a default it is required.
type Param struct {
	Name    string
	Kind    Kind
	Default *float64
}

// Function is one of the catalog.
type Function struct {
	Name      string
	Group     string
	Signature string
	Doc       string
	Params    []Param
	run       func(a args) any
}

// args are the arguments in the order of Params, already of the right type.
type args []any

func (a args) num(i int) float64     { return a[i].(float64) }
func (a args) vec(i int) []float64   { return a[i].([]float64) }
func (a args) mat(i int) [][]float64 { return a[i].([][]float64) }
func (a args) text(i int) string     { return a[i].(string) }
func (a args) expr(i int) *expr      { return a[i].(*expr) }
func (a args) exprs(i int) []*expr   { return a[i].([]*expr) }
func (a args) times(i int) []int64   { return a[i].([]int64) }

// noTime is a missing time.
const noTime = math.MinInt64

var catalog []*Function

func add(group string, list ...*Function) {
	for _, f := range list {
		f.Group = group
	}
	catalog = append(catalog, list...)
}

// f describes a function by its signature: x is a number, x[] an array, x[][]
// a list of rows, "x text", "x formula" and "x formula[]" are text, time[] are
// times, and x=1 has a default.
func f(signature, doc string, run func(a args) any) *Function {
	name, list, _ := strings.Cut(strings.TrimSuffix(signature, ")"), "(")
	fn := &Function{Name: name, Signature: signature, Doc: doc, run: run}
	for _, p := range strings.Split(list, ", ") {
		name, kind, _ := strings.Cut(p, " ")
		param := Param{Name: name}
		switch {
		case kind == "text":
			param.Kind = Text
		case kind == "formula":
			param.Kind = Formula
		case kind == "formula[]":
			param.Kind = Formulas
		case p == "time[]":
			param.Name, param.Kind = "time", Times
		case strings.HasSuffix(p, "[][]"):
			param.Name, param.Kind = strings.TrimSuffix(p, "[][]"), Matrix
		case strings.HasSuffix(p, "[]"):
			param.Name, param.Kind = strings.TrimSuffix(p, "[]"), Vector
		}
		if n, d, ok := strings.Cut(name, "="); ok {
			v, err := strconv.ParseFloat(d, 64)
			if err != nil {
				panic("analysis: wrong default in " + signature)
			}
			param.Name, param.Default = n, &v
		}
		fn.Params = append(fn.Params, param)
	}
	return fn
}

// Catalog returns all functions, by group.
func Catalog() []*Function { return slices.Clone(catalog) }

// Lookup returns the function with a name, or nil.
func Lookup(name string) *Function {
	for _, f := range catalog {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// topics are other words people use for a group.
var topics = map[string]string{
	"matrix":                 "linear algebra portfolio factor regression equation decomposition",
	"probability":            "distribution density quantile chance random",
	"calculus":               "derivative slope integral area root optimize differential equation vector field",
	"descriptive statistics": "distribution summary risk robust missing average",
	"3d":                     "geometry point plane surface angle rotation",
	"time series":            "gap fill rate counter duration",
	"vector":                 "linear algebra similarity length",
	"text":                   "language nlp news words similarity readability",
	"statistical test":       "significance significant hypothesis p-value compare difference chance",
	"metric":                 "evaluate error model score classification regression",
	"calculus of samples":    "derivative slope integral area curve fit trend regression",
	"neural network":         "activation layer",
	"machine learning":       "cluster group forecast predict scale normalize",
	"option pricing":         "black scholes greeks call put derivative volatility",
}

// Search returns the functions that fit the words of a text best, by their
// name, group, description and topic.
func Search(text string) []*Function {
	titles, texts := make([]string, len(catalog)), make([]string, len(catalog))
	for i, f := range catalog {
		titles[i] = f.Name + " " + f.Group + " " + f.Doc
		texts[i] = topics[f.Group]
	}
	var out []*Function
	for _, i := range search.Find(text, titles, texts) {
		out = append(out, catalog[i])
	}
	return out
}

// Call runs a function. The result has null for NaN and infinity.
func (f *Function) Call(in map[string]any) (result any, err error) {
	defer func() {
		if r := recover(); r != nil { // from gonum, on input it doesn't take
			result, err = nil, fmt.Errorf("%s failed on these arguments: %v", f.Name, r)
		}
	}()
	for name := range in {
		if !slices.ContainsFunc(f.Params, func(p Param) bool { return p.Name == name }) {
			return nil, fmt.Errorf("%s has no argument %q, use %s", f.Name, name, f.Signature)
		}
	}
	a := make(args, len(f.Params))
	x, t := -1, -1 // lengths
	for i, p := range f.Params {
		v, ok := in[p.Name]
		if !ok || v == nil {
			if p.Default == nil {
				return nil, fmt.Errorf("%s needs %s, use %s", f.Name, p.Name, f.Signature)
			}
			a[i] = *p.Default
			continue
		}
		if a[i], err = convert(v, p.Kind); err != nil {
			return nil, fmt.Errorf("%s: %s %w", f.Name, p.Name, err)
		}
		switch v := a[i].(type) {
		case []float64:
			x = len(v)
		case []int64:
			t = len(v)
		}
	}
	if x >= 0 && t >= 0 && x != t {
		return nil, fmt.Errorf("%s: x has %d values and time has %d", f.Name, x, t)
	}
	return clean(f.run(a)), nil
}

func convert(v any, k Kind) (any, error) {
	// arrays are sometimes sent as JSON text
	if s, ok := v.(string); ok && k != Text && k != Formula && strings.HasPrefix(strings.TrimSpace(s), "[") {
		var l []any
		if json.Unmarshal([]byte(s), &l) == nil {
			v = l
		}
	}
	switch k {
	case Number:
		n, ok := number(v)
		if !ok || math.IsNaN(n) {
			return nil, fmt.Errorf("must be a number")
		}
		return n, nil
	case Vector:
		return numbers(v)
	case Matrix:
		l, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("must be a list of rows like [[1, 2], [3, 4]]")
		}
		m := make([][]float64, len(l))
		for i, r := range l {
			var err error
			if m[i], err = numbers(r); err != nil {
				return nil, fmt.Errorf("must be a list of rows like [[1, 2], [3, 4]]")
			}
		}
		return m, nil
	case Text:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("must be text")
		}
		return s, nil
	case Formula:
		return formula(v)
	case Formulas:
		l, ok := v.([]any)
		if !ok || len(l) == 0 {
			return nil, fmt.Errorf("must be a list of formulas like [\"x*y\", \"x^2\"]")
		}
		out := make([]*expr, len(l))
		for i, x := range l {
			var err error
			if out[i], err = formula(x); err != nil {
				return nil, err
			}
		}
		return out, nil
	default:
		l, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("must be a list of times")
		}
		out := make([]int64, len(l))
		for i, x := range l {
			var ok bool
			if out[i], ok = instant(x); !ok {
				return nil, fmt.Errorf("has %v, use seconds since 1970 or text like 2026-01-31T09:30:00Z", x)
			}
		}
		return out, nil
	}
}

func formula(v any) (*expr, error) {
	switch v := v.(type) {
	case string:
		return parse(v)
	case float64: // a limit like 0
		return &expr{op: opNumber, value: v}, nil
	}
	return nil, fmt.Errorf("must be a formula like \"x^2 + 1\"")
}

func number(v any) (float64, bool) {
	switch v := v.(type) {
	case nil:
		return math.NaN(), true
	case float64:
		return v, true
	case int:
		return float64(v), true
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return n, err == nil
	}
	return 0, false
}

func numbers(v any) ([]float64, error) {
	if v, ok := v.([]float64); ok {
		return v, nil
	}
	l, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("must be an array of numbers like [1, 2, 3]")
	}
	out := make([]float64, len(l))
	for i, x := range l {
		if out[i], ok = number(x); !ok {
			return nil, fmt.Errorf("must be an array of numbers, it has %v", x)
		}
	}
	return out, nil
}

// instant reads a time as nanoseconds since 1970.
func instant(v any) (int64, bool) {
	switch v := v.(type) {
	case nil:
		return noTime, true
	case float64:
		s, frac := math.Modf(v)
		if math.Abs(s) > 9e9 { // the range of nanoseconds, milliseconds are beyond it
			return 0, false
		}
		return int64(s)*1e9 + int64(math.Round(frac*1e9)), true
	case string:
		for _, l := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
			if t, err := time.Parse(l, strings.TrimSpace(v)); err == nil {
				return t.UnixNano(), true
			}
		}
	}
	return 0, false
}

// clean replaces values that JSON doesn't have.
func clean(v any) any {
	switch v := v.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil
		}
	case []float64:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = clean(x)
		}
		return out
	case [][]float64:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = clean(x)
		}
		return out
	case map[string]any:
		for k, x := range v {
			v[k] = clean(x)
		}
	}
	return v
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

func allFinite(x []float64) bool {
	return !slices.ContainsFunc(x, func(v float64) bool { return !finite(v) })
}

// between is false for NaN.
func between(x, lo, hi float64) bool { return x >= lo && x <= hi }

func sum(x []float64) (s float64) {
	for _, v := range x {
		s += v
	}
	return s
}

func mean(x []float64) float64 { return sum(x) / float64(len(x)) }

func each(x []float64, f func(float64) float64) []float64 {
	out := make([]float64, len(x))
	for i, v := range x {
		out[i] = f(v)
	}
	return out
}

func flag(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
