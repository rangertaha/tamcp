package analysis

import (
	"cmp"
	"math"
	"slices"
)

// Sigmoid is 1 / (1 + e^-x).
func Sigmoid(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

// AUC is the area under the ROC curve: the chance that a positive ranks above
// a negative, ties count half. NaN unless there are both.
func AUC(y, score []float64) float64 {
	r := ranks(score)
	pos, s := 0.0, 0.0
	for i, v := range y {
		if v > 0.5 {
			pos++
			s += r[i]
		}
	}
	return (s - pos*(pos+1)/2) / (pos * (float64(len(y)) - pos))
}

// LogLoss is the cross-entropy for 0 and 1.
func LogLoss(y, p []float64) float64 {
	return average(y, p, func(y, p float64) float64 {
		p = min(max(p, 1e-15), 1-1e-15)
		return -(y*math.Log(p) + (1-y)*math.Log(1-p))
	})
}

// average of a loss over all pairs.
func average(y, p []float64, loss func(y, p float64) float64) float64 {
	s := 0.0
	for i := range y {
		s += loss(y[i], p[i])
	}
	return s / float64(len(y))
}

// MSE is the mean squared error.
func MSE(y, p []float64) float64 {
	return average(y, p, func(y, p float64) float64 { return (y - p) * (y - p) })
}

// MAE is the mean absolute error.
func MAE(y, p []float64) float64 {
	return average(y, p, func(y, p float64) float64 { return math.Abs(y - p) })
}

// R2 is the share of variance explained.
func R2(y, p []float64) float64 {
	m := mean(y)
	return 1 - MSE(y, p)/average(y, y, func(y, _ float64) float64 { return (y - m) * (y - m) })
}

// Confusion counts true positives, false positives, true negatives and false
// negatives.
func Confusion(y, p []float64) (tp, fp, tn, fn float64) {
	for i := range y {
		switch {
		case y[i] > 0.5 && p[i] > 0.5:
			tp++
		case p[i] > 0.5:
			fp++
		case y[i] > 0.5:
			fn++
		default:
			tn++
		}
	}
	return tp, fp, tn, fn
}

// Nearest is the index of the nearest centre, or -1.
func Nearest(x []float64, centres [][]float64) int {
	best, d := -1, math.Inf(1)
	for i, c := range centres {
		if len(c) != len(x) {
			return -1
		}
		if s := squared(x, c); s < d {
			best, d = i, s
		}
	}
	return best
}

// KMeans returns the centres of k clusters, or nil. It starts from points far
// from each other, so the same rows give the same clusters.
func KMeans(m [][]float64, k, iterations int) [][]float64 {
	if k < 1 || len(m) < k {
		return nil
	}
	far := make([]float64, len(m))
	mu := colMeans(m)
	for i, r := range m {
		far[i] = squared(r, mu)
	}
	var c [][]float64
	for len(c) < k {
		i := 0
		for j := range far {
			if far[j] >= far[i] {
				i = j
			}
		}
		c = append(c, slices.Clone(m[i]))
		for j, r := range m {
			if d := squared(r, m[i]); len(c) == 1 || d < far[j] {
				far[j] = d
			}
		}
	}
	for range iterations {
		groups := make([][][]float64, k)
		for _, r := range m {
			i := Nearest(r, c)
			groups[i] = append(groups[i], r)
		}
		moved := false
		for i, g := range groups {
			if len(g) > 0 {
				centre := colMeans(g)
				moved = moved || squared(centre, c[i]) > 1e-18
				c[i] = centre
			}
		}
		if !moved {
			break
		}
	}
	return c
}

// holtWinters forecasts the next n values. A season below 2 is none. The
// smoothing parameters are the ones that fit best.
func holtWinters(x []float64, n, season int) []float64 {
	m := max(season, 1)
	if len(x) < max(2*m, 3) || !allFinite(x) {
		return nil
	}
	start := mean(x[:m])
	slope := (mean(x[m:2*m]) - start) / float64(m)
	grid := []float64{0.05, 0.1, 0.2, 0.35, 0.5, 0.7, 0.9, 1}
	seasonal := grid
	if m == 1 {
		seasonal = grid[:1]
	}
	best := math.Inf(1)
	var out []float64
	for _, a := range grid {
		for _, b := range grid {
			for _, g := range seasonal {
				l, t, e := start, slope, 0.0
				s := each(x[:m], func(v float64) float64 { return v - start })
				for i := m; i < len(x); i++ {
					k, old := i%m, l
					e += (x[i] - (l + t + s[k])) * (x[i] - (l + t + s[k]))
					l = a*(x[i]-s[k]) + (1-a)*(l+t)
					t = b*(l-old) + (1-b)*t
					if m > 1 {
						s[k] = g*(x[i]-l) + (1-g)*s[k]
					}
				}
				if e < best {
					best, out = e, make([]float64, n)
					for h := range out {
						out[h] = l + float64(h+1)*t + s[(len(x)+h)%m]
					}
				}
			}
		}
	}
	return out
}

// metric runs g on the pairs without missing values.
func metric(g func(y, p []float64) any) func(a args) any {
	return func(a args) any {
		y, p, ok := pairs(a.vec(0), a.vec(1))
		if !ok || len(y) == 0 {
			return nil
		}
		return g(y, p)
	}
}

func pairs(x, y []float64) (a, b []float64, ok bool) {
	if len(x) != len(y) {
		return nil, nil, false
	}
	for i := range x {
		if finite(x[i]) && finite(y[i]) {
			a, b = append(a, x[i]), append(b, y[i])
		}
	}
	return a, b, true
}

func onNumber(g func(x float64) float64) func(a args) any {
	return func(a args) any { return g(a.num(0)) }
}

func init() {
	add("neural network",
		f("sigmoid(x)", "1 / (1 + e^-x)", onNumber(Sigmoid)),
		f("relu(x)", "max(x, 0)", onNumber(func(x float64) float64 { return max(x, 0) })),
		f("leaky_relu(x, slope=0.01)", "x, or slope * x below 0", func(a args) any {
			if a.num(0) > 0 {
				return a.num(0)
			}
			return a.num(0) * a.num(1)
		}),
		f("elu(x, alpha=1)", "Exponential linear unit", func(a args) any {
			if a.num(0) > 0 {
				return a.num(0)
			}
			return a.num(1) * math.Expm1(a.num(0))
		}),
		f("gelu(x)", "Gaussian error linear unit (tanh form)", onNumber(func(x float64) float64 {
			return 0.5 * x * (1 + math.Tanh(math.Sqrt(2/math.Pi)*(x+0.044715*x*x*x)))
		})),
		f("swish(x)", "x * sigmoid(x)", onNumber(func(x float64) float64 { return x * Sigmoid(x) })),
		f("softplus(x)", "ln(1 + e^x)", onNumber(Softplus)),
		f("softmax(x[])", "Probabilities that add up to 1", func(a args) any {
			if len(a.vec(0)) == 0 {
				return nil
			}
			m := slices.Max(a.vec(0))
			e := each(a.vec(0), func(v float64) float64 { return math.Exp(v - m) })
			s := sum(e)
			return each(e, func(v float64) float64 { return v / s })
		}),
		f("dense_layer(weights[][], x[], bias[])", "W x + b, one layer of a neural network", func(a args) any {
			w, x, b := a.mat(0), a.vec(1), a.vec(2)
			if len(w) != len(b) || slices.ContainsFunc(w, func(r []float64) bool { return len(r) != len(x) }) {
				return nil
			}
			y := multiply(w, x)
			for i := range y {
				y[i] += b[i]
			}
			return y
		}),
	)
	add("machine learning",
		f("standardize(x[])", "Mean 0 and standard deviation 1", func(a args) any {
			x := a.vec(0)
			if len(x) < 2 {
				return nil
			}
			m, s := mean(x), math.Sqrt(variance(x))
			return each(x, func(v float64) float64 { return (v - m) / s })
		}),
		f("min_max_scale(x[])", "Scaled to 0..1", func(a args) any {
			lo, hi := bounds(a.vec(0))
			return each(a.vec(0), func(v float64) float64 { return (v - lo) / (hi - lo) })
		}),
		f("one_hot(class, classes)", "Class (from 1) as an array of 0 and 1", func(a args) any {
			c, n := a.num(0), a.num(1)
			if !between(n, 1, 10_000) || !between(c, 1, n) {
				return nil
			}
			v := make([]float64, int(n))
			v[int(c)-1] = 1
			return v
		}),
		f("kmeans(rows[][], k)", "Centres of k clusters, one per row", func(a args) any {
			m := complete(a.mat(0))
			if !between(a.num(1), 1, float64(len(m))) {
				return nil
			}
			return matrix(KMeans(m, int(a.num(1)), 100))
		}),
		f("nearest_cluster(x[], centres[][])", "Number (from 1) of the nearest centre", func(a args) any {
			if i := Nearest(a.vec(0), a.mat(1)); i >= 0 {
				return float64(i + 1)
			}
			return nil
		}),
		f("holt_winters(x[], n, season=0)", "Forecast of the next n values, with trend and season (values per cycle)", func(a args) any {
			if !between(a.num(1), 1, 10_000) || !between(a.num(2), 0, 10_000) {
				return nil
			}
			return vector(holtWinters(a.vec(0), int(a.num(1)), int(a.num(2))))
		}),
	)
	add("metric",
		f("mse(actual[], predicted[])", "Mean squared error", metric(func(y, p []float64) any { return MSE(y, p) })),
		f("rmse(actual[], predicted[])", "Root mean squared error", metric(func(y, p []float64) any { return math.Sqrt(MSE(y, p)) })),
		f("mae(actual[], predicted[])", "Mean absolute error", metric(func(y, p []float64) any { return MAE(y, p) })),
		f("r2_score(actual[], predicted[])", "Share of variance explained, 0 is no better than the mean", metric(func(y, p []float64) any { return R2(y, p) })),
		f("huber_loss(actual[], predicted[], delta=1)", "Squared near 0, linear beyond delta", func(a args) any {
			d := a.num(2)
			return metric(func(y, p []float64) any {
				return average(y, p, func(y, p float64) float64 {
					if e := math.Abs(y - p); e > d {
						return d * (e - d/2)
					}
					return (y - p) * (y - p) / 2
				})
			})(a)
		}),
		f("log_loss(actual[], probability[])", "Cross-entropy for the classes 0 and 1", metric(func(y, p []float64) any { return LogLoss(y, p) })),
		f("accuracy(actual[], predicted[])", "Share classified correctly (threshold 0.5)", metric(func(y, p []float64) any {
			tp, _, tn, _ := Confusion(y, p)
			return (tp + tn) / float64(len(y))
		})),
		f("precision_score(actual[], predicted[])", "Predicted positives that are positive", metric(func(y, p []float64) any {
			tp, fp, _, _ := Confusion(y, p)
			return tp / (tp + fp)
		})),
		f("recall_score(actual[], predicted[])", "Positives that were found", metric(func(y, p []float64) any {
			tp, _, _, fn := Confusion(y, p)
			return tp / (tp + fn)
		})),
		f("f1_score(actual[], predicted[])", "Harmonic mean of precision and recall", metric(func(y, p []float64) any {
			tp, fp, _, fn := Confusion(y, p)
			return 2 * tp / (2*tp + fp + fn)
		})),
		f("auc(actual[], score[])", "Area under the ROC curve, 0.5 is guessing", metric(func(y, p []float64) any { return AUC(y, p) })),
		f("confusion_matrix(actual[], predicted[])", "[[TN, FP], [FN, TP]]", metric(func(y, p []float64) any {
			tp, fp, tn, fn := Confusion(y, p)
			return [][]float64{{tn, fp}, {fn, tp}}
		})),
	)
}

// Softplus is ln(1 + e^x).
func Softplus(x float64) float64 { return max(x, 0) + math.Log1p(math.Exp(-math.Abs(x))) }

// ranks from 1, ties share their mean rank.
func ranks(x []float64) []float64 {
	i := make([]int, len(x))
	for k := range i {
		i[k] = k
	}
	slices.SortStableFunc(i, func(a, b int) int { return cmp.Compare(x[a], x[b]) })
	r := make([]float64, len(x))
	for k := 0; k < len(i); {
		j := k
		for j < len(i) && x[i[j]] == x[i[k]] {
			j++
		}
		for _, m := range i[k:j] {
			r[m] = float64(k+1+j) / 2
		}
		k = j
	}
	return r
}
