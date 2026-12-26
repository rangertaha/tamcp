package analysis

import (
	"math"
	"slices"

	"gonum.org/v1/gonum/mat"
)

const eps = 1e-12

// dense is nil unless the matrix is rectangular, not empty and finite.
func dense(m [][]float64) *mat.Dense {
	if len(m) == 0 || len(m[0]) == 0 {
		return nil
	}
	c := len(m[0])
	d := mat.NewDense(len(m), c, nil)
	for i, r := range m {
		if len(r) != c || !allFinite(r) {
			return nil
		}
		d.SetRow(i, r)
	}
	return d
}

func square(m [][]float64) *mat.Dense {
	if d := dense(m); d != nil && len(m) == len(m[0]) {
		return d
	}
	return nil
}

func rows(m mat.Matrix) [][]float64 {
	r, c := m.Dims()
	out := make([][]float64, r)
	for i := range out {
		out[i] = make([]float64, c)
		for j := range out[i] {
			out[i][j] = m.At(i, j)
		}
	}
	return out
}

func dot(x, y []float64) (s float64) {
	for i, v := range x {
		s += v * y[i]
	}
	return s
}

func norm(x []float64) float64 { return math.Sqrt(dot(x, x)) }

func same(x, y []float64) bool { return len(x) == len(y) && len(x) > 0 }

func zip(x, y []float64, f func(a, b float64) float64) any {
	if !same(x, y) {
		return nil
	}
	out := make([]float64, len(x))
	for i := range x {
		out[i] = f(x[i], y[i])
	}
	return out
}

// symmetric is nil for a matrix that isn't, up to rounding.
func symmetric(m [][]float64) *mat.SymDense {
	d := square(m)
	if d == nil {
		return nil
	}
	n, tol := len(m), 0.0
	for _, r := range m {
		for _, v := range r {
			tol = max(tol, math.Abs(v)*1e-9)
		}
	}
	s := mat.NewSymDense(n, nil)
	for i := range n {
		for j := range i + 1 {
			if math.Abs(m[i][j]-m[j][i]) > tol {
				return nil
			}
			s.SetSym(i, j, m[i][j])
		}
	}
	return s
}

// upright turns a vector so that its largest component is positive.
func upright(v []float64) {
	big := 0.0
	for _, x := range v {
		if math.Abs(x) > math.Abs(big)+eps {
			big = x
		}
	}
	if big < 0 {
		for i := range v {
			v[i] = -v[i]
		}
	}
}

// eigen returns the eigenvalues, largest first, and unit eigenvectors, as
// rows, of a symmetric matrix.
func eigen(m [][]float64) (values []float64, vectors [][]float64, ok bool) {
	s := symmetric(m)
	var e mat.EigenSym
	if s == nil || !e.Factorize(s, true) {
		return nil, nil, false
	}
	values = e.Values(nil)
	var v mat.Dense
	e.VectorsTo(&v)
	vectors = rows(v.T())
	slices.Reverse(values)
	slices.Reverse(vectors)
	for _, r := range vectors {
		upright(r)
	}
	return values, vectors, true
}

// eigenvalues of any square matrix, largest real part first.
func eigenvalues(m [][]float64) []complex128 {
	if v, _, ok := eigen(m); ok {
		out := make([]complex128, len(v))
		for i, x := range v {
			out[i] = complex(x, 0)
		}
		return out
	}
	d := square(m)
	var e mat.Eigen
	if d == nil || !e.Factorize(d, mat.EigenNone) {
		return nil
	}
	v := e.Values(nil)
	slices.SortFunc(v, func(a, b complex128) int {
		if real(a) != real(b) {
			return int(math.Copysign(1, real(b)-real(a)))
		}
		return int(math.Copysign(1, imag(b)-imag(a)))
	})
	return v
}

// complete returns the rows without missing values.
func complete(m [][]float64) [][]float64 {
	var out [][]float64
	for _, r := range m {
		if len(r) == len(m[0]) && allFinite(r) {
			out = append(out, r)
		}
	}
	return out
}

func colMeans(m [][]float64) []float64 {
	if len(m) == 0 {
		return nil
	}
	out := make([]float64, len(m[0]))
	for _, r := range m {
		for j, v := range r {
			out[j] += v
		}
	}
	return each(out, func(v float64) float64 { return v / float64(len(m)) })
}

// cov is the sample covariance of the columns.
func cov(m [][]float64) [][]float64 {
	m = complete(m)
	if len(m) < 2 {
		return nil
	}
	mu := colMeans(m)
	c := make([][]float64, len(mu))
	for i := range c {
		c[i] = make([]float64, len(mu))
	}
	for i := range c {
		for j := range i + 1 {
			for _, r := range m {
				c[i][j] += (r[i] - mu[i]) * (r[j] - mu[j])
			}
			c[i][j] /= float64(len(m) - 1)
			c[j][i] = c[i][j]
		}
	}
	return c
}

type decomposition struct {
	u, v   mat.Dense
	values []float64
}

// svd is nil when it fails. The vectors are turned so that the largest
// component of each column of V is positive.
func svd(m [][]float64) *decomposition {
	a := dense(m)
	var s mat.SVD
	if a == nil || !s.Factorize(a, mat.SVDThin) {
		return nil
	}
	d := &decomposition{values: s.Values(nil)}
	s.UTo(&d.u)
	s.VTo(&d.v)
	for j := range d.values {
		v := mat.Col(nil, j, &d.v)
		before := slices.Clone(v)
		upright(v)
		if !slices.Equal(v, before) {
			d.v.SetCol(j, v)
			d.u.SetCol(j, each(mat.Col(nil, j, &d.u), func(x float64) float64 { return -x }))
		}
	}
	return d
}

// pinv is the pseudo-inverse.
func pinv(m [][]float64) *mat.Dense {
	s := svd(m)
	if s == nil {
		return nil
	}
	w := mat.DenseCopyOf(&s.v)
	w.Apply(func(_, j int, v float64) float64 {
		if s.values[j] <= s.values[0]*eps {
			return 0
		}
		return v / s.values[j]
	}, w)
	var out mat.Dense
	out.Mul(w, s.u.T())
	return &out
}

// LeastSquares returns the x with the smallest |A x - b|, or nil.
func LeastSquares(a [][]float64, b []float64) []float64 {
	if len(a) != len(b) || !allFinite(b) {
		return nil
	}
	p := pinv(a)
	if p == nil {
		return nil
	}
	return multiply(rows(p), b)
}

func multiply(m [][]float64, x []float64) []float64 {
	out := make([]float64, len(m))
	for i, r := range m {
		out[i] = dot(r, x)
	}
	return out
}

func solve(a [][]float64, b []float64) []float64 {
	m := square(a)
	if m == nil || len(a) != len(b) || !allFinite(b) {
		return nil
	}
	var x mat.VecDense
	if x.SolveVec(m, mat.NewVecDense(len(b), slices.Clone(b))) != nil {
		return nil
	}
	return mat.Col(nil, 0, &x)
}

// weights are proportional to inverse(cov) * mu and add up to 1.
func weights(c [][]float64, mu []float64) any {
	w := solve(c, mu)
	s := sum(w)
	if math.Abs(s) <= eps {
		return nil
	}
	return each(w, func(x float64) float64 { return x / s })
}

// qr returns Q and R with a positive diagonal in R.
func qr(m [][]float64) (q, r *mat.Dense) {
	a := dense(m)
	if a == nil {
		return nil, nil
	}
	n, c := a.Dims()
	k := min(n, c)
	var d mat.QR
	d.Factorize(a.Slice(0, n, 0, k))
	var full mat.Dense
	d.QTo(&full)
	q = mat.DenseCopyOf(full.Slice(0, n, 0, k))
	r = &mat.Dense{}
	r.Mul(q.T(), a)
	for i := range k {
		sign := 1.0
		if r.At(i, i) < 0 {
			sign = -1
		}
		for j := range c {
			if j < i {
				r.Set(i, j, 0)
			} else {
				r.Set(i, j, sign*r.At(i, j))
			}
		}
		for j := range n {
			q.Set(j, i, sign*q.At(j, i))
		}
	}
	return q, r
}

// result keeps a nil matrix from becoming a value that isn't nil.
func result(m *mat.Dense) any {
	if m == nil {
		return nil
	}
	return rows(m)
}

func vector(v []float64) any {
	if v == nil {
		return nil
	}
	return v
}

func matrix(m [][]float64) any {
	if m == nil {
		return nil
	}
	return m
}

func distance(x []float64, p float64) any {
	if !(p >= 1) {
		return nil
	}
	if math.IsInf(p, 1) {
		m := 0.0
		for _, v := range x {
			m = max(m, math.Abs(v))
		}
		return m
	}
	s := 0.0
	for _, v := range x {
		s += math.Pow(math.Abs(v), p)
	}
	return math.Pow(s, 1/p)
}

func init() {
	add("vector",
		f("vec_dot(x[], y[])", "Dot product", func(a args) any {
			if !same(a.vec(0), a.vec(1)) {
				return nil
			}
			return dot(a.vec(0), a.vec(1))
		}),
		f("vec_norm(x[], p=2)", "Length. p = 1 is the sum of absolute values", func(a args) any { return distance(a.vec(0), a.num(1)) }),
		f("vec_unit(x[])", "Scaled to length 1", func(a args) any {
			n := norm(a.vec(0))
			if !(n > 0) {
				return nil
			}
			return each(a.vec(0), func(v float64) float64 { return v / n })
		}),
		f("vec_add(x[], y[])", "x + y", func(a args) any {
			return zip(a.vec(0), a.vec(1), func(x, y float64) float64 { return x + y })
		}),
		f("vec_sub(x[], y[])", "x - y", func(a args) any {
			return zip(a.vec(0), a.vec(1), func(x, y float64) float64 { return x - y })
		}),
		f("vec_mul(x[], y[])", "Product element by element", func(a args) any {
			return zip(a.vec(0), a.vec(1), func(x, y float64) float64 { return x * y })
		}),
		f("vec_scale(x[], k)", "k * x", func(a args) any {
			return each(a.vec(0), func(v float64) float64 { return v * a.num(1) })
		}),
		f("vec_cosine(x[], y[])", "Cosine similarity, -1 to 1", func(a args) any {
			if x, y := a.vec(0), a.vec(1); same(x, y) {
				return dot(x, y) / (norm(x) * norm(y))
			}
			return nil
		}),
		f("vec_angle(x[], y[])", "Angle in radians", func(a args) any {
			if x, y := a.vec(0), a.vec(1); same(x, y) {
				return math.Acos(min(max(dot(x, y)/(norm(x)*norm(y)), -1), 1))
			}
			return nil
		}),
		f("vec_distance(x[], y[], p=2)", "Distance. p = 1 is Manhattan", func(a args) any {
			d, ok := zip(a.vec(0), a.vec(1), func(x, y float64) float64 { return x - y }).([]float64)
			if !ok {
				return nil
			}
			return distance(d, a.num(2))
		}),
		f("vec_project(x[], onto[])", "Projection of x onto a vector", func(a args) any {
			x, y := a.vec(0), a.vec(1)
			if !same(x, y) {
				return nil
			}
			k := dot(x, y) / dot(y, y)
			if !finite(k) {
				return nil
			}
			return each(y, func(v float64) float64 { return v * k })
		}),
		f("vec_sum(x[])", "Sum", func(a args) any { return sum(a.vec(0)) }),
		f("vec_mean(x[])", "Mean", func(a args) any { return mean(a.vec(0)) }),
		f("vec_stddev(x[])", "Sample standard deviation", func(a args) any {
			if len(a.vec(0)) < 2 {
				return nil
			}
			return math.Sqrt(variance(a.vec(0)))
		}),
		f("vec_argmax(x[])", "Position of the largest element, from 1", func(a args) any {
			best := -1
			for i, v := range a.vec(0) {
				if finite(v) && (best < 0 || v > a.vec(0)[best]) {
					best = i
				}
			}
			if best < 0 {
				return nil
			}
			return float64(best + 1)
		}),
		f("vec_outer(x[], y[])", "Outer product", func(a args) any {
			out := make([][]float64, len(a.vec(0)))
			for i, x := range a.vec(0) {
				out[i] = each(a.vec(1), func(y float64) float64 { return x * y })
			}
			return out
		}),
	)
	add("matrix",
		f("mat_mul(a[][], b[][])", "Matrix product", func(a args) any {
			x, y := dense(a.mat(0)), dense(a.mat(1))
			if x == nil || y == nil || len(a.mat(0)[0]) != len(a.mat(1)) {
				return nil
			}
			var out mat.Dense
			out.Mul(x, y)
			return rows(&out)
		}),
		f("mat_vec(a[][], x[])", "Matrix times vector", func(a args) any {
			for _, r := range a.mat(0) {
				if len(r) != len(a.vec(1)) {
					return nil
				}
			}
			return multiply(a.mat(0), a.vec(1))
		}),
		f("mat_add(a[][], b[][])", "Sum", func(a args) any {
			x, y := dense(a.mat(0)), dense(a.mat(1))
			if x == nil || y == nil || len(a.mat(0)) != len(a.mat(1)) || len(a.mat(0)[0]) != len(a.mat(1)[0]) {
				return nil
			}
			x.Add(x, y)
			return rows(x)
		}),
		f("mat_scale(a[][], k)", "k * A", func(a args) any {
			m := dense(a.mat(0))
			if m == nil {
				return nil
			}
			m.Scale(a.num(1), m)
			return rows(m)
		}),
		f("mat_transpose(a[][])", "Transpose", func(a args) any {
			m := dense(a.mat(0))
			if m == nil {
				return nil
			}
			return rows(m.T())
		}),
		f("mat_identity(n)", "Identity matrix", func(a args) any {
			if !between(a.num(0), 1, 1000) {
				return nil
			}
			return diagonal(each(make([]float64, int(a.num(0))), func(float64) float64 { return 1 }))
		}),
		f("mat_diag(x[])", "Matrix with x on the diagonal", func(a args) any {
			if len(a.vec(0)) == 0 || len(a.vec(0)) > 1000 {
				return nil
			}
			return diagonal(a.vec(0))
		}),
		f("mat_diagonal(a[][])", "Diagonal", func(a args) any {
			m := dense(a.mat(0))
			if m == nil {
				return nil
			}
			out := make([]float64, min(m.Dims()))
			for i := range out {
				out[i] = m.At(i, i)
			}
			return out
		}),
		f("mat_trace(a[][])", "Sum of the diagonal", func(a args) any {
			if m := square(a.mat(0)); m != nil {
				return m.Trace()
			}
			return nil
		}),
		f("mat_det(a[][])", "Determinant", func(a args) any {
			if m := square(a.mat(0)); m != nil {
				return mat.Det(m)
			}
			return nil
		}),
		f("mat_rank(a[][])", "Rank", func(a args) any {
			s := svd(a.mat(0))
			if s == nil {
				return nil
			}
			n := 0.0
			for _, v := range s.values {
				n += flag(v > s.values[0]*1e-10)
			}
			return n
		}),
		f("mat_inverse(a[][])", "Inverse, null if singular", func(a args) any {
			m, s := square(a.mat(0)), svd(a.mat(0))
			if m == nil || s == nil || s.values[len(s.values)-1] <= s.values[0]*1e-14 {
				return nil
			}
			var out mat.Dense
			if err := out.Inverse(m); err != nil {
				return nil
			}
			return rows(&out)
		}),
		f("mat_pinv(a[][])", "Moore-Penrose pseudo-inverse", func(a args) any { return result(pinv(a.mat(0))) }),
		f("mat_solve(a[][], b[])", "x with A x = b", func(a args) any { return vector(solve(a.mat(0), a.vec(1))) }),
		f("mat_lstsq(a[][], b[])", "Least-squares x for A x = b (regression coefficients)", func(a args) any {
			return vector(LeastSquares(a.mat(0), a.vec(1)))
		}),
		f("mat_norm(a[][])", "Frobenius norm", func(a args) any {
			if m := dense(a.mat(0)); m != nil {
				return mat.Norm(m, 2)
			}
			return nil
		}),
		f("mat_condition(a[][])", "Condition number", func(a args) any {
			if s := svd(a.mat(0)); s != nil {
				return s.values[0] / s.values[len(s.values)-1]
			}
			return nil
		}),
		f("mat_exp(a[][])", "Matrix exponential", func(a args) any {
			m := square(a.mat(0))
			if m == nil {
				return nil
			}
			var out mat.Dense
			out.Exp(m)
			return rows(&out)
		}),
		f("mat_cholesky(a[][])", "Lower L with L L' = A, null unless positive definite", func(a args) any {
			s := symmetric(a.mat(0))
			var c mat.Cholesky
			if s == nil || !c.Factorize(s) {
				return nil
			}
			var l mat.TriDense
			c.LTo(&l)
			return rows(&l)
		}),
		f("eigenvalues(a[][])", "Eigenvalues, largest first (real parts if complex)", func(a args) any {
			return parts(eigenvalues(a.mat(0)), func(x complex128) float64 { return real(x) })
		}),
		f("eigenvalues_im(a[][])", "Imaginary parts, in the order of eigenvalues", func(a args) any {
			return parts(eigenvalues(a.mat(0)), func(x complex128) float64 { return imag(x) })
		}),
		f("eigenvectors(a[][])", "Unit eigenvectors of a symmetric matrix, one per row, in the order of eigenvalues", func(a args) any {
			_, v, _ := eigen(a.mat(0))
			return matrix(v)
		}),
		f("eigenvector(a[][], n=1)", "The n-th eigenvector of a symmetric matrix", func(a args) any {
			_, v, _ := eigen(a.mat(0))
			if !between(a.num(1), 1, float64(len(v))) {
				return nil
			}
			return v[int(a.num(1))-1]
		}),
		f("spectral_radius(a[][])", "Largest absolute eigenvalue", func(a args) any {
			v := eigenvalues(a.mat(0))
			if v == nil {
				return nil
			}
			r := 0.0
			for _, x := range v {
				r = max(r, math.Hypot(real(x), imag(x)))
			}
			return r
		}),
		f("svd_values(a[][])", "Singular values, largest first", func(a args) any {
			if s := svd(a.mat(0)); s != nil {
				return s.values
			}
			return nil
		}),
		f("svd_u(a[][])", "U of A = U S V'", func(a args) any {
			if s := svd(a.mat(0)); s != nil {
				return rows(&s.u)
			}
			return nil
		}),
		f("svd_vt(a[][])", "V' of A = U S V'", func(a args) any {
			if s := svd(a.mat(0)); s != nil {
				return rows(s.v.T())
			}
			return nil
		}),
		f("qr_q(a[][])", "Q of A = Q R", func(a args) any { q, _ := qr(a.mat(0)); return result(q) }),
		f("qr_r(a[][])", "R of A = Q R", func(a args) any { _, r := qr(a.mat(0)); return result(r) }),
		f("col_means(rows[][])", "Mean of each column", func(a args) any { return vector(colMeans(complete(a.mat(0)))) }),
		f("cov_matrix(rows[][])", "Covariance of the columns", func(a args) any { return matrix(cov(a.mat(0))) }),
		f("corr_matrix(rows[][])", "Correlation of the columns", func(a args) any {
			c := cov(a.mat(0))
			if c == nil {
				return nil
			}
			out := make([][]float64, len(c))
			for i := range c {
				out[i] = make([]float64, len(c))
				for j := range c {
					out[i][j] = c[i][j] / math.Sqrt(c[i][i]*c[j][j])
				}
				out[i][i] = 1
			}
			return out
		}),
		f("pca_variance(rows[][])", "Share of variance of each principal component", func(a args) any {
			v, _, ok := eigen(cov(a.mat(0)))
			if !ok {
				return nil
			}
			s := sum(v)
			return each(v, func(x float64) float64 { return x / s })
		}),
		f("pca_components(rows[][])", "Principal components, one per row", func(a args) any {
			_, v, _ := eigen(cov(a.mat(0)))
			return matrix(v)
		}),
		f("pca_scores(rows[][], k=2)", "Rows projected on the first k components", func(a args) any {
			m := complete(a.mat(0))
			_, v, ok := eigen(cov(m))
			if !ok {
				return nil
			}
			mu := colMeans(m)
			v = v[:int(min(max(a.num(1), 1), float64(len(v))))]
			out := make([][]float64, len(m))
			for i, r := range m {
				d := zip(r, mu, func(x, y float64) float64 { return x - y }).([]float64)
				out[i] = multiply(v, d)
			}
			return out
		}),
		f("mahalanobis(x[], mean[], cov[][])", "Distance in units of the covariance", func(a args) any {
			d, ok := zip(a.vec(0), a.vec(1), func(x, y float64) float64 { return x - y }).([]float64)
			if !ok {
				return nil
			}
			s := solve(a.mat(2), d)
			if s == nil {
				return nil
			}
			return math.Sqrt(dot(d, s))
		}),
		f("portfolio_variance(weights[], cov[][])", "w' C w", func(a args) any {
			w, c := a.vec(0), a.mat(1)
			if len(c) != len(w) || slices.ContainsFunc(c, func(r []float64) bool { return len(r) != len(w) }) {
				return nil
			}
			return dot(w, multiply(c, w))
		}),
		f("min_variance_weights(cov[][])", "Fully invested portfolio with the least variance (short sales allowed)", func(a args) any {
			return weights(a.mat(0), each(make([]float64, len(a.mat(0))), func(float64) float64 { return 1 }))
		}),
		f("max_sharpe_weights(cov[][], mean[])", "Tangency portfolio (short sales allowed)", func(a args) any {
			return weights(a.mat(0), a.vec(1))
		}),
	)
}

func diagonal(x []float64) [][]float64 {
	out := make([][]float64, len(x))
	for i, v := range x {
		out[i] = make([]float64, len(x))
		out[i][i] = v
	}
	return out
}

func parts(v []complex128, f func(complex128) float64) any {
	if v == nil {
		return nil
	}
	out := make([]float64, len(v))
	for i, x := range v {
		out[i] = f(x)
	}
	return out
}
