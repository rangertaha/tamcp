package lake

import (
	"fmt"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/rangertaha/tamcp/internal/tools/indicators/talib"
)

// call is an indicator with the columns it reads.
type call struct {
	text   string // as it was written, for the names of the columns
	entry  *talib.Entry
	args   map[string]any
	inputs map[string]string // series argument -> column
	output string            // only this output, "" for all
}

var column = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// parseCall reads "rsi(close, 14)", "rsi(14)" or "macd(close).signal". The
// columns come first, in the order of the arguments.
func parseCall(text string, columns []string) (*call, error) {
	text = strings.TrimSpace(text)
	c := &call{text: text, args: map[string]any{}, inputs: map[string]string{}}
	head := text
	if i := strings.LastIndex(text, ")"); i >= 0 {
		if out, ok := strings.CutPrefix(strings.TrimSpace(text[i+1:]), "."); ok {
			c.output, head = strings.TrimSpace(out), text[:i+1]
		}
	}
	name, rest, isCall := strings.Cut(head, "(")
	name = strings.ToLower(strings.TrimSpace(name))
	if c.entry = talib.Lookup(name); c.entry == nil {
		msg := fmt.Sprintf("unknown indicator %q", name)
		if h := talib.SuggestClose(name, 5); len(h) > 0 {
			msg += ", did you mean " + strings.Join(h, ", ")
		}
		return nil, fmt.Errorf("%s", msg)
	}
	var series []string
	for _, p := range c.entry.Params {
		if p.Type == "number[]" {
			series = append(series, p.Name)
		}
	}
	var cols, others []string
	if isCall {
		rest, isCall = strings.CutSuffix(strings.TrimSpace(rest), ")")
		if !isCall {
			return nil, fmt.Errorf("%q has no closing parenthesis", text)
		}
		for _, a := range strings.Split(rest, ",") {
			a = strings.TrimSpace(a)
			key, val, named := strings.Cut(a, "=")
			key, val = strings.TrimSpace(key), strings.ToLower(strings.TrimSpace(val))
			if p := c.entry.Param(key); named && p != nil && p.Type == "number[]" {
				if !slices.Contains(columns, val) {
					return nil, fmt.Errorf("there is no column %q for %q", val, text)
				}
				c.inputs[p.Name] = val
				continue
			}
			if len(others) == 0 && slices.Contains(columns, strings.ToLower(a)) {
				cols = append(cols, strings.ToLower(a))
				continue
			}
			others = append(others, a)
		}
	}
	if len(cols) > len(series) {
		return nil, fmt.Errorf("%q reads %d columns, not %d", text, len(series), len(cols))
	}
	for i, s := range series {
		if c.inputs[s] != "" {
			continue
		}
		col := s
		if i < len(cols) {
			col = cols[i]
		} else if s == "values" {
			col = "close"
		}
		if !slices.Contains(columns, col) {
			return nil, fmt.Errorf("%s needs a column for %s, write it like %s(%s)", name, s, name, strings.Join(series, ", "))
		}
		c.inputs[s] = col
	}
	var err error
	if _, c.args, err = talib.ParseCall(name+"("+strings.Join(others, ", ")+")", c.args); err != nil {
		return nil, err
	}
	// find mistakes in the arguments before any data is read
	if _, err := c.run(func(string) []float64 { return probe }); err != nil {
		return nil, err
	}
	return c, nil
}

var probe = func() []float64 {
	out := make([]float64, 600)
	for i := range out {
		out[i] = 100 + 10*math.Sin(float64(i)/9) + float64(i%7)
	}
	return out
}()

// series is one output of an indicator, with NaN where there is no value.
type series struct {
	name   string
	values []float64
}

// run computes the outputs that have a value for every bar.
func (c *call) run(col func(string) []float64) ([]series, error) {
	args := make(map[string]any, len(c.args)+len(c.inputs))
	for k, v := range c.args {
		args[k] = v
	}
	n := 0
	for k, name := range c.inputs {
		v := col(name)
		n = len(v)
		args[k] = v
	}
	out, _, err := c.entry.Run(args)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.text, err)
	}
	m, _ := out.(map[string]any)
	var all []series
	var known []string
	for _, k := range sortedKeys(m) {
		var v []float64
		switch s := m[k].(type) {
		case []float64:
			v = s
		case []any:
			v = make([]float64, len(s))
			for i, x := range s {
				f, ok := x.(float64)
				if !ok {
					f = math.NaN()
				}
				v[i] = f
			}
		}
		if len(v) != n {
			continue
		}
		known = append(known, k)
		if c.output == "" || strings.EqualFold(c.output, k) {
			all = append(all, series{k, v})
		}
	}
	if len(known) == 0 {
		return nil, fmt.Errorf("%s doesn't give a value for every bar", c.entry.Name)
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("%s has no output %q, it has %s", c.entry.Name, c.output, strings.Join(known, ", "))
	}
	if len(known) == 1 || c.output != "" {
		all[0].name = c.text
		return all, nil
	}
	for i := range all {
		all[i].name = c.text + "." + all[i].name
	}
	return all, nil
}

// How exact a value has to be: exact for bars, close for a condition.
const (
	exact = 1e-9
	near  = 1e-4
)

// history measures how many bars before a day the indicator needs, so that its
// value is the one of the whole history, give or take tolerance. Averages like
// RSI need much more than their period. It is -1 for running totals like OBV,
// they need everything.
func (c *call) history(tolerance float64) int {
	longest := 1.0
	for _, p := range c.entry.Params {
		v, ok := c.args[p.Name]
		if !ok {
			v = p.Default
		}
		if p.Type == "number[]" || !strings.Contains(p.Name, "period") && !strings.Contains(p.Name, "length") {
			continue
		}
		if f, err := strconv.ParseFloat(fmt.Sprint(v), 64); err == nil {
			longest = max(longest, f)
		}
	}
	if longest > 2000 {
		return -1
	}
	n := max(4096, int(longest)*24)
	market := path(n)
	// several ends, so that one lucky bar doesn't decide
	ends := []int{n, n - 113, n - 226, n - 339, n - 452, n - 565}
	last := func(from, to int) []float64 {
		s, err := c.run(func(name string) []float64 {
			if v, ok := market[name]; ok {
				return v[from:to]
			}
			return market["close"][from:to]
		})
		if err != nil {
			return nil
		}
		out := make([]float64, len(s))
		for i := range s {
			out[i] = s[i].values[to-from-1]
		}
		return out
	}
	want := make([][]float64, len(ends))
	for i, e := range ends {
		want[i] = last(0, e)
	}
	same := func(tail int) bool {
		for i, e := range ends {
			got := last(e-tail, e)
			if got == nil || len(got) != len(want[i]) {
				return false
			}
			for k, w := range want[i] {
				if math.IsNaN(got[k]) != math.IsNaN(w) || math.Abs(got[k]-w) > tolerance*max(1, math.Abs(w)) {
					return false
				}
			}
		}
		return true
	}
	for tail := 16; tail < n/2; tail += tail / 2 {
		if same(tail) {
			return tail + tail/4
		}
	}
	return -1
}

// path is made up prices with a trend, cycles and noise.
func path(n int) map[string][]float64 {
	m := map[string][]float64{}
	for _, k := range []string{"open", "high", "low", "close", "volume"} {
		m[k] = make([]float64, n)
	}
	r := rand.New(rand.NewPCG(42, 1))
	noise := func() float64 { return r.Float64() - 0.5 }
	for i := range n {
		x := float64(i)
		c := 100 + x*0.005 + 8*math.Sin(x*0.037) + 2*math.Sin(x*0.37) + 2*noise()
		o := c + 2*noise()
		m["close"][i], m["open"][i] = c, o
		m["high"][i], m["low"][i] = max(c, o)+2*math.Abs(noise()), min(c, o)-2*math.Abs(noise())
		m["volume"][i] = 1e6 * (1 + noise())
	}
	return m
}

// longestHistory is what all of the calls need.
func longestHistory(calls []*call, tolerance float64) int {
	n := 0
	for _, c := range calls {
		h := c.history(tolerance)
		if h < 0 {
			return -1
		}
		n = max(n, h)
	}
	return n
}

// calendarDays is about how many days hold that many bars.
func calendarDays(table string, bars int) int {
	if strings.Contains(table, "minute") {
		bars = bars/60 + 1
	}
	return bars*3/2 + 10
}
