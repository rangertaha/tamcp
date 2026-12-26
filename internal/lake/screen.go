package lake

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// expr is a parsed condition or value. A value that isn't known is NaN, and a
// comparison with it is false.
type expr struct {
	bool bool
	eval func(value func(string) float64) float64
}

type parser struct {
	text    string
	at      int
	columns []string
	calls   map[string]*call
	depth   int
}

func truth(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// parseExpr reads "rsi(close, 14) < 30 AND close > 5". Calls are added to
// calls by their text.
func parseExpr(text string, columns []string, calls map[string]*call) (expr, error) {
	p := &parser{text: text, columns: columns, calls: calls}
	e, err := p.or()
	if err == nil && p.peek() != "" {
		err = fmt.Errorf("can't read %q in %q", p.text[p.at:], text)
	}
	return e, err
}

func (p *parser) space() {
	for p.at < len(p.text) && strings.ContainsRune(" \t\r\n", rune(p.text[p.at])) {
		p.at++
	}
}

func letter(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func digit(c byte) bool  { return c >= '0' && c <= '9' }

// peek returns the next token without taking it.
func (p *parser) peek() string {
	p.space()
	s := p.text[p.at:]
	if s == "" {
		return ""
	}
	for _, op := range []string{"<=", ">=", "<>", "!=", "=="} {
		if strings.HasPrefix(s, op) {
			return op
		}
	}
	n := 1
	if letter(s[0]) {
		for n < len(s) && (letter(s[n]) || digit(s[n])) {
			n++
		}
	} else if digit(s[0]) || s[0] == '.' {
		for n < len(s) && (digit(s[n]) || s[n] == '.' || s[n] == '_' || s[n] == 'e' || s[n] == 'E' ||
			(s[n] == '-' || s[n] == '+') && (s[n-1] == 'e' || s[n-1] == 'E')) {
			n++
		}
	}
	return s[:n]
}

func (p *parser) take(words ...string) string {
	t := p.peek()
	for _, w := range words {
		if t != "" && strings.EqualFold(t, w) {
			p.at += len(t)
			return w
		}
	}
	return ""
}

func (p *parser) want(e expr, isBool bool) error {
	if e.bool == isBool {
		return nil
	}
	if isBool {
		return fmt.Errorf("%q isn't a condition, write one like rsi(close, 14) < 30", p.text)
	}
	return fmt.Errorf("%q compares or computes with a condition", p.text)
}

func (p *parser) binary(next func() (expr, error), isBool bool, ops map[string]func(a, b float64) float64) (expr, error) {
	words := sortedKeys(ops)
	a, err := next()
	for err == nil {
		op := p.take(words...)
		if op == "" {
			return a, nil
		}
		var b expr
		if b, err = next(); err != nil {
			break
		}
		if err = errors.Join(p.want(a, isBool), p.want(b, isBool)); err != nil {
			break
		}
		x, y, f := a.eval, b.eval, ops[op]
		a.eval = func(v func(string) float64) float64 { return f(x(v), y(v)) }
	}
	return expr{}, err
}

func (p *parser) or() (expr, error) {
	return p.binary(p.and, true, map[string]func(a, b float64) float64{"OR": func(a, b float64) float64 { return truth(a == 1 || b == 1) }})
}

func (p *parser) and() (expr, error) {
	return p.binary(p.not, true, map[string]func(a, b float64) float64{"AND": func(a, b float64) float64 { return truth(a == 1 && b == 1) }})
}

func (p *parser) not() (expr, error) {
	if p.take("NOT") == "" {
		return p.compare()
	}
	if p.depth++; p.depth > 100 {
		return expr{}, errors.New("the condition is too deep")
	}
	a, err := p.not()
	p.depth--
	if err != nil {
		return a, err
	}
	x := a.eval
	return expr{true, func(v func(string) float64) float64 { return truth(x(v) == 0) }}, p.want(a, true)
}

func (p *parser) compare() (expr, error) {
	a, err := p.sum()
	if err != nil {
		return a, err
	}
	op := p.take("<=", ">=", "<>", "!=", "==", "<", ">", "=")
	if op == "" {
		return a, nil
	}
	b, err := p.sum()
	if err != nil {
		return b, err
	}
	x, y := a.eval, b.eval
	return expr{true, func(v func(string) float64) float64 {
		a, b := x(v), y(v)
		if math.IsNaN(a) || math.IsNaN(b) {
			return math.NaN() // not true, and its NOT isn't either
		}
		switch op {
		case "<":
			return truth(a < b)
		case ">":
			return truth(a > b)
		case "<=":
			return truth(a <= b)
		case ">=":
			return truth(a >= b)
		case "=", "==":
			return truth(a == b)
		}
		return truth(a != b)
	}}, errors.Join(p.want(a, false), p.want(b, false))
}

func (p *parser) sum() (expr, error) {
	return p.binary(p.product, false, map[string]func(a, b float64) float64{
		"+": func(a, b float64) float64 { return a + b }, "-": func(a, b float64) float64 { return a - b },
	})
}

func (p *parser) product() (expr, error) {
	return p.binary(p.value, false, map[string]func(a, b float64) float64{
		"*": func(a, b float64) float64 { return a * b },
		"/": func(a, b float64) float64 {
			if b == 0 {
				return math.NaN()
			}
			return a / b
		},
	})
}

func (p *parser) value() (expr, error) {
	if p.depth++; p.depth > 100 {
		return expr{}, errors.New("the condition is too deep")
	}
	defer func() { p.depth-- }()
	if p.take("-") != "" {
		a, err := p.value()
		if err != nil {
			return a, err
		}
		x := a.eval
		return expr{false, func(v func(string) float64) float64 { return -x(v) }}, p.want(a, false)
	}
	if p.take("(") != "" {
		a, err := p.or()
		if err == nil && p.take(")") == "" {
			err = fmt.Errorf("a parenthesis isn't closed in %q", p.text)
		}
		return a, err
	}
	t := p.peek()
	if t == "" {
		return expr{}, fmt.Errorf("%q isn't complete", p.text)
	}
	if digit(t[0]) || t[0] == '.' {
		f, err := strconv.ParseFloat(strings.ReplaceAll(t, "_", ""), 64)
		if err != nil {
			return expr{}, fmt.Errorf("%q isn't a number", t)
		}
		p.at += len(t)
		return expr{false, func(func(string) float64) float64 { return f }}, nil
	}
	if !letter(t[0]) {
		return expr{}, fmt.Errorf("can't read %q in %q", p.text[p.at:], p.text)
	}
	start := p.at
	p.at += len(t)
	if p.peek() != "(" {
		name := strings.ToLower(t)
		if !slices.Contains(p.columns, name) {
			return expr{}, fmt.Errorf("there is no column %q, use %s or an indicator like rsi(close, 14)", t, strings.Join(p.columns, ", "))
		}
		return expr{false, func(v func(string) float64) float64 { return v(name) }}, nil
	}
	end := strings.IndexByte(p.text[p.at:], ')')
	if end < 0 {
		return expr{}, fmt.Errorf("a parenthesis isn't closed in %q", p.text)
	}
	p.at += end + 1
	if p.at < len(p.text)-1 && p.text[p.at] == '.' && letter(p.text[p.at+1]) { // .signal
		p.at++
		p.at += len(p.peek())
	}
	text := strings.Join(strings.Fields(p.text[start:p.at]), " ")
	if p.calls[text] == nil {
		c, err := parseCall(text, p.columns)
		if err != nil {
			return expr{}, err
		}
		s, err := c.run(func(string) []float64 { return probe })
		if err != nil {
			return expr{}, err
		}
		if len(s) > 1 {
			var o []string
			for _, x := range s {
				o = append(o, x.name)
			}
			return expr{}, fmt.Errorf("%s has more than one output, choose one of %s", text, strings.Join(o, ", "))
		}
		p.calls[text] = c
	}
	return expr{false, func(v func(string) float64) float64 { return v(text) }}, nil
}

// ScreenRequest asks for the tickers that meet every condition on a day.
type ScreenRequest struct {
	Table      string
	Day        string
	Conditions []string
	Sort       string
	Descending bool
	MinPrice   float64
	MinVolume  float64
	Limit      int
}

// tradingDay is the day asked for, or the last one, and the one before it.
func (e *Engine) tradingDay(table, day string) (string, string, error) {
	if err := e.Check(table); err != nil {
		return "", "", err
	}
	days := e.lake.Days(table)
	if len(days) == 0 {
		return "", "", errors.New(e.Coverage(table))
	}
	if day == "" {
		day = days[len(days)-1]
	}
	i, ok := slices.BinarySearch(days, day)
	if !ok {
		msg := fmt.Sprintf("%s has no data for %s, it isn't a trading day or wasn't downloaded", table, day)
		if i > 0 {
			msg += ", the last day before it is " + days[i-1]
		}
		return "", "", errors.New(msg)
	}
	if i == 0 {
		return day, "", nil
	}
	return day, days[i-1], nil
}

// Screen finds the tickers that meet every condition. It also returns the day
// it looked at.
func (e *Engine) Screen(ctx context.Context, r ScreenRequest) (Result, string, []string, error) {
	fail := func(err error) (Result, string, []string, error) { return Result{}, "", nil, err }
	ctx, cancel := context.WithTimeout(ctx, 5*e.opts.Timeout)
	defer cancel()
	cols, err := e.numbers(ctx, r.Table)
	if err != nil {
		return fail(err)
	}
	if strings.Contains(r.Table, "minute") || strings.Contains(r.Table, "second") {
		return fail(errors.New("a screen needs a daily table, like stocks_day"))
	}
	if len(r.Conditions) == 0 || len(r.Conditions) > 20 {
		return fail(errors.New("give 1 to 20 conditions, like rsi(close, 14) < 30"))
	}
	day, _, err := e.tradingDay(r.Table, r.Day)
	if err != nil {
		return fail(err)
	}
	calls := map[string]*call{}
	var conds []expr
	for _, c := range r.Conditions {
		x, err := parseExpr(c, cols, calls)
		if err != nil {
			return fail(err)
		}
		if !x.bool {
			return fail(fmt.Errorf("%q isn't a condition, write one like rsi(close, 14) < 30", c))
		}
		conds = append(conds, x)
	}
	var sort expr
	if r.Sort != "" {
		if sort, err = parseExpr(r.Sort, cols, calls); err != nil {
			return fail(err)
		}
		if sort.bool {
			return fail(errors.New("sort must be a value, like rsi(close, 14)"))
		}
	}
	list := make([]*call, 0, len(calls))
	for _, c := range calls {
		list = append(list, c)
	}
	history := longestHistory(list, near)
	hasVolume := slices.Contains(cols, "volume")
	pass := "date = DATE " + quote(day) + " AND close >= " + fmt.Sprintf("%g", r.MinPrice)
	if hasVolume {
		pass += " AND volume >= " + fmt.Sprintf("%g", r.MinVolume)
	}
	first := day
	if history < 0 {
		first = e.lake.Days(r.Table)[0]
	} else if history > 0 {
		first = addDays(day, -calendarDays(r.Table, history))
	}
	where := fmt.Sprintf("date BETWEEN DATE %s AND DATE %s AND ticker IN (SELECT ticker FROM %s WHERE %s)", quote(first), quote(day), ident(r.Table), pass)

	names := sortedKeys(calls)
	out := Result{Columns: []string{"ticker", "close"}, Rows: [][]any{}}
	if hasVolume {
		out.Columns = append(out.Columns, "volume")
	}
	out.Columns = append(out.Columns, names...)
	type hit struct {
		row []any
		key float64
	}
	var hits []hit
	err = e.each(ctx, r.Table, cols, where, func(b *bars) error {
		last := len(b.days) - 1
		if b.days[last] != day {
			return nil
		}
		got := map[string]float64{}
		for text, c := range calls {
			got[text] = math.NaN()
			// too few bars is an error for some indicators, here it is no value
			if s, err := c.run(b.col); err == nil {
				got[text] = s[0].values[last]
			}
		}
		value := func(name string) float64 {
			if v, ok := got[name]; ok {
				return v
			}
			return b.cols[name][last]
		}
		for _, c := range conds {
			if c.eval(value) != 1 {
				return nil
			}
		}
		h := hit{row: []any{b.ticker}}
		for _, c := range out.Columns[1:] {
			h.row = append(h.row, plain(value(c), false))
		}
		if sort.eval != nil {
			h.key = sort.eval(value)
		}
		hits = append(hits, h)
		return nil
	})
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = errors.New("the screen took too long, raise min_volume or use shorter periods")
	}
	if err != nil {
		return fail(err)
	}
	slices.SortStableFunc(hits, func(a, b hit) int {
		switch {
		case a.key == b.key || math.IsNaN(a.key) && math.IsNaN(b.key):
			return 0
		case math.IsNaN(b.key):
			return -1
		case math.IsNaN(a.key):
			return 1
		case (a.key < b.key) != r.Descending:
			return -1
		}
		return 1
	})
	for _, h := range hits[:min(len(hits), r.Limit)] {
		out.Rows = append(out.Rows, h.row)
	}
	out.RowCount, out.Truncated = len(out.Rows), len(hits) > r.Limit
	var notes []string
	if all := e.lake.Days(r.Table); history > 0 && all[0] > first {
		notes = append(notes, fmt.Sprintf("%s, indicators with long periods may have no value or be less exact", e.Coverage(r.Table)))
	}
	return out, day, notes, nil
}
