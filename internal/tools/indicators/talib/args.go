package talib

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// aliases are other names clients use for an argument. The first target the
// indicator has is used.
var aliases = map[string][]string{
	"close": {"values"}, "closes": {"close", "values"}, "c": {"close", "values"},
	"price": {"values", "close"}, "prices": {"values", "close"},
	"value": {"values"}, "series": {"values"}, "data": {"values"}, "input": {"values"}, "real": {"values"},
	"o": {"open"}, "opens": {"open"},
	"h": {"high"}, "highs": {"high"},
	"l": {"low"}, "lows": {"low"},
	"v": {"volume"}, "vol": {"volume"}, "volumes": {"volume"},
	"x": {"a", "values"}, "y": {"b"},
	"n": {"period"}, "len": {"period"}, "length": {"period"}, "window": {"period"},
	"lookback": {"period"}, "timeperiod": {"period"}, "periods": {"period"},
	"fast": {"fast_period"}, "slow": {"slow_period"}, "signal": {"signal_period"},
}

// plain makes names comparable: "Fast-Period" and "fastperiod" are the same.
func plain(name string) string {
	return strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.ToLower(name))
}

// Param returns the parameter a client means by name, or nil.
func (e *Entry) Param(name string) *Param {
	find := func(name string) *Param {
		i := slices.IndexFunc(e.Params, func(p Param) bool { return plain(p.Name) == plain(name) })
		if i < 0 {
			return nil
		}
		return &e.Params[i]
	}
	if p := find(name); p != nil {
		return p
	}
	for _, target := range aliases[plain(name)] {
		if p := find(target); p != nil {
			return p
		}
	}
	return nil
}

// cleanArgs returns args with the names and types e expects. Unknown, missing
// and invalid arguments are errors that say what is expected.
func (e *Entry) cleanArgs(args map[string]any) (map[string]any, error) {
	names := make([]string, len(e.Params))
	for i, p := range e.Params {
		names[i] = p.Name
	}

	out := make(map[string]any, len(args))
	from := map[string]string{}
	for _, name := range sortedKeys(args) {
		p := e.Param(name)
		if p == nil {
			hint := ""
			if near := closest(name, names); near != "" {
				hint = fmt.Sprintf(", did you mean %q?", near)
			}
			return nil, fmt.Errorf("%s has no argument %q%s It takes %s", e.Name, name, orDot(hint), list(names, "and"))
		}
		if other, dup := from[p.Name]; dup {
			return nil, fmt.Errorf("%s is given twice, as %q and %q", p.Name, other, name)
		}
		from[p.Name] = name
		if args[name] == nil {
			continue // null is the same as leaving it out
		}
		v, err := p.clean(args[name])
		if err != nil {
			return nil, err
		}
		out[p.Name] = v
	}

	var missing []string
	first, bars := "", 0
	for _, p := range e.Params {
		v, ok := out[p.Name]
		if !ok {
			if p.Required {
				missing = append(missing, p.Name)
			}
			continue
		}
		n := seriesLen(v)
		switch {
		case n < 0:
		case first == "":
			first, bars = p.Name, n
		case n != bars:
			return nil, fmt.Errorf("%s has %d values and %s has %d, they must have the same length", first, bars, p.Name, n)
		}
	}
	if len(missing) > 0 {
		what := "a list of numbers"
		if len(missing) > 1 {
			what = "lists of numbers"
		}
		return nil, fmt.Errorf("%s needs %s, %s", e.Name, list(missing, "and"), what)
	}
	return out, nil
}

// clean converts v to the type of p.
func (p *Param) clean(v any) (any, error) {
	switch p.Type {
	case "number[]":
		return p.cleanSeries(v)
	case "int":
		f, ok := number(v)
		if !ok || f != math.Trunc(f) || f < 1 || f > math.MaxInt32 {
			return nil, fmt.Errorf("%s is %s, it must be a whole number, 1 or more", p.Name, show(v))
		}
		return f, nil
	case "string":
		if s, ok := v.(string); ok {
			return s, nil
		}
		return nil, fmt.Errorf("%s is %s, it must be text", p.Name, show(v))
	}
	f, ok := number(v)
	if !ok {
		return nil, fmt.Errorf("%s is %s, it must be a number", p.Name, show(v))
	}
	return f, nil
}

// cleanSeries accepts a list, one number, or a list written as text.
func (p *Param) cleanSeries(v any) (any, error) {
	switch s := v.(type) {
	case []float64:
		return s, nil
	case string:
		var items []any
		if json.Unmarshal([]byte(s), &items) != nil {
			for _, item := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(", \t\r\n", r) }) {
				items = append(items, item)
			}
		}
		v = items
	case []any:
	default:
		v = []any{v}
	}
	items := v.([]any)
	out := make([]any, len(items))
	for i, item := range items {
		if item == nil {
			continue
		}
		f, ok := number(item)
		if !ok {
			return nil, fmt.Errorf("%s[%d] is %s, it must be a number", p.Name, i, show(item))
		}
		out[i] = f
	}
	return out, nil
}

// number reads a finite number, also when it is written as text.
func number(v any) (float64, bool) {
	f, err := toFloat(v)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// ParseCall reads an indicator written as a call, "rsi(14)" or
// "macd(12, slow_period=26)", and adds its arguments to args. A name without
// parentheses is returned as it is.
func ParseCall(call string, args map[string]any) (string, map[string]any, error) {
	name, rest, isCall := strings.Cut(call, "(")
	name = strings.TrimSpace(name)
	if !isCall {
		return name, args, nil
	}
	rest, closed := strings.CutSuffix(strings.TrimSpace(rest), ")")
	if !closed {
		return "", nil, fmt.Errorf("%q has no closing parenthesis", call)
	}
	e := Lookup(name)
	if e == nil {
		return name, args, nil
	}

	out := make(map[string]any, len(args))
	given := map[string]bool{}
	for k, v := range args {
		out[k] = v
		if p := e.Param(k); p != nil {
			given[p.Name] = true
		}
	}
	set := func(p *Param, v string) error {
		if given[p.Name] {
			return fmt.Errorf("%s is given twice in %q", p.Name, call)
		}
		given[p.Name] = true
		out[p.Name] = v
		return nil
	}
	pos := 0
	for _, arg := range strings.Split(rest, ",") {
		arg = strings.TrimSpace(arg)
		if arg == "" {
			continue
		}
		if i := strings.IndexAny(arg, "=:"); i > 0 {
			key := strings.TrimSpace(arg[:i])
			p := e.Param(key)
			if p == nil {
				p = &Param{Name: key} // reported as unknown by Run
			}
			if err := set(p, strings.TrimSpace(arg[i+1:])); err != nil {
				return "", nil, err
			}
			continue
		}
		_, isNumber := number(arg)
		if p := e.Param(arg); !isNumber && p != nil && p.Type == "number[]" {
			continue // the series itself, as in rsi(close, 14)
		}
		for pos < len(e.Params) && (e.Params[pos].Type == "number[]" || isNumber == (e.Params[pos].Type == "string")) {
			pos++
		}
		if pos == len(e.Params) {
			return "", nil, fmt.Errorf("%s doesn't take %q in %q", e.Name, arg, call)
		}
		if err := set(&e.Params[pos], arg); err != nil {
			return "", nil, err
		}
		pos++
	}
	return e.Name, out, nil
}

func seriesLen(v any) int {
	switch s := v.(type) {
	case []float64:
		return len(s)
	case []any:
		return len(s)
	}
	return -1
}

// show writes a value from the client for an error message.
func show(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	if r := []rune(string(b)); len(r) > 40 {
		return string(r[:40]) + "..."
	}
	return string(b)
}

func list(names []string, last string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	n := len(names) - 1
	return strings.Join(names[:n], ", ") + " " + last + " " + names[n]
}

func orDot(hint string) string {
	if hint == "" {
		return "."
	}
	return hint
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// closest returns the option with the fewest typos away from name, or "" when
// none is close.
func closest(name string, options []string) string {
	best, limit := "", max(1, len(name)/3)+1
	for _, o := range options {
		if d := distance(plain(name), plain(o)); d < limit {
			best, limit = o, d
		}
	}
	return best
}

// distance counts the letters to add, remove, change or swap to turn a into b.
func distance(a, b string) int {
	d := make([][]int, len(a)+1)
	for i := range d {
		d[i] = make([]int, len(b)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(a)][len(b)]
}

// parseNumber is strict, "12abc" is not a number.
func parseNumber(s string) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(s), 64)
}
