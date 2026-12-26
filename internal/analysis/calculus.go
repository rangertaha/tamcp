package analysis

import (
	"math"
	"slices"
	"sort"
)

// kronrod has the nodes and weights of the 15-point Kronrod rule on -1..1 (the
// positive half), and the weights of the 7-point Gauss rule inside it.
var kronrod = [8][3]float64{
	{0.9914553711208126, 0.022935322010529224, 0},
	{0.9491079123427585, 0.06309209262997856, 0.1294849661688697},
	{0.8648644233597691, 0.10479001032225019, 0},
	{0.7415311855993944, 0.14065325971552592, 0.27970539148927664},
	{0.5860872354676911, 0.1690047266392679, 0},
	{0.4058451513773972, 0.1903505780647854, 0.38183005050511893},
	{0.20778495500789847, 0.2044329400752989, 0},
	{0, 0.20948214108472782, 0.4179591836734694},
}

type real1 = func(float64) float64

// rule returns the integral over a panel and its estimated error.
func rule(g real1, a, b float64) (v, e float64) {
	m, h := (a+b)/2, (b-a)/2
	k, l := 0.0, 0.0
	for _, w := range kronrod {
		y := g(m)
		if w[0] != 0 {
			y = g(m-h*w[0]) + g(m+h*w[0])
		}
		k += w[1] * y
		l += w[2] * y
	}
	return k * h, math.Abs((k - l) * h)
}

// integrate splits the range where it is needed. The limits can be infinite.
// NaN if it doesn't settle.
func integrate(g real1, a, b float64) float64 {
	switch {
	case math.IsNaN(a) || math.IsNaN(b):
		return math.NaN()
	case a > b:
		return -integrate(g, b, a)
	case a == b:
		return 0
	case math.IsInf(a, 0) || math.IsInf(b, 0):
		// x = t / (1 - t^2) maps -1..1 to the whole line
		to := func(x float64) float64 {
			switch {
			case math.IsInf(x, 0):
				return math.Copysign(1, x)
			case x == 0:
				return 0
			}
			return (math.Sqrt(1+4*x*x) - 1) / (2 * x)
		}
		return integrate(func(t float64) float64 {
			w := 1 - t*t
			v := g(t/w) * (1 + t*t) / (w * w)
			if w < 1e-9 && !finite(v) {
				return 0 // the tail of e^-x, not 0 * infinity
			}
			return v
		}, to(a), to(b))
	}
	type panel struct{ a, b, v, e float64 }
	measure := func(a, b float64) panel {
		v, e := rule(g, a, b)
		return panel{a, b, v, e}
	}
	list := []panel{measure(a, b)}
	for i := 0; ; i++ {
		s, e, worst := 0.0, 0.0, 0
		for j, p := range list {
			s += p.v
			e += p.e
			if p.e > list[worst].e {
				worst = j
			}
		}
		switch {
		case !finite(s):
			return math.NaN()
		case e <= 1e-10*max(math.Abs(s), 1e-3), i == 500 && e <= 1e-5*max(math.Abs(s), 1e-3):
			return s
		case i == 500:
			return math.NaN()
		}
		p := list[worst]
		m := (p.a + p.b) / 2
		list[worst] = measure(p.a, m)
		list = append(list, measure(m, p.b))
	}
}

// panels integrates with a fixed number of points, for the inner integrals.
func panels(g real1, a, b float64) (s float64) {
	h := (b - a) / 4
	for i := range 4 {
		v, _ := rule(g, a+h*float64(i), a+h*float64(i+1))
		s += v
	}
	return s
}

// root by bisection, NaN unless g changes its sign.
func root(g real1, a, b float64) float64 {
	fa, fb := g(a), g(b)
	switch {
	case fa == 0:
		return a
	case fb == 0:
		return b
	case !(fa < 0 && fb > 0 || fa > 0 && fb < 0):
		return math.NaN()
	}
	for {
		m := (a + b) / 2
		fm := g(m)
		if fm == 0 || m == a || m == b {
			return m
		}
		if fa < 0 == (fm > 0) {
			b = m
		} else {
			a, fa = m, fm
		}
	}
}

// minimum by golden-section search, after a scan for the lowest region.
func minimum(g real1, a, b float64) float64 {
	if !(a < b) || !finite(b-a) {
		return math.NaN()
	}
	x := func(i int) float64 { return a + (b-a)*float64(i)/200 }
	best, low := -1, 0.0
	for i := range 201 {
		if v := g(x(i)); finite(v) && (best < 0 || v < low) {
			best, low = i, v
		}
	}
	if best < 0 {
		return math.NaN()
	}
	lo, hi := x(max(best-1, 0)), x(min(best+1, 200))
	k := (math.Sqrt(5) - 1) / 2
	for range 100 {
		c, d := hi-k*(hi-lo), lo+k*(hi-lo)
		if g(c) < g(d) {
			hi = d
		} else {
			lo = c
		}
	}
	return (lo + hi) / 2
}

// limit from one side by extrapolation, NaN if it doesn't settle.
func limit(g real1, x, side float64) float64 {
	t := make([]float64, 12)
	for i := range t {
		h := math.Pow(0.5, float64(i+2))
		if math.IsInf(x, 0) {
			t[i] = g(math.Copysign(1/h, x))
		} else {
			t[i] = g(x + side*h)
		}
	}
	best, v := math.Inf(1), math.NaN()
	for k := 1; k < 6; k++ {
		q := math.Pow(2, float64(k))
		for i := range len(t) - 1 {
			t[i] = (q*t[i+1] - t[i]) / (q - 1)
		}
		t = t[:len(t)-1]
		if e := math.Abs(t[len(t)-1] - t[len(t)-2]); e < best {
			best, v = e, t[len(t)-1]
		}
	}
	if best < 1e-6*max(math.Abs(v), 1) {
		return v
	}
	return math.NaN()
}

// atPoint runs g with a point of one to three numbers in argument 1.
func atPoint(g func(a args, p []float64) any) func(a args) any {
	return func(a args) any {
		if n := len(a.vec(1)); n < 1 || n > 3 {
			return nil
		}
		return g(a, a.vec(1))
	}
}

// jacobian has one row for each component of a field.
func jacobian(field []*expr, p []float64) [][]float64 {
	out := make([][]float64, len(field))
	for i, e := range field {
		out[i] = e.gradient(p)
	}
	return out
}

// motion returns position, velocity and acceleration on a curve.
func motion(curve []*expr, t float64) (x, v, a []float64) {
	for _, e := range curve {
		p, q, r := e.partial([]float64{t}, 0, 0)
		x, v, a = append(x, p), append(v, q), append(a, r)
	}
	return x, v, a
}

func polyval(c []float64, x float64) (s float64) {
	for _, v := range slices.Backward(c) {
		s = s*x + v
	}
	return s
}

// curve is ok when x increases and has as many values as y.
func curve(x, y []float64) bool {
	if len(x) != len(y) || len(x) < 2 {
		return false
	}
	for i := 1; i < len(x); i++ {
		if !(x[i-1] < x[i]) {
			return false
		}
	}
	return true
}

// running integral of samples, nil if they aren't a curve.
func running(y, x []float64) []float64 {
	if !curve(x, y) {
		return nil
	}
	out := make([]float64, len(x))
	for i := 1; i < len(x); i++ {
		out[i] = out[i-1] + (y[i]+y[i-1])/2*(x[i]-x[i-1])
	}
	return out
}

func init() {
	one := func(e *expr) real1 { return func(x float64) float64 { return e.at(x) } }
	add("calculus",
		f("evaluate(f formula, p[])", "Value of a formula in x, y and z at the point p, like x^2 + sin(y) at [1, 2]", func(a args) any { return a.expr(0).at(a.vec(1)...) }),
		f("deriv(f formula, x, order=1)", "Exact derivative of a formula at x, like x^2 * ln(x) at 2", func(a args) any {
			x, n := a.num(1), a.num(2)
			if !between(n, 0, 50) {
				return nil
			}
			if n == 1 {
				_, d, _ := a.expr(0).partial([]float64{x}, 0, 0)
				return d
			}
			s := a.expr(0).series(x, int(n))
			if s == nil {
				return nil
			}
			d := s[int(n)]
			for i := 2; i <= int(n); i++ {
				d *= float64(i)
			}
			return d
		}),
		f("limit_of(f formula, x, side=0)", "Limit at x, which can be \"Infinity\". Side -1 is from below, 1 from above. null if there is none", func(a args) any {
			g, x, side := one(a.expr(0)), a.num(1), a.num(2)
			if math.IsInf(x, 0) || side != 0 {
				return limit(g, x, math.Copysign(1, side))
			}
			l, r := limit(g, x, -1), limit(g, x, 1)
			if !(math.Abs(l-r) < 1e-5*max(math.Abs(l), 1)) {
				return nil
			}
			return (l + r) / 2
		}),
		f("find_root(f formula, a, b)", "x in a..b where the formula is 0, it must change its sign", func(a args) any { return root(one(a.expr(0)), a.num(1), a.num(2)) }),
		f("find_minimum(f formula, a, b)", "x in a..b where the formula is lowest", func(a args) any { return minimum(one(a.expr(0)), a.num(1), a.num(2)) }),
		f("find_maximum(f formula, a, b)", "x in a..b where the formula is highest", func(a args) any {
			return minimum(func(x float64) float64 { return -a.expr(0).at(x) }, a.num(1), a.num(2))
		}),
		f("integral_of(f formula, a, b)", "Definite integral, the limits can be \"Infinity\". null if it diverges", func(a args) any {
			return integrate(one(a.expr(0)), a.num(1), a.num(2))
		}),
		f("taylor(f formula, x, n=5)", "Taylor coefficients at x, lowest power first, for polyval with x - the point", func(a args) any {
			if !between(a.num(2), 0, 50) {
				return nil
			}
			return vector(a.expr(0).series(a.num(1), int(a.num(2))))
		}),
		f("series_sum(f formula, a, b)", "Sum over the whole numbers x = a..b", func(a args) any {
			lo, hi := math.Ceil(a.num(1)), math.Floor(a.num(2))
			if !between(hi-lo, 0, 1e7) {
				return nil
			}
			s := 0.0
			for i := range int(hi-lo) + 1 {
				s += a.expr(0).at(lo + float64(i))
			}
			return s
		}),
		f("ode_solve(f formula, x0, y0, x1, steps=1000)", "y(x1) for y' = f(x, y) with y(x0) = y0 (Runge-Kutta)", func(a args) any {
			g, x0, y, n := a.expr(0).at, a.num(1), a.num(2), math.Floor(a.num(4))
			if !between(n, 1, 1e6) {
				return nil
			}
			h := (a.num(3) - x0) / n
			for i := range int(n) {
				x := x0 + h*float64(i)
				k1 := g(x, y)
				k2 := g(x+h/2, y+h/2*k1)
				k3 := g(x+h/2, y+h/2*k2)
				y += h / 6 * (k1 + 2*k2 + 2*k3 + g(x+h, y+h*k3))
			}
			return y
		}),
		f("gradient_at(f formula, p[])", "Gradient at the point [x, y, z]", atPoint(func(a args, p []float64) any { return a.expr(0).gradient(p) })),
		f("directional_derivative(f formula, p[], direction[])", "Slope at p in a direction of any length", atPoint(func(a args, p []float64) any {
			u := a.vec(2)
			if len(u) != len(p) {
				return nil
			}
			return dot(a.expr(0).gradient(p), u) / norm(u)
		})),
		f("hessian_at(f formula, p[])", "Second derivatives. At a minimum all their eigenvalues are above 0", atPoint(func(a args, p []float64) any {
			m := make([][]float64, len(p))
			for i := range m {
				m[i] = make([]float64, len(p))
				for j := range p {
					_, _, m[i][j] = a.expr(0).partial(p, i, j)
				}
			}
			return m
		})),
		f("laplacian(f formula, p[])", "Sum of the second derivatives", atPoint(func(a args, p []float64) any {
			s := 0.0
			for i := range p {
				_, _, d := a.expr(0).partial(p, i, i)
				s += d
			}
			return s
		})),
		f("jacobian(field formula[], p[])", "Derivatives of a vector field like [\"x*y\", \"x^2\"], one row per component", atPoint(func(a args, p []float64) any {
			return jacobian(a.exprs(0), p)
		})),
		f("divergence(field formula[], p[])", "Divergence of a vector field", atPoint(func(a args, p []float64) any {
			j, s := jacobian(a.exprs(0), p), 0.0
			if len(j) != len(p) {
				return nil
			}
			for i := range j {
				s += j[i][i]
			}
			return s
		})),
		f("curl(field formula[], p[])", "Curl of a vector field with 3 components", atPoint(func(a args, p []float64) any {
			j := jacobian(a.exprs(0), p)
			if len(j) != 3 || len(p) != 3 {
				return nil
			}
			return []float64{j[2][1] - j[1][2], j[0][2] - j[2][0], j[1][0] - j[0][1]}
		})),
		f("arc_length(curve formula[], a, b)", "Length of a curve in t like [\"cos(t)\", \"sin(t)\"]", func(a args) any {
			return integrate(func(t float64) float64 {
				_, v, _ := motion(a.exprs(0), t)
				return norm(v)
			}, a.num(1), a.num(2))
		}),
		f("curvature_at(curve formula[], t)", "Curvature of a curve at t (1 / radius)", func(a args) any {
			_, v, w := motion(a.exprs(0), a.num(1))
			return math.Sqrt(max(dot(v, v)*dot(w, w)-dot(v, w)*dot(v, w), 0)) / math.Pow(dot(v, v), 1.5)
		}),
		f("line_integral(field formula[], curve formula[], a, b)", "Work of a vector field along a curve in t", func(a args) any {
			field, c := a.exprs(0), a.exprs(1)
			if len(field) != len(c) || len(c) > 3 {
				return nil
			}
			return integrate(func(t float64) float64 {
				x, v, _ := motion(c, t)
				s := 0.0
				for i, e := range field {
					s += e.at(x...) * v[i]
				}
				return s
			}, a.num(2), a.num(3))
		}),
		f("double_integral(f formula, x0, x1, y0 formula, y1 formula)", "Over x0..x1 and y0..y1, which can depend on x", func(a args) any {
			return integrate(func(x float64) float64 {
				return panels(func(y float64) float64 { return a.expr(0).at(x, y) }, a.expr(3).at(x), a.expr(4).at(x))
			}, a.num(1), a.num(2))
		}),
		f("triple_integral(f formula, x0, x1, y0 formula, y1 formula, z0 formula, z1 formula)", "Also over z0..z1, which can depend on x and y", func(a args) any {
			return panels(func(x float64) float64 {
				return panels(func(y float64) float64 {
					return panels(func(z float64) float64 { return a.expr(0).at(x, y, z) }, a.expr(5).at(x, y), a.expr(6).at(x, y))
				}, a.expr(3).at(x), a.expr(4).at(x))
			}, a.num(1), a.num(2))
		}),
	)
	add("calculus of samples",
		f("gradient(y[], x[])", "Slope at every sample, as in NumPy", func(a args) any {
			y, x := a.vec(0), a.vec(1)
			if !curve(x, y) {
				return nil
			}
			slope := func(i, j int) float64 { return (y[j] - y[i]) / (x[j] - x[i]) }
			n := len(x)
			out := make([]float64, n)
			out[0], out[n-1] = slope(0, 1), slope(n-2, n-1)
			for i := 1; i < n-1; i++ {
				l, r := x[i]-x[i-1], x[i+1]-x[i]
				out[i] = (slope(i, i+1)*l + slope(i-1, i)*r) / (l + r)
			}
			return out
		}),
		f("trapezoid(y[], x[])", "Integral of samples", func(a args) any {
			s := running(a.vec(0), a.vec(1))
			if s == nil {
				return nil
			}
			return s[len(s)-1]
		}),
		f("cumulative_trapezoid(y[], x[])", "Running integral of samples, from 0", func(a args) any { return vector(running(a.vec(0), a.vec(1))) }),
		f("interp(x, xs[], ys[])", "Linear interpolation, null outside", func(a args) any {
			x, xs, ys := a.num(0), a.vec(1), a.vec(2)
			if !curve(xs, ys) || !between(x, xs[0], xs[len(xs)-1]) {
				return nil
			}
			i := max(sort.SearchFloat64s(xs, x), 1)
			return ys[i-1] + (ys[i]-ys[i-1])*(x-xs[i-1])/(xs[i]-xs[i-1])
		}),
		f("polyfit(x[], y[], degree=1)", "Polynomial by least squares, lowest power first", func(a args) any {
			x, y, d := a.vec(0), a.vec(1), a.num(2)
			if len(x) != len(y) || !between(d, 0, 20) || len(x) <= int(d) {
				return nil
			}
			m := make([][]float64, len(x))
			for i, v := range x {
				m[i] = make([]float64, int(d)+1)
				for k := range m[i] {
					m[i][k] = math.Pow(v, float64(k))
				}
			}
			return vector(LeastSquares(m, y))
		}),
		f("polyval(c[], x)", "Value of the polynomial with the coefficients c, lowest power first", func(a args) any { return polyval(a.vec(0), a.num(1)) }),
		f("poly_derivative(c[])", "Coefficients of the derivative", func(a args) any {
			out := []float64{}
			for i, c := range a.vec(0) {
				if i > 0 {
					out = append(out, float64(i)*c)
				}
			}
			return out
		}),
		f("poly_integral(c[])", "Coefficients of the antiderivative that is 0 at 0", func(a args) any {
			out := []float64{0}
			for i, c := range a.vec(0) {
				out = append(out, c/float64(i+1))
			}
			return out
		}),
		f("poly_roots(c[])", "Real roots, smallest first", func(a args) any {
			c := slices.Clone(a.vec(0))
			for len(c) > 0 && c[len(c)-1] == 0 {
				c = c[:len(c)-1]
			}
			n := len(c) - 1
			if n < 1 || n > 50 {
				return nil
			}
			// the eigenvalues of the companion matrix
			m := make([][]float64, n)
			for i := range m {
				m[i] = make([]float64, n)
				if i > 0 {
					m[i][i-1] = 1
				}
				m[i][n-1] = -c[i] / c[n]
			}
			v := eigenvalues(m)
			if v == nil {
				return nil
			}
			out := []float64{}
			for _, r := range v {
				if math.Abs(imag(r)) <= 1e-7*max(math.Abs(real(r)), 1) {
					out = append(out, real(r))
				}
			}
			slices.Sort(out)
			return out
		}),
	)
}
