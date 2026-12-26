package analysis

import (
	"cmp"
	"math"
	"slices"
	"time"
)

func sorted(x []float64) []float64 {
	v := slices.Clone(x)
	slices.Sort(v)
	return v
}

// quantile of sorted values, on the line between neighbours as in NumPy.
func quantile(v []float64, q float64) float64 {
	i := q * float64(len(v)-1)
	lo, hi := v[int(math.Floor(i))], v[int(math.Ceil(i))]
	return lo + (hi-lo)*(i-math.Floor(i))
}

// moment is the k-th central moment.
func moment(x []float64, k float64) float64 {
	m := mean(x)
	return mean(each(x, func(v float64) float64 { return math.Pow(v-m, k) }))
}

func variance(x []float64) float64 {
	m := mean(x)
	s := 0.0
	for _, v := range x {
		s += (v - m) * (v - m)
	}
	return s / float64(len(x)-1)
}

func bounds(x []float64) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, v := range x {
		if !math.IsNaN(v) {
			lo, hi = min(lo, v), max(hi, v)
		}
	}
	return lo, hi
}

// constant is true when all values are the same, up to rounding.
func constant(x []float64) bool {
	lo, hi := bounds(x)
	return hi-lo <= 1e-12*max(math.Abs(lo), math.Abs(hi))
}

// skewness of a sample, as in pandas and Excel. NaN without variance.
func skewness(x []float64) float64 {
	n := float64(len(x))
	if n < 3 || constant(x) {
		return math.NaN()
	}
	return moment(x, 3) / math.Pow(moment(x, 2), 1.5) * math.Sqrt(n*(n-1)) / (n - 2)
}

// kurtosis is the excess kurtosis of a sample, as in pandas and Excel.
func kurtosis(x []float64) float64 {
	n := float64(len(x))
	if n < 4 || constant(x) {
		return math.NaN()
	}
	g := moment(x, 4)/math.Pow(moment(x, 2), 2) - 3
	return (n - 1) / ((n - 2) * (n - 3)) * ((n+1)*g + 6)
}

// deviation is the sample standard deviation, NaN for one value.
func deviation(x []float64) float64 {
	if len(x) < 2 {
		return math.NaN()
	}
	return math.Sqrt(variance(x))
}

// outliers are more than k interquartile ranges outside the quartiles.
func outliers(v []float64, k float64) (n float64) {
	a, b := quantile(v, 0.25), quantile(v, 0.75)
	for _, x := range v {
		n += flag(x < a-k*(b-a) || x > b+k*(b-a))
	}
	return n
}

// known returns the values that aren't missing.
func known(x []float64) []float64 {
	return slices.DeleteFunc(slices.Clone(x), func(v float64) bool { return !finite(v) })
}

// sample runs g on the known values, there is at least one.
func sample(g func(x []float64, a args) any) func(a args) any {
	return func(a args) any {
		x := known(a.vec(0))
		if len(x) == 0 {
			return nil
		}
		return g(x, a)
	}
}

// cut sorts the values and returns how many are in a share at each end.
func cut(x []float64, share float64) ([]float64, int, bool) {
	return sorted(x), int(float64(len(x)) * share), share >= 0 && share < 0.5
}

type tick struct {
	time  int64
	value float64
}

// ordered runs g on the known values in the order of time.
func ordered(g func(v []tick, a args) any) func(a args) any {
	return func(a args) any {
		var v []tick
		for i, t := range a.times(1) {
			if t != noTime && finite(a.vec(0)[i]) {
				v = append(v, tick{t, a.vec(0)[i]})
			}
		}
		if len(v) == 0 {
			return nil
		}
		slices.SortStableFunc(v, func(a, b tick) int { return cmp.Compare(a.time, b.time) })
		return g(v, a)
	}
}

// area under the line through the points, in value x seconds, and its length.
func area(v []tick) (s, seconds float64) {
	for i := 1; i < len(v); i++ {
		s += (v[i].value + v[i-1].value) / 2 * float64(v[i].time-v[i-1].time) / 1e9
	}
	return s, float64(v[len(v)-1].time-v[0].time) / 1e9
}

// pick returns the first of the points for which no other is better.
func pick(better func(a, b tick) bool) func(a args) any {
	return ordered(func(v []tick, _ args) any {
		best := v[0]
		for _, t := range v {
			if better(t, best) {
				best = t
			}
		}
		return map[string]any{"value": best.value, "time": time.Unix(0, best.time).UTC().Format(time.RFC3339Nano)}
	})
}

func since(t []int64, i, j int) float64 {
	if t[i] == noTime || t[j] == noTime {
		return math.NaN()
	}
	return float64(t[j]-t[i]) / 1e9
}

// steps returns g(previous known value, value), missing for others.
func steps(x []float64, g func(i, j int) float64) []float64 {
	out, last := make([]float64, len(x)), -1
	for j, v := range x {
		out[j] = math.NaN()
		if !finite(v) {
			continue
		}
		if last >= 0 {
			out[j] = g(last, j)
		}
		last = j
	}
	return out
}

func rate(a args) func(i, j int) float64 {
	x, t := a.vec(0), a.times(1)
	return func(i, j int) float64 {
		if d := since(t, i, j); d > 0 {
			return (x[j] - x[i]) / d * a.num(2)
		}
		return math.NaN()
	}
}

func rising(v float64) float64 {
	if v >= 0 {
		return v
	}
	return math.NaN()
}

// total is the running sum of g(previous known value, value).
func total(x []float64, g func(last, v float64) float64) []float64 {
	last, s := math.NaN(), 0.0
	return each(x, func(v float64) float64 {
		if !finite(v) {
			return math.NaN()
		}
		s += g(last, v)
		last = v
		return s
	})
}

func init() {
	add("descriptive statistics",
		f("describe(x[])", "All in one: count, missing, distinct, zeros, mean, stddev, min, p01, p25, median, p75, p99, max, skewness, kurtosis, outliers", func(a args) any {
			v := sorted(known(a.vec(0)))
			out := map[string]any{"count": float64(len(v)), "missing": float64(len(a.vec(0)) - len(v)), "distinct": 0.0, "zeros": 0.0}
			if len(v) == 0 {
				return out
			}
			distinct, zeros := 0.0, 0.0
			for i, x := range v {
				distinct += flag(i == 0 || x != v[i-1])
				zeros += flag(x == 0)
			}
			out["distinct"], out["zeros"], out["mean"], out["stddev"] = distinct, zeros, mean(v), deviation(v)
			for name, q := range map[string]float64{"min": 0, "p01": 0.01, "p25": 0.25, "median": 0.5, "p75": 0.75, "p99": 0.99, "max": 1} {
				out[name] = quantile(v, q)
			}
			out["skewness"], out["kurtosis"], out["outliers"] = skewness(v), kurtosis(v), outliers(v, 1.5)
			return out
		}),
		f("skewness(x[])", "Asymmetry, above 0 is a long tail of high values", sample(func(x []float64, _ args) any { return skewness(x) })),
		f("excess_kurtosis(x[])", "Above 0 there are more extreme values than in a normal distribution", sample(func(x []float64, _ args) any { return kurtosis(x) })),
		f("jarque_bera(x[])", "Test of a normal distribution, above 6 is unlikely to be normal", sample(func(x []float64, _ args) any {
			if constant(x) {
				return nil
			}
			g, k := moment(x, 3)/math.Pow(moment(x, 2), 1.5), moment(x, 4)/math.Pow(moment(x, 2), 2)-3
			return float64(len(x)) / 6 * (g*g + k*k/4)
		})),
		f("iqr(x[])", "Range of the middle half", sample(func(x []float64, _ args) any {
			v := sorted(x)
			return quantile(v, 0.75) - quantile(v, 0.25)
		})),
		f("median_abs_dev(x[])", "Median distance from the median", sample(func(x []float64, _ args) any {
			m := quantile(sorted(x), 0.5)
			return quantile(sorted(each(x, func(v float64) float64 { return math.Abs(v - m) })), 0.5)
		})),
		f("coef_variation(x[])", "Standard deviation / mean", sample(func(x []float64, _ args) any { return deviation(x) / math.Abs(mean(x)) })),
		f("std_error(x[])", "Standard error of the mean", sample(func(x []float64, _ args) any { return deviation(x) / math.Sqrt(float64(len(x))) })),
		f("trimmed_mean(x[], share=0.1)", "Mean without the lowest and highest share", sample(func(x []float64, a args) any {
			v, k, ok := cut(x, a.num(1))
			if !ok {
				return nil
			}
			return mean(v[k : len(v)-k])
		})),
		f("winsorized_mean(x[], share=0.1)", "Mean with the lowest and highest share pulled in", sample(func(x []float64, a args) any {
			v, k, ok := cut(x, a.num(1))
			if !ok {
				return nil
			}
			return mean(each(v, func(x float64) float64 { return min(max(x, v[k]), v[len(v)-1-k]) }))
		})),
		f("geometric_mean(x[])", "n-th root of the product, null unless all are positive", sample(func(x []float64, _ args) any {
			if slices.Min(x) <= 0 {
				return nil
			}
			return math.Exp(mean(each(x, math.Log)))
		})),
		f("harmonic_mean(x[])", "n / sum(1/x), null unless all are positive", sample(func(x []float64, _ args) any {
			if slices.Min(x) <= 0 {
				return nil
			}
			return 1 / mean(each(x, func(v float64) float64 { return 1 / v }))
		})),
		f("gini(x[])", "Concentration, 0 is all equal and near 1 one has everything", sample(func(x []float64, _ args) any {
			v, n, s := sorted(x), float64(len(x)), 0.0
			if v[0] < 0 {
				return nil
			}
			for i, x := range v {
				s += (2*float64(i+1) - n - 1) * x
			}
			return s / (n * sum(v))
		})),
		f("histogram_entropy(x[], bins=20)", "Entropy of a histogram, 0 (one bin) to 1 (even)", sample(func(x []float64, a args) any {
			b := math.Floor(a.num(1))
			if !between(b, 2, 10_000) {
				return nil
			}
			if constant(x) {
				return 0.0
			}
			lo, hi := bounds(x)
			count := make([]float64, int(b))
			for _, v := range x {
				count[int(min((v-lo)/(hi-lo)*b, b-1))]++
			}
			s := 0.0
			for _, c := range count {
				if c /= float64(len(x)); c > 0 {
					s -= c * math.Log(c)
				}
			}
			return s / math.Log(b)
		})),
		f("outlier_count(x[], k=1.5)", "Values more than k interquartile ranges outside the quartiles", sample(func(x []float64, a args) any {
			return outliers(sorted(x), a.num(1))
		})),
		f("zero_share(x[])", "Share of values that are 0", sample(func(x []float64, _ args) any {
			return mean(each(x, func(v float64) float64 { return flag(v == 0) }))
		})),
		f("missing_share(x[])", "Share of values that are null", func(a args) any {
			return 1 - float64(len(known(a.vec(0))))/float64(len(a.vec(0)))
		}),
		f("is_constant(x[])", "1 if there is no variance, else 0", sample(func(x []float64, _ args) any { return flag(constant(x)) })),
		f("mode(x[])", "Most frequent value, the smallest if there are several", sample(func(x []float64, _ args) any {
			v := sorted(x)
			best, most, n := v[0], 0, 0
			for i, x := range v {
				if i > 0 && x == v[i-1] {
					n++
				} else {
					n = 1
				}
				if n > most {
					best, most = x, n
				}
			}
			return best
		})),
		f("spread(x[])", "Largest - smallest", sample(func(x []float64, _ args) any {
			lo, hi := bounds(x)
			return hi - lo
		})),
	)
	add("time series",
		f("integral(x[], time[], unit=1)", "Area under the line, per unit seconds", ordered(func(v []tick, a args) any {
			s, _ := area(v)
			return s / a.num(2)
		})),
		f("time_weighted_avg(x[], time[])", "Average weighted by how long each value lasts", ordered(func(v []tick, _ args) any {
			s, d := area(v)
			if d > 0 {
				return s / d
			}
			for _, t := range v {
				s += t.value
			}
			return s / float64(len(v))
		})),
		f("selector_first(x[], time[])", "Earliest point: its value and time", pick(func(a, b tick) bool { return a.time < b.time })),
		f("selector_last(x[], time[])", "Latest point: its value and time", pick(func(a, b tick) bool { return a.time >= b.time })),
		f("selector_min(x[], time[])", "Lowest point: its value and time", pick(func(a, b tick) bool { return a.value < b.value })),
		f("selector_max(x[], time[])", "Highest point: its value and time", pick(func(a, b tick) bool { return a.value > b.value })),
		f("derivative(x[], time[], unit=1)", "Change per unit seconds (86400 is per day)", func(a args) any { return steps(a.vec(0), rate(a)) }),
		f("non_negative_derivative(x[], time[], unit=1)", "derivative, null where the value falls", func(a args) any {
			r := rate(a)
			return steps(a.vec(0), func(i, j int) float64 { return rising(r(i, j)) })
		}),
		f("difference(x[])", "Change from the previous value", func(a args) any {
			return steps(a.vec(0), func(i, j int) float64 { return a.vec(0)[j] - a.vec(0)[i] })
		}),
		f("non_negative_difference(x[])", "difference, null where the value falls", func(a args) any {
			return steps(a.vec(0), func(i, j int) float64 { return rising(a.vec(0)[j] - a.vec(0)[i]) })
		}),
		f("elapsed(time[], unit=1)", "Time since the previous row, in units of unit seconds", func(a args) any {
			t := a.times(0)
			out := make([]float64, len(t))
			for i := range t {
				out[i] = math.NaN()
				if i > 0 {
					out[i] = since(t, i-1, i) / a.num(1)
				}
			}
			return out
		}),
		f("cumulative_sum(x[])", "Running total", func(a args) any {
			return total(a.vec(0), func(_, v float64) float64 { return v })
		}),
		f("increase(x[])", "Running total of a counter that may restart at 0", func(a args) any {
			return total(a.vec(0), func(last, v float64) float64 {
				switch {
				case math.IsNaN(last):
					return 0
				case v < last:
					return v
				}
				return v - last
			})
		}),
		f("moving_average(x[], n=5)", "Mean of the last n values", func(a args) any {
			n := a.num(1)
			if !(n >= 1) {
				return nil
			}
			var w []float64
			return each(a.vec(0), func(v float64) float64 {
				if !finite(v) {
					return math.NaN()
				}
				if w = append(w, v); float64(len(w)) < math.Floor(n) {
					return math.NaN()
				}
				w = w[len(w)-int(n):]
				return mean(w)
			})
		}),
		f("state_count(x[])", "Rows in a row for which a condition (true or 1) holds, else -1", func(a args) any {
			n := 0.0
			return each(a.vec(0), func(v float64) float64 {
				if !finite(v) || v == 0 {
					n = 0
					return -1
				}
				n++
				return n
			})
		}),
		f("state_duration(x[], time[], unit=1)", "How long a condition (true or 1) has held, in units of unit seconds, else -1", func(a args) any {
			start, out := -1, make([]float64, len(a.vec(0)))
			for i, v := range a.vec(0) {
				if !finite(v) || v == 0 {
					start, out[i] = -1, -1
					continue
				}
				if start < 0 {
					start = i
				}
				out[i] = since(a.times(1), start, i) / a.num(2)
			}
			return out
		}),
		f("locf(x[])", "Fill null with the last value before it", func(a args) any {
			last := math.NaN()
			return each(a.vec(0), func(v float64) float64 {
				if finite(v) {
					last = v
				}
				return last
			})
		}),
		f("interpolate(x[], time[])", "Fill null on the line between its neighbours", func(a args) any {
			x, t := a.vec(0), a.times(1)
			out := each(x, func(v float64) float64 {
				if finite(v) {
					return v
				}
				return math.NaN()
			})
			steps(x, func(i, j int) float64 {
				for k := i + 1; k < j; k++ {
					if d := since(t, i, j); d > 0 {
						out[k] = x[i] + (x[j]-x[i])*since(t, i, k)/d
					}
				}
				return 0
			})
			return out
		}),
	)
}
