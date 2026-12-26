package models

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/rangertaha/tamcp/internal/analysis"
)

func dot(x, y []float64) (s float64) {
	for i, v := range x {
		s += v * y[i]
	}
	return s
}

func mean(x []float64) (s float64) {
	for _, v := range x {
		s += v
	}
	return s / float64(len(x))
}

func zeros(n, k int) [][]float64 {
	m := make([][]float64, n)
	for i := range m {
		m[i] = make([]float64, k)
	}
	return m
}

func absolute(x []float64) []float64 {
	out := make([]float64, len(x))
	for i, v := range x {
		out[i] = math.Abs(v)
	}
	return out
}

// linear is a ridge regression through the normal equations.
func linear(z [][]float64, y []float64, o Options) (fit, []float64, error) {
	k, b := len(z[0]), mean(y)
	a, c := zeros(k, k), make([]float64, k)
	for r, row := range z {
		for i := range k {
			c[i] += row[i] * (y[r] - b)
			for j := range k {
				a[i][j] += row[i] * row[j]
			}
		}
	}
	for i := range k {
		a[i][i] += o.Lambda * float64(len(z))
	}
	w := analysis.LeastSquares(a, c)
	if w == nil {
		return fit{}, nil, fmt.Errorf("the regression has no solution")
	}
	return fit{Weights: w, Intercept: b}, absolute(w), nil
}

// logistic regression by Newton's method.
func logistic(z [][]float64, y []float64, o Options) (fit, []float64, error) {
	k := len(z[0])
	lambda := max(o.Lambda, 1e-9) * float64(len(z))
	w := make([]float64, k+1) // the last is the intercept
	loss := func(w []float64) float64 {
		s := lambda / 2 * dot(w[:k], w[:k])
		for i, r := range z {
			t := dot(r, w) + w[k]
			s += analysis.Softplus(t) - t*y[i]
		}
		return s
	}
	now := loss(w)
	for range 100 {
		g, h := make([]float64, k+1), zeros(k+1, k+1)
		for n, r := range z {
			p := analysis.Sigmoid(dot(r, w) + w[k])
			v := max(p*(1-p), 1e-9)
			row := append(slices.Clone(r), 1)
			for i := range row {
				g[i] += (p - y[n]) * row[i]
				for j := range row {
					h[i][j] += v * row[i] * row[j]
				}
			}
		}
		for i := range k {
			g[i] += lambda * w[i]
			h[i][i] += lambda
		}
		step := analysis.LeastSquares(h, g)
		if step == nil {
			return fit{}, nil, fmt.Errorf("the regression has no solution")
		}
		// halve the step until it helps
		next, l := make([]float64, k+1), 0.0
		for t := 1.0; ; t /= 2 {
			for i := range next {
				next[i] = w[i] - t*step[i]
			}
			if l = loss(next); l <= now || t < 1e-6 {
				break
			}
		}
		done := now-l < 1e-10*max(math.Abs(now), 1)
		if l <= now {
			w, now = next, l
		}
		if done {
			break
		}
	}
	return fit{Weights: w[:k], Intercept: w[k]}, absolute(w[:k]), nil
}

const bins = 64

// boost grows trees on histograms, with second-order leaf values.
func boost(ctx context.Context, z [][]float64, y []float64, classifier bool, o Options) (fit, []float64, error) {
	n, k := len(z), len(z[0])
	step := o.LearningRate
	if step == 0 {
		step = 0.1
	}
	leaf := min(max(n/200, 5), 100)
	// thresholds at quantiles, and the bin of every value
	cuts, bin := make([][]float64, k), make([][]int, k)
	for j := range k {
		v := make([]float64, n)
		for i, r := range z {
			v[i] = r[j]
		}
		slices.Sort(v)
		for b := 1; b < bins; b++ {
			cuts[j] = append(cuts[j], v[min(b*n/bins, n-1)])
		}
		cuts[j] = slices.Compact(cuts[j])
		bin[j] = make([]int, n)
		for i, r := range z {
			bin[j][i] = sort.SearchFloat64s(cuts[j], r[j])
		}
	}
	base := mean(y)
	if classifier {
		base = math.Log(base / (1 - base))
	}
	score := make([]float64, n)
	for i := range score {
		score[i] = base
	}
	quality := func(g, h float64) float64 { return g * g / (h + 1) }
	gains := make([]float64, k)
	out := fit{Intercept: base}
	g, h := make([]float64, n), make([]float64, n)
	for range o.Trees {
		if err := ctx.Err(); err != nil {
			return fit{}, nil, err
		}
		for i := range score {
			g[i], h[i] = score[i]-y[i], 1
			if classifier {
				p := analysis.Sigmoid(score[i])
				g[i], h[i] = p-y[i], max(p*(1-p), 1e-9)
			}
		}
		tree := []node{{Feature: -1}}
		var grow func(id, depth int, rows []int)
		grow = func(id, depth int, rows []int) {
			sg, sh := 0.0, 0.0
			for _, i := range rows {
				sg += g[i]
				sh += h[i]
			}
			best, feature, cut := 1e-9, -1, 0
			if depth < o.Depth && len(rows) >= 2*leaf {
				for j := range k {
					var hist [bins]struct {
						g, h float64
						n    int
					}
					for _, i := range rows {
						b := &hist[bin[j][i]]
						b.g += g[i]
						b.h += h[i]
						b.n++
					}
					lg, lh, ln := 0.0, 0.0, 0
					for b := range cuts[j] {
						lg += hist[b].g
						lh += hist[b].h
						ln += hist[b].n
						if ln < leaf || len(rows)-ln < leaf {
							continue
						}
						if q := quality(lg, lh) + quality(sg-lg, sh-lh) - quality(sg, sh); q > best {
							best, feature, cut = q, j, b
						}
					}
				}
			}
			if feature < 0 {
				tree[id].Value = -step * sg / (sh + 1)
				for _, i := range rows {
					score[i] += tree[id].Value
				}
				return
			}
			gains[feature] += best
			var left, right []int
			for _, i := range rows {
				if bin[feature][i] <= cut {
					left = append(left, i)
				} else {
					right = append(right, i)
				}
			}
			next := len(tree)
			tree[id] = node{Feature: feature, Value: cuts[feature][cut], Left: next, Right: next + 1}
			tree = append(tree, node{Feature: -1}, node{Feature: -1})
			grow(next, depth+1, left)
			grow(next+1, depth+1, right)
		}
		all := make([]int, n)
		for i := range all {
			all[i] = i
		}
		grow(0, 0, all)
		out.Trees = append(out.Trees, tree)
	}
	return out, gains, nil
}

// random is xorshift64*, it gives the same numbers on every platform.
type random uint64

func newRandom(seed uint64) *random {
	r := random(seed*0x9E3779B97F4A7C15 | 1)
	return &r
}

func (r *random) next() uint64 {
	*r ^= *r >> 12
	*r ^= *r << 25
	*r ^= *r >> 27
	return uint64(*r) * 0x2545F4914F6CDD1D
}

func (r *random) unit() float64 { return float64(r.next()>>11) / (1 << 53) }

func (r *random) shuffle(v []int) {
	for i := len(v) - 1; i > 0; i-- {
		j := int(r.next() % uint64(i+1))
		v[i], v[j] = v[j], v[i]
	}
}

func (l layer) empty() layer {
	return layer{Weights: zeros(len(l.Weights), len(l.Weights[0])), Bias: make([]float64, len(l.Bias))}
}

// out runs a layer, with ReLU unless it is the last.
func (l layer) out(x []float64, last bool) []float64 {
	y := make([]float64, len(l.Bias))
	for i, w := range l.Weights {
		if y[i] = dot(w, x) + l.Bias[i]; !last {
			y[i] = max(y[i], 0)
		}
	}
	return y
}

func forward(layers []layer, x []float64) float64 {
	for i, l := range layers {
		x = l.out(x, i == len(layers)-1)
	}
	return x[0]
}

// neural trains a network by backpropagation with Adam and mini-batches.
func neural(ctx context.Context, z [][]float64, y []float64, classifier bool, o Options) (fit, []float64, error) {
	r := newRandom(o.Seed)
	speed := o.LearningRate
	if speed == 0 {
		speed = 0.003
	}
	out := fit{Scale: 1}
	if !classifier {
		out.Intercept = mean(y)
		s := 0.0
		for _, v := range y {
			s += (v - out.Intercept) * (v - out.Intercept)
		}
		out.Scale = math.Sqrt(s / float64(len(y)))
	}
	in := len(z[0])
	for _, n := range append(slices.Clone(o.Hidden), 1) {
		l := layer{Weights: zeros(n, in), Bias: make([]float64, n)}
		for _, w := range l.Weights {
			for i := range w {
				w[i] = (2*r.unit() - 1) * math.Sqrt(6/float64(in))
			}
		}
		out.Layers = append(out.Layers, l)
		in = n
	}
	layers := out.Layers
	empty := func() []layer {
		e := make([]layer, len(layers))
		for i, l := range layers {
			e[i] = l.empty()
		}
		return e
	}
	m1, m2 := empty(), empty()
	order := make([]int, len(z))
	for i := range order {
		order[i] = i
	}
	t := 0.0
	for range o.Epochs {
		if err := ctx.Err(); err != nil {
			return fit{}, nil, err
		}
		r.shuffle(order)
		for batch := range slices.Chunk(order, 64) {
			g := empty()
			for _, i := range batch {
				act := [][]float64{z[i]} // the input, then the output of each layer
				for j, l := range layers {
					act = append(act, l.out(act[j], j == len(layers)-1))
				}
				e := act[len(layers)][0]
				if classifier {
					e = analysis.Sigmoid(e) - y[i]
				} else {
					e -= (y[i] - out.Intercept) / out.Scale
				}
				delta := []float64{e / float64(len(batch))}
				for j := len(layers) - 1; j >= 0; j-- {
					back := make([]float64, len(act[j]))
					for u, d := range delta {
						g[j].Bias[u] += d
						for v, a := range act[j] {
							g[j].Weights[u][v] += d * a
							back[v] += d * layers[j].Weights[u][v]
						}
					}
					for v, a := range act[j] {
						if j > 0 && a <= 0 {
							back[v] = 0
						}
					}
					delta = back
				}
			}
			t++
			c1, c2 := 1-math.Pow(0.9, t), 1-math.Pow(0.999, t)
			adam := func(x *float64, g float64, a, b *float64) {
				*a = 0.9**a + 0.1*g
				*b = 0.999**b + 0.001*g*g
				*x -= speed * (*a / c1) / (math.Sqrt(*b/c2) + 1e-8)
			}
			for j, l := range layers {
				for u := range l.Bias {
					for v := range l.Weights[u] {
						adam(&l.Weights[u][v], g[j].Weights[u][v]+o.Lambda*l.Weights[u][v], &m1[j].Weights[u][v], &m2[j].Weights[u][v])
					}
					adam(&l.Bias[u], g[j].Bias[u], &m1[j].Bias[u], &m2[j].Bias[u])
				}
			}
		}
	}
	// mean change of the output for one standard deviation of a feature
	change := make([]float64, len(z[0]))
	for i := 0; i < len(z); i += max(len(z)/500, 1) {
		for j := range change {
			v := slices.Clone(z[i])
			v[j] += 0.5
			up := forward(layers, v)
			v[j]--
			change[j] += math.Abs(up - forward(layers, v))
		}
	}
	if slices.ContainsFunc(change, func(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) }) {
		return fit{}, nil, fmt.Errorf("training diverged, use a smaller learning_rate")
	}
	return out, change, nil
}
