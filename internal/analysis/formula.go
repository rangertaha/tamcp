package analysis

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type op int

const (
	opNumber op = iota
	opVariable
	opCall
	opAdd
	opSub
	opMul
	opDiv
	opPow
)

// expr is a parsed formula. It can have x, y, z (or t, the same as x).
type expr struct {
	op          op
	value       float64
	variable    int    // 0 is x or t, 1 is y, 2 is z
	name        string // of a function
	left, right *expr
}

var functions = []string{"sin", "cos", "tan", "asin", "acos", "atan", "sinh", "cosh", "tanh", "exp", "ln", "log", "log10", "sqrt", "abs"}

type parser struct {
	s     []rune
	i     int
	depth int
}

func parse(s string) (*expr, error) {
	if len(s) > 1000 {
		return nil, fmt.Errorf("is longer than 1000 characters")
	}
	p := &parser{s: []rune(strings.ReplaceAll(s, "**", "^"))}
	e, err := p.sum()
	if err == nil && p.peek() != 0 {
		err = fmt.Errorf("unexpected %q", p.peek())
	}
	if err != nil {
		return nil, fmt.Errorf("can't be read, %q: %w", s, err)
	}
	return e, nil
}

// peek returns the next character that isn't a space, 0 at the end.
func (p *parser) peek() rune {
	for p.i < len(p.s) && unicode.IsSpace(p.s[p.i]) {
		p.i++
	}
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *parser) eat(c rune) bool {
	if p.peek() != c {
		return false
	}
	p.i++
	return true
}

func (p *parser) deeper() error {
	if p.depth++; p.depth > 60 {
		return fmt.Errorf("it is too deeply nested")
	}
	return nil
}

func (p *parser) sum() (*expr, error) {
	if err := p.deeper(); err != nil {
		return nil, err
	}
	defer func() { p.depth-- }()
	return p.chain(p.product, map[rune]op{'+': opAdd, '-': opSub})
}

func (p *parser) product() (*expr, error) {
	return p.chain(p.unary, map[rune]op{'*': opMul, '/': opDiv})
}

// chain reads operands with operators between them, from left to right.
func (p *parser) chain(next func() (*expr, error), ops map[rune]op) (*expr, error) {
	l, err := next()
	for err == nil {
		o, ok := ops[p.peek()]
		if !ok {
			return l, nil
		}
		p.i++
		var r *expr
		r, err = next()
		l = &expr{op: o, left: l, right: r}
	}
	return nil, err
}

func (p *parser) unary() (*expr, error) {
	negative := false
	for p.peek() == '-' || p.peek() == '+' {
		negative = negative != (p.s[p.i] == '-')
		p.i++
	}
	l, err := p.atom()
	if err != nil {
		return nil, err
	}
	if p.eat('^') {
		if err := p.deeper(); err != nil {
			return nil, err
		}
		r, err := p.unary() // from right to left, 2^3^2 is 2^9
		if err != nil {
			return nil, err
		}
		p.depth--
		l = &expr{op: opPow, left: l, right: r}
	}
	if negative {
		l = &expr{op: opSub, left: &expr{op: opNumber}, right: l}
	}
	return l, nil
}

func (p *parser) group() (*expr, error) {
	e, err := p.sum()
	if err == nil && !p.eat(')') {
		err = fmt.Errorf("missing \")\"")
	}
	return e, err
}

func digit(c rune) bool { return c >= '0' && c <= '9' }

func (p *parser) atom() (*expr, error) {
	if p.eat('(') {
		return p.group()
	}
	c, start := p.peek(), p.i
	switch {
	case c == 0:
		return nil, fmt.Errorf("it ends too early")
	case digit(c) || c == '.':
		for p.i < len(p.s) && (digit(p.s[p.i]) || p.s[p.i] == '.') {
			p.i++
		}
		// an exponent like in 1e-3
		if i := p.i; i < len(p.s) && (p.s[i] == 'e' || p.s[i] == 'E') {
			if i++; i < len(p.s) && (p.s[i] == '-' || p.s[i] == '+') {
				i++
			}
			for ; i < len(p.s) && digit(p.s[i]); i++ {
				p.i = i + 1
			}
		}
		t := string(p.s[start:p.i])
		v, err := strconv.ParseFloat(t, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not a number", t)
		}
		return &expr{op: opNumber, value: v}, nil
	case !unicode.IsLetter(c):
		return nil, fmt.Errorf("unexpected %q", c)
	}
	for p.i < len(p.s) && (unicode.IsLetter(p.s[p.i]) || unicode.IsNumber(p.s[p.i])) {
		p.i++
	}
	name := strings.ToLower(string(p.s[start:p.i]))
	if p.eat('(') {
		if !slices.Contains(functions, name) {
			return nil, fmt.Errorf("unknown function %q, use %s", name, strings.Join(functions, ", "))
		}
		e, err := p.group()
		return &expr{op: opCall, name: name, left: e}, err
	}
	switch name {
	case "x", "t":
		return &expr{op: opVariable}, nil
	case "y":
		return &expr{op: opVariable, variable: 1}, nil
	case "z":
		return &expr{op: opVariable, variable: 2}, nil
	case "pi":
		return &expr{op: opNumber, value: math.Pi}, nil
	case "e":
		return &expr{op: opNumber, value: math.E}, nil
	}
	return nil, fmt.Errorf("unknown name %q, the variables are x, y, z and t", name)
}

// dual is a value with two first derivatives and the mixed second one.
type dual struct{ v, a, b, ab float64 }

// chain applies a function with the given value and derivatives.
func (d dual) chain(v, first, second float64) dual {
	// 0 * infinity is 0 here, the input doesn't move
	m := func(x, y float64) float64 {
		if y == 0 {
			return 0
		}
		return x * y
	}
	return dual{v, m(first, d.a), m(first, d.b), m(first, d.ab) + m(second, d.a*d.b)}
}

func (d dual) add(o dual, k float64) dual {
	return dual{d.v + k*o.v, d.a + k*o.a, d.b + k*o.b, d.ab + k*o.ab}
}

func (d dual) mul(o dual) dual {
	return dual{d.v * o.v, d.a*o.v + d.v*o.a, d.b*o.v + d.v*o.b, d.ab*o.v + d.a*o.b + d.b*o.a + d.v*o.ab}
}

func (d dual) pow(o dual) dual {
	x, n := d.v, o.v
	if o.a != 0 || o.b != 0 || o.ab != 0 {
		return o.mul(d.call("ln")).call("exp")
	}
	first, second := 0.0, 0.0
	if n != 0 {
		first = n * math.Pow(x, n-1)
	}
	if n != 0 && n != 1 {
		second = n * (n - 1) * math.Pow(x, n-2)
	}
	return d.chain(math.Pow(x, n), first, second)
}

func (d dual) call(name string) dual {
	x := d.v
	switch name {
	case "sin":
		return d.chain(math.Sin(x), math.Cos(x), -math.Sin(x))
	case "cos":
		return d.chain(math.Cos(x), -math.Sin(x), -math.Cos(x))
	case "tan":
		t := math.Tan(x)
		return d.chain(t, 1+t*t, 2*t*(1+t*t))
	case "asin":
		s := 1 - x*x
		return d.chain(math.Asin(x), math.Pow(s, -0.5), x*math.Pow(s, -1.5))
	case "acos":
		s := 1 - x*x
		return d.chain(math.Acos(x), -math.Pow(s, -0.5), -x*math.Pow(s, -1.5))
	case "atan":
		s := 1 + x*x
		return d.chain(math.Atan(x), 1/s, -2*x/(s*s))
	case "sinh":
		return d.chain(math.Sinh(x), math.Cosh(x), math.Sinh(x))
	case "cosh":
		return d.chain(math.Cosh(x), math.Sinh(x), math.Cosh(x))
	case "tanh":
		t := math.Tanh(x)
		return d.chain(t, 1-t*t, -2*t*(1-t*t))
	case "exp":
		return d.chain(math.Exp(x), math.Exp(x), math.Exp(x))
	case "log10":
		return d.chain(math.Log10(x), 1/(x*math.Ln10), -1/(x*x*math.Ln10))
	case "sqrt":
		return d.chain(math.Sqrt(x), 0.5*math.Pow(x, -0.5), -0.25*math.Pow(x, -1.5))
	case "abs":
		if x == 0 {
			return d.chain(0, math.NaN(), 0)
		}
		return d.chain(math.Abs(x), math.Copysign(1, x), 0)
	default: // ln, log
		return d.chain(math.Log(x), 1/x, -1/(x*x))
	}
}

// eval returns NaN for a variable without a value.
func (e *expr) eval(at []dual) dual {
	switch e.op {
	case opNumber:
		return dual{v: e.value}
	case opVariable:
		if e.variable >= len(at) {
			return dual{math.NaN(), math.NaN(), math.NaN(), math.NaN()}
		}
		return at[e.variable]
	case opCall:
		return e.left.eval(at).call(e.name)
	}
	l, r := e.left.eval(at), e.right.eval(at)
	switch e.op {
	case opAdd:
		return l.add(r, 1)
	case opSub:
		return l.add(r, -1)
	case opMul:
		return l.mul(r)
	case opDiv:
		return l.mul(r.chain(1/r.v, -1/(r.v*r.v), 2/(r.v*r.v*r.v)))
	}
	return l.pow(r)
}

func (e *expr) at(p ...float64) float64 {
	d := make([]dual, len(p))
	for i, v := range p {
		d[i].v = v
	}
	return e.eval(d).v
}

// partial returns the value, the derivative by variable i, and the second
// derivative by i and j.
func (e *expr) partial(p []float64, i, j int) (v, first, second float64) {
	d := make([]dual, len(p))
	for k, x := range p {
		d[k].v = x
	}
	d[i].a, d[j].b = 1, 1
	r := e.eval(d)
	return r.v, r.a, r.ab
}

func (e *expr) gradient(p []float64) []float64 {
	out := make([]float64, len(p))
	for i := range p {
		_, out[i], _ = e.partial(p, i, i)
	}
	return out
}

// power series, the coefficients of a function around a point
type powers []float64

func (a powers) scaled(k float64) powers {
	return each(a, func(v float64) float64 { return v * k })
}

func (a powers) mul(b powers) powers {
	out := make(powers, len(a))
	for k := range out {
		for i := range k + 1 {
			out[k] += a[i] * b[k-i]
		}
	}
	return out
}

func (a powers) div(b powers) powers {
	q := make(powers, len(a))
	for k := range q {
		s := 0.0
		for i := 1; i <= k; i++ {
			s += b[i] * q[k-i]
		}
		q[k] = (a[k] - s) / b[0]
	}
	return q
}

func (a powers) constant(v float64) powers {
	c := make(powers, len(a))
	c[0] = v
	return c
}

// term k of the integral of g * u'.
func (a powers) term(g powers, k int) float64 {
	s := 0.0
	for i := 1; i <= k; i++ {
		s += float64(i) * a[i] * g[k-i]
	}
	return s / float64(k)
}

// integral of g * u' that starts at c.
func (a powers) integral(c float64, g powers) powers {
	r := a.constant(c)
	for k := 1; k < len(r); k++ {
		r[k] = a.term(g, k)
	}
	return r
}

func (a powers) exp() powers {
	r := a.constant(math.Exp(a[0]))
	for k := 1; k < len(r); k++ {
		r[k] = a.term(r, k)
	}
	return r
}

func (a powers) ln() powers { return a.integral(math.Log(a[0]), a.constant(1).div(a)) }

// pair returns sin and cos, or sinh and cosh with sign 1.
func (a powers) pair(sin, cos, sign float64) (s, c powers) {
	s, c = a.constant(sin), a.constant(cos)
	for k := 1; k < len(s); k++ {
		s[k], c[k] = a.term(c, k), sign*a.term(s, k)
	}
	return s, c
}

func (a powers) pow(p float64) powers {
	if p == math.Trunc(p) && between(p, 0, 1000) {
		r := a.constant(1)
		for range int(p) {
			r = r.mul(a)
		}
		return r
	}
	return a.ln().scaled(p).exp()
}

// series returns the Taylor coefficients at x up to power n. Nil for a formula
// with y or z, and at the corner of abs.
func (e *expr) series(x float64, n int) powers {
	switch e.op {
	case opNumber:
		return make(powers, n+1).constant(e.value)
	case opVariable:
		if e.variable > 0 {
			return nil
		}
		c := make(powers, n+1).constant(x)
		if n > 0 {
			c[1] = 1
		}
		return c
	case opCall:
		u := e.left.series(x, n)
		if u == nil {
			return nil
		}
		return u.call(e.name)
	}
	l, r := e.left.series(x, n), e.right.series(x, n)
	if l == nil || r == nil {
		return nil
	}
	switch e.op {
	case opAdd, opSub:
		sign := 1.0
		if e.op == opSub {
			sign = -1
		}
		for i := range l {
			l[i] += sign * r[i]
		}
		return l
	case opMul:
		return l.mul(r)
	case opDiv:
		return l.div(r)
	}
	if slices.ContainsFunc(r[1:], func(v float64) bool { return v != 0 }) {
		return r.mul(l.ln()).exp()
	}
	return l.pow(r[0])
}

func (a powers) call(name string) powers {
	v := a[0]
	// 1 - u^2 or 1 + u^2
	one := func(sign float64) powers {
		w := a.mul(a).scaled(sign)
		w[0]++
		return w
	}
	switch name {
	case "exp":
		return a.exp()
	case "log10":
		return a.ln().scaled(1 / math.Ln10)
	case "sqrt":
		return a.pow(0.5)
	case "sin", "cos", "tan":
		s, c := a.pair(math.Sin(v), math.Cos(v), -1)
		return map[string]func() powers{"sin": func() powers { return s }, "cos": func() powers { return c }, "tan": func() powers { return s.div(c) }}[name]()
	case "sinh", "cosh", "tanh":
		s, c := a.pair(math.Sinh(v), math.Cosh(v), 1)
		return map[string]func() powers{"sinh": func() powers { return s }, "cosh": func() powers { return c }, "tanh": func() powers { return s.div(c) }}[name]()
	case "asin":
		return a.integral(math.Asin(v), one(-1).pow(-0.5))
	case "acos":
		return a.integral(math.Acos(v), one(-1).pow(-0.5).scaled(-1))
	case "atan":
		return a.integral(math.Atan(v), a.constant(1).div(one(1)))
	case "abs":
		if v == 0 {
			return nil
		}
		return a.scaled(math.Copysign(1, v))
	}
	return a.ln()
}
