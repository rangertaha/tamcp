package analysis

import (
	"math"
	"slices"
	"sort"
	"strings"

	"gonum.org/v1/gonum/mathext"
	"gonum.org/v1/gonum/stat/distuv"
)

func positive(v ...float64) bool {
	return !slices.ContainsFunc(v, func(x float64) bool { return !(x > 0) || math.IsInf(x, 0) })
}

func whole(x float64) bool { return x == math.Trunc(x) && finite(x) }

// when guards a distribution against parameters it doesn't have.
func when(ok bool, g func() float64) any {
	if !ok {
		return nil
	}
	return g()
}

func normal(a args) distuv.Normal { return distuv.Normal{Mu: a.num(1), Sigma: a.num(2)} }

func student(df float64) distuv.StudentsT { return distuv.StudentsT{Sigma: 1, Nu: df} }

func gammaCDF(x, shape, rate float64) float64 {
	if x <= 0 {
		return 0
	}
	return mathext.GammaIncReg(shape, rate*x)
}

func betaCDF(x, a, b float64) float64 { return mathext.RegIncBeta(a, b, min(max(x, 0), 1)) }

func logBinomial(n, k float64) float64 {
	a, _ := math.Lgamma(n + 1)
	b, _ := math.Lgamma(k + 1)
	c, _ := math.Lgamma(n - k + 1)
	return a - b - c
}

// tail probabilities, also exact when they are very small

func tTail(t, df float64) float64 { return mathext.RegIncBeta(df/2, 0.5, df/(df+t*t)) } // both sides

func chi2Tail(x, df float64) float64 { return mathext.GammaIncRegComp(df/2, x/2) }

func fTail(x, a, b float64) float64 { return mathext.RegIncBeta(b/2, a/2, b/(b+a*x)) }

func zTail(z float64) float64 { return math.Erfc(math.Abs(z) / math.Sqrt2) } // both sides

// tested returns [statistic, p-value].
func tested(s float64, p func() float64) any {
	if !finite(s) {
		return nil
	}
	return out(s, min(max(p(), 0), 1))
}

func correlation(x, y []float64) float64 {
	a, b, s := mean(x), mean(y), 0.0
	for i := range x {
		s += (x[i] - a) * (y[i] - b)
	}
	return s / (float64(len(x)-1) * math.Sqrt(variance(x)*variance(y)))
}

// two runs g on pairs without missing values, at least three.
func two(g func(x, y []float64) any) func(a args) any {
	return func(a args) any {
		x, y, ok := pairs(a.vec(0), a.vec(1))
		if !ok || len(x) < 3 {
			return nil
		}
		return g(x, y)
	}
}

// samples runs g on the known values of two samples with at least n values.
func samples(n int, g func(x, y []float64) any) func(a args) any {
	return func(a args) any {
		x, y := known(a.vec(0)), known(a.vec(1))
		if len(x) < n || len(y) < n {
			return nil
		}
		return g(x, y)
	}
}

// autocorrelation at the lags 1..n, nil without variance.
func autocorrelation(x []float64, n float64) []float64 {
	if !between(n, 1, 10_000) || float64(len(x)) <= math.Floor(n)+1 || constant(x) {
		return nil
	}
	m := mean(x)
	d := each(x, func(v float64) float64 { return v - m })
	out := make([]float64, int(n))
	for k := range out {
		out[k] = dot(d[k+1:], d) / dot(d, d)
	}
	return out
}

type option struct {
	spot, strike, years, rate, volatility float64
	call                                  bool
}

func (o option) valid() bool {
	return positive(o.spot, o.strike, o.years, o.volatility) && finite(o.rate)
}

func (o option) d() (d1, d2 float64) {
	w := o.volatility * math.Sqrt(o.years)
	d1 = (math.Log(o.spot/o.strike) + (o.rate+o.volatility*o.volatility/2)*o.years) / w
	return d1, d1 - w
}

// sign is 1 for a call and -1 for a put.
func (o option) sign() float64 {
	if o.call {
		return 1
	}
	return -1
}

func (o option) discounted() float64 { return o.strike * math.Exp(-o.rate*o.years) }

func (o option) price() float64 {
	d1, d2 := o.d()
	s, n := o.sign(), distuv.UnitNormal
	return s * (o.spot*n.CDF(s*d1) - o.discounted()*n.CDF(s*d2))
}

func (o option) greeks() []float64 {
	d1, d2 := o.d()
	s, q, n := o.sign(), math.Sqrt(o.years), distuv.UnitNormal
	return []float64{
		s * n.CDF(s*d1),
		n.Prob(d1) / (o.spot * o.volatility * q),
		o.spot * n.Prob(d1) * q / 100,
		(-o.spot*n.Prob(d1)*o.volatility/(2*q) - s*o.rate*o.discounted()*n.CDF(s*d2)) / 365,
		s * o.discounted() * o.years * n.CDF(s*d2) / 100,
	}
}

// callOrPut is not ok for another type.
func callOrPut(s string) (call, ok bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "c", "call":
		return true, true
	case "p", "put":
		return false, true
	}
	return false, false
}

func init() {
	add("probability",
		f("normal_pdf(x, mean=0, sd=1)", "Density of the normal distribution", func(a args) any {
			return when(positive(a.num(2)), func() float64 { return normal(a).Prob(a.num(0)) })
		}),
		f("normal_cdf(x, mean=0, sd=1)", "Probability of a value up to x", func(a args) any {
			return when(positive(a.num(2)), func() float64 { return normal(a).CDF(a.num(0)) })
		}),
		f("normal_quantile(p, mean=0, sd=1)", "Value below which a share p lies, 1.96 for 0.975", func(a args) any {
			return when(positive(a.num(2), a.num(0), 1-a.num(0)), func() float64 { return normal(a).Quantile(a.num(0)) })
		}),
		f("lognormal_pdf(x, mu, sigma)", "Density, mu and sigma are of ln(x)", func(a args) any {
			return when(positive(a.num(2)), func() float64 {
				if a.num(0) <= 0 {
					return 0
				}
				return distuv.LogNormal{Mu: a.num(1), Sigma: a.num(2)}.Prob(a.num(0))
			})
		}),
		f("lognormal_cdf(x, mu, sigma)", "Probability of a value up to x", func(a args) any {
			return when(positive(a.num(2)), func() float64 { return normal(a).CDF(math.Log(max(a.num(0), 0))) })
		}),
		f("t_pdf(x, df)", "Density of Student's t", func(a args) any {
			return when(positive(a.num(1)), func() float64 { return student(a.num(1)).Prob(a.num(0)) })
		}),
		f("t_cdf(x, df)", "Probability of a value up to x", func(a args) any {
			return when(positive(a.num(1)), func() float64 {
				if a.num(0) < 0 {
					return tTail(a.num(0), a.num(1)) / 2
				}
				return 1 - tTail(a.num(0), a.num(1))/2
			})
		}),
		f("t_quantile(p, df)", "Quantile of Student's t", func(a args) any {
			return when(positive(a.num(1), a.num(0), 1-a.num(0)), func() float64 { return student(a.num(1)).Quantile(a.num(0)) })
		}),
		f("chi2_cdf(x, df)", "Chi-squared: probability of a value up to x", func(a args) any {
			return when(positive(a.num(1)), func() float64 { return gammaCDF(a.num(0), a.num(1)/2, 0.5) })
		}),
		f("chi2_quantile(p, df)", "Quantile of chi-squared", func(a args) any {
			return when(positive(a.num(1), a.num(0), 1-a.num(0)), func() float64 { return 2 * mathext.GammaIncRegInv(a.num(1)/2, a.num(0)) })
		}),
		f("f_cdf(x, df1, df2)", "F distribution: probability of a value up to x", func(a args) any {
			return when(positive(a.num(1), a.num(2)), func() float64 {
				x := max(a.num(0), 0) * a.num(1)
				return betaCDF(x/(x+a.num(2)), a.num(1)/2, a.num(2)/2)
			})
		}),
		f("exponential_pdf(x, rate)", "Density of the exponential distribution", func(a args) any {
			return when(positive(a.num(1)), func() float64 {
				if a.num(0) < 0 {
					return 0
				}
				return a.num(1) * math.Exp(-a.num(1)*a.num(0))
			})
		}),
		f("exponential_cdf(x, rate)", "Probability of a value up to x", func(a args) any {
			return when(positive(a.num(1)), func() float64 { return -math.Expm1(-a.num(1) * max(a.num(0), 0)) })
		}),
		f("gamma_cdf(x, shape, rate)", "Gamma distribution: probability of a value up to x", func(a args) any {
			return when(positive(a.num(1), a.num(2)), func() float64 { return gammaCDF(a.num(0), a.num(1), a.num(2)) })
		}),
		f("beta_cdf(x, a, b)", "Beta distribution: probability of a value up to x", func(a args) any {
			return when(positive(a.num(1), a.num(2)), func() float64 { return betaCDF(a.num(0), a.num(1), a.num(2)) })
		}),
		f("binomial_pmf(k, n, p)", "Chance of exactly k successes in n tries", func(a args) any {
			k, n, p := a.num(0), a.num(1), a.num(2)
			return when(whole(n) && between(n, 0, 1e15) && between(p, 0, 1), func() float64 {
				switch {
				case !whole(k) || !between(k, 0, n):
					return 0
				case p == 0:
					return flag(k == 0)
				case p == 1:
					return flag(k == n)
				}
				return math.Exp(logBinomial(n, k) + k*math.Log(p) + (n-k)*math.Log1p(-p))
			})
		}),
		f("binomial_cdf(k, n, p)", "Chance of at most k successes in n tries", func(a args) any {
			k, n, p := math.Floor(a.num(0)), a.num(1), a.num(2)
			return when(whole(n) && between(n, 0, 1e15) && between(p, 0, 1), func() float64 {
				if k < 0 || k >= n {
					return flag(k >= n)
				}
				return mathext.RegIncBeta(n-k, k+1, 1-p)
			})
		}),
		f("poisson_pmf(k, rate)", "Chance of exactly k events", func(a args) any {
			k, r := a.num(0), a.num(1)
			return when(positive(r), func() float64 {
				if !whole(k) || k < 0 {
					return 0
				}
				g, _ := math.Lgamma(k + 1)
				return math.Exp(k*math.Log(r) - r - g)
			})
		}),
		f("poisson_cdf(k, rate)", "Chance of at most k events", func(a args) any {
			return when(positive(a.num(1)), func() float64 {
				if a.num(0) < 0 {
					return 0
				}
				return mathext.GammaIncRegComp(math.Floor(a.num(0))+1, a.num(1))
			})
		}),
		f("combinations(n, k)", "Ways to choose k of n", func(a args) any {
			n, k := a.num(0), a.num(1)
			return when(whole(n) && whole(k) && n >= 0 && min(k, n-k) <= 100_000, func() float64 {
				if k < 0 || k > n {
					return 0
				}
				c := 1.0
				for i := range int(min(k, n-k)) {
					c = math.Round(c * (n - float64(i)) / float64(i+1))
				}
				return c
			})
		}),
		f("permutations(n, k)", "Ways to arrange k of n", func(a args) any {
			n, k := a.num(0), a.num(1)
			return when(whole(n) && whole(k) && n >= 0 && k <= 100_000, func() float64 {
				if k < 0 || k > n {
					return 0
				}
				c := 1.0
				for i := range int(k) {
					c *= n - float64(i)
				}
				return c
			})
		}),
		f("gamma_function(x)", "Gamma function, (n-1)! for whole n", onNumber(math.Gamma)),
		f("ln_gamma(x)", "Logarithm of the gamma function", func(a args) any {
			return when(a.num(0) > 0, func() float64 { v, _ := math.Lgamma(a.num(0)); return v })
		}),
		f("beta_function(a, b)", "Beta function", func(a args) any {
			return when(positive(a.num(0), a.num(1)), func() float64 { return mathext.Beta(a.num(0), a.num(1)) })
		}),
		f("erf(x)", "Error function", onNumber(math.Erf)),
		f("bayes(prior, true_positive, false_positive)", "Probability after a positive result", func(a args) any {
			p, t, u := a.num(0), a.num(1), a.num(2)
			return when(between(p, 0, 1) && between(t, 0, 1) && between(u, 0, 1), func() float64 { return p * t / (p*t + (1-p)*u) })
		}),
	)
	add("statistical test",
		f("mean_interval(x[], confidence=0.95)", "Confidence interval of the mean: [low, high]", func(a args) any {
			x, c := known(a.vec(0)), a.num(1)
			if len(x) < 2 || !positive(c, 1-c) {
				return nil
			}
			n := float64(len(x))
			e := student(n-1).Quantile(0.5+c/2) * math.Sqrt(variance(x)/n)
			return out(mean(x)-e, mean(x)+e)
		}),
		f("t_test(x[], mean=0)", "Is the mean different? [t, p-value]", func(a args) any {
			x := known(a.vec(0))
			if len(x) < 2 {
				return nil
			}
			n := float64(len(x))
			t := (mean(x) - a.num(1)) / math.Sqrt(variance(x)/n)
			return tested(t, func() float64 { return tTail(t, n-1) })
		}),
		f("t_test_2(x[], y[])", "Do two samples have different means? Welch's [t, p-value]", samples(2, func(x, y []float64) any {
			n, m := float64(len(x)), float64(len(y))
			p, q := variance(x)/n, variance(y)/m
			t := (mean(x) - mean(y)) / math.Sqrt(p+q)
			return tested(t, func() float64 { return tTail(t, (p+q)*(p+q)/(p*p/(n-1)+q*q/(m-1))) })
		})),
		f("corr_test(x[], y[])", "Pearson correlation: [r, p-value]", two(func(x, y []float64) any {
			r, df := correlation(x, y), float64(len(x)-2)
			return tested(r, func() float64 { return tTail(r*math.Sqrt(df/max(1-r*r, 1e-300)), df) })
		})),
		f("spearman(x[], y[])", "Rank correlation, -1 to 1", two(func(x, y []float64) any { return correlation(ranks(x), ranks(y)) })),
		f("kendall(x[], y[])", "Kendall's tau-b, -1 to 1 (at most 20000 pairs)", two(func(x, y []float64) any {
			if len(x) > 20_000 {
				return nil
			}
			sign := func(a, b float64) float64 { return flag(a > b) - flag(a < b) }
			s, tx, ty := 0.0, 0.0, 0.0
			for i := range x {
				for j := range i {
					p, q := sign(x[i], x[j]), sign(y[i], y[j])
					s += p * q
					tx += p * p
					ty += q * q
				}
			}
			return s / math.Sqrt(tx*ty)
		})),
		f("chi2_test(observed[], expected[])", "Do counts fit what is expected? [chi-squared, p-value]", func(a args) any {
			o, e, s := a.vec(0), a.vec(1), 0.0
			if len(o) != len(e) || len(o) < 2 || !positive(e...) {
				return nil
			}
			for i := range o {
				s += (o[i] - e[i]) * (o[i] - e[i]) / e[i]
			}
			return tested(s, func() float64 { return chi2Tail(s, float64(len(o)-1)) })
		}),
		f("independence_test(table[][])", "Are rows and columns of a table of counts independent? [chi-squared, p-value]", func(a args) any {
			m := complete(a.mat(0))
			if len(m) < 2 || len(m[0]) < 2 {
				return nil
			}
			c, n := each(colMeans(m), func(v float64) float64 { return v * float64(len(m)) }), 0.0
			for _, r := range m {
				n += sum(r)
			}
			s := 0.0
			for _, r := range m {
				for j, v := range r {
					e := sum(r) * c[j] / n
					s += (v - e) * (v - e) / e
				}
			}
			return tested(s, func() float64 { return chi2Tail(s, float64((len(m)-1)*(len(c)-1))) })
		}),
		f("anova(groups[][])", "Do groups (one per row) have different means? [F, p-value]", func(a args) any {
			var every []float64
			groups := make([][]float64, len(a.mat(0)))
			for i, r := range a.mat(0) {
				if groups[i] = known(r); len(groups[i]) == 0 {
					return nil
				}
				every = append(every, groups[i]...)
			}
			p, q := float64(len(groups)-1), float64(len(every)-len(groups))
			if p < 1 || q < 1 {
				return nil
			}
			between, within := 0.0, 0.0
			for _, g := range groups {
				m := mean(g)
				between += float64(len(g)) * (m - mean(every)) * (m - mean(every))
				for _, v := range g {
					within += (v - m) * (v - m)
				}
			}
			s := between / p / (within / q)
			return tested(s, func() float64 { return fTail(s, p, q) })
		}),
		f("mann_whitney(x[], y[])", "Does one sample tend to be larger, for any distribution? [U, p-value]", samples(2, func(x, y []float64) any {
			r := ranks(append(slices.Clone(x), y...))
			n, m, t := float64(len(x)), float64(len(y)), float64(len(r))
			u := sum(r[:len(x)]) - n*(n+1)/2
			// ties make the ranks vary less
			v := mean(each(r, func(r float64) float64 { return (r - (t+1)/2) * (r - (t+1)/2) }))
			z := max(math.Abs(u-n*m/2)-0.5, 0) / math.Sqrt(n*m*v/(t-1))
			return tested(u, func() float64 { return zTail(z) })
		})),
		f("ks_test(x[], y[])", "Do two samples have the same distribution? Kolmogorov-Smirnov [D, p-value]", samples(1, func(x, y []float64) any {
			x, y = sorted(x), sorted(y)
			n, m := float64(len(x)), float64(len(y))
			share := func(x []float64, v float64) float64 {
				return float64(sort.Search(len(x), func(i int) bool { return x[i] > v })) / float64(len(x))
			}
			d := 0.0
			for _, v := range append(slices.Clone(x), y...) {
				d = max(d, math.Abs(share(x, v)-share(y, v)))
			}
			e := math.Sqrt(n * m / (n + m))
			l := (e + 0.12 + 0.11/e) * d
			return tested(d, func() float64 {
				if l < 0.2 {
					return 1
				}
				s, sign := 0.0, 2.0
				for k := 1.0; k <= 100; k++ {
					s += sign * math.Exp(-2*k*k*l*l)
					sign = -sign
				}
				return s
			})
		})),
		f("autocorrelation(x[], lags=10)", "Correlation with itself 1, 2, ... steps earlier", func(a args) any {
			return vector(autocorrelation(known(a.vec(0)), a.num(1)))
		}),
		f("ljung_box(x[], lags=10)", "Is there any autocorrelation? [Q, p-value]", func(a args) any {
			x := known(a.vec(0))
			r := autocorrelation(x, a.num(1))
			if r == nil {
				return nil
			}
			n, s := float64(len(x)), 0.0
			for i, v := range r {
				s += v * v / (n - float64(i+1))
			}
			q := n * (n + 2) * s
			return tested(q, func() float64 { return chi2Tail(q, float64(len(r))) })
		}),
		f("dickey_fuller(x[])", "Test for a unit root (no lags, with a constant), below -2.86 the series is stationary at 5%", func(a args) any {
			x := known(a.vec(0))
			if len(x) < 10 {
				return nil
			}
			l := x[:len(x)-1]
			d := zip(x[1:], l, func(a, b float64) float64 { return a - b }).([]float64)
			ml, md, sxx, sxy, rss := mean(l), mean(d), 0.0, 0.0, 0.0
			for i := range l {
				sxx += (l[i] - ml) * (l[i] - ml)
				sxy += (l[i] - ml) * (d[i] - md)
			}
			b := sxy / sxx
			for i := range l {
				e := d[i] - md - b*(l[i]-ml)
				rss += e * e
			}
			return b / math.Sqrt(rss/float64(len(l)-2)/sxx)
		}),
	)
	add("option pricing",
		f("bs_price(spot, strike, years, rate, volatility, type text)", "Black-Scholes price of a European option, the type is call or put", func(a args) any {
			call, ok := callOrPut(a.text(5))
			o := option{a.num(0), a.num(1), a.num(2), a.num(3), a.num(4), call}
			return when(ok && o.valid(), o.price)
		}),
		f("bs_greeks(spot, strike, years, rate, volatility, type text)", "[delta, gamma, vega per 1%, theta per day, rho per 1%]", func(a args) any {
			call, ok := callOrPut(a.text(5))
			o := option{a.num(0), a.num(1), a.num(2), a.num(3), a.num(4), call}
			if !ok || !o.valid() {
				return nil
			}
			return o.greeks()
		}),
		f("implied_volatility(price, spot, strike, years, rate, type text)", "Volatility that gives the price, null if none does", func(a args) any {
			call, ok := callOrPut(a.text(5))
			o := option{a.num(1), a.num(2), a.num(3), a.num(4), 1, call}
			if !ok || !o.valid() || !positive(a.num(0)) {
				return nil
			}
			return root(func(v float64) float64 {
				o.volatility = v
				return o.price() - a.num(0)
			}, 1e-4, 10)
		}),
	)
}
