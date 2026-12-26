// Package models trains models on arrays of numbers, and saves and runs them.
//
// The same rows, options and seed give the same model. Features are scaled
// with the training rows only, so nothing of the test rows is learned.
package models

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/rangertaha/tamcp/internal/analysis"
)

// Kinds are the kinds of models.
var Kinds = []string{"linear", "logistic", "boost", "neural", "kmeans"}

// Options of a training run.
type Options struct {
	Lambda       float64 `json:"lambda"`        // penalty on large weights (linear, logistic, neural)
	LearningRate float64 `json:"learning_rate"` // 0 is the default of the kind (boost, neural)
	Epochs       int     `json:"epochs"`        // passes over the data (neural)
	Hidden       []int   `json:"hidden"`        // neurons of each hidden layer (neural)
	Trees        int     `json:"trees"`
	Depth        int     `json:"depth"`
	Clusters     int     `json:"clusters"` // kmeans
	Seed         uint64  `json:"seed"`
}

// Defaults of the options.
func Defaults() Options {
	return Options{Lambda: 1e-3, Epochs: 50, Hidden: []int{16, 8}, Trees: 100, Depth: 3, Clusters: 4, Seed: 1}
}

func (o Options) check() error {
	in := func(v, lo, hi int) bool { return v >= lo && v <= hi }
	switch {
	case !(o.Lambda >= 0) || math.IsInf(o.Lambda, 0):
		return fmt.Errorf("lambda must be 0 or more")
	case !(o.LearningRate >= 0 && o.LearningRate <= 1):
		return fmt.Errorf("learning_rate must be 0 to 1")
	case !in(o.Epochs, 1, 10_000):
		return fmt.Errorf("epochs must be 1 to 10000")
	case !in(o.Trees, 1, 5000):
		return fmt.Errorf("trees must be 1 to 5000")
	case !in(o.Depth, 1, 10):
		return fmt.Errorf("depth must be 1 to 10")
	case !in(o.Clusters, 1, 1000):
		return fmt.Errorf("clusters must be 1 to 1000")
	case !in(len(o.Hidden), 1, 6) || slices.ContainsFunc(o.Hidden, func(h int) bool { return !in(h, 1, 1024) }):
		return fmt.Errorf("hidden must be 1 to 6 layers of 1 to 1024 neurons, like [16, 8]")
	}
	return nil
}

// Data has one row per observation. The first Train rows are learned from, the
// others test the model.
type Data struct {
	Features []string
	X        [][]float64
	Y        []float64 // empty for kmeans
	Train    int
}

type node struct {
	Feature int     `json:"f"` // -1 is a leaf
	Value   float64 `json:"v"` // up to it goes left, or the value of a leaf
	Left    int     `json:"l,omitempty"`
	Right   int     `json:"r,omitempty"`
}

type layer struct {
	Weights [][]float64 `json:"w"` // one row per neuron
	Bias    []float64   `json:"b"`
}

// fit is what was learned, the fields depend on the kind.
type fit struct {
	Weights   []float64   `json:"weights,omitempty"`
	Intercept float64     `json:"intercept,omitempty"`
	Trees     [][]node    `json:"trees,omitempty"`
	Layers    []layer     `json:"layers,omitempty"`
	Scale     float64     `json:"scale,omitempty"`
	Centres   [][]float64 `json:"centres,omitempty"`
}

// Metrics tell how good a model is.
type Metrics map[string]float64

// Info describes a model.
type Info struct {
	Name       string    `json:"name"`
	Kind       string    `json:"kind"`
	Classifier bool      `json:"classifier"` // predicts the probability of 1
	Features   []string  `json:"features"`
	Importance []float64 `json:"importance,omitempty"` // share of each feature
	Options    Options   `json:"options"`
	RowsTrain  int       `json:"rows_train"`
	RowsTest   int       `json:"rows_test"`
	Train      Metrics   `json:"train_metrics"`
	Test       Metrics   `json:"test_metrics"` // on rows the model has not seen
	Created    time.Time `json:"created"`
}

// Model is a trained model.
type Model struct {
	Info
	Mean []float64 `json:"mean"`
	SD   []float64 `json:"sd"` // 0 for a feature that didn't change
	Fit  fit       `json:"fit"`
}

var validName = regexp.MustCompile(`^[a-z0-9_][a-z0-9_-]{0,63}$`)

// Train makes a model. Without classify it is a classifier when the target has
// only 0 and 1.
func Train(ctx context.Context, name, kind string, classify *bool, d Data, o Options) (*Model, error) {
	if !validName.MatchString(name) {
		return nil, fmt.Errorf("the name must be a-z, 0-9, _ and -, at most 64")
	}
	if !slices.Contains(Kinds, kind) {
		return nil, fmt.Errorf("there is no kind %q, use %s", kind, strings.Join(Kinds, ", "))
	}
	if err := o.check(); err != nil {
		return nil, err
	}
	n, k, supervised := d.Train, len(d.Features), kind != "kmeans"
	switch {
	case k == 0:
		return nil, fmt.Errorf("there are no features")
	case n > len(d.X) || n < max(k+2, 10):
		return nil, fmt.Errorf("%d rows to train on are too few for %d features, use at least %d", n, k, max(k+2, 10))
	case supervised && len(d.Y) != len(d.X):
		return nil, fmt.Errorf("%s needs a target with a value for each row", kind)
	}
	for _, r := range d.X {
		if len(r) != k || !finite(r) {
			return nil, fmt.Errorf("the features have missing values")
		}
	}
	binary := supervised && !slices.ContainsFunc(d.Y, func(y float64) bool { return y != 0 && y != 1 })
	classifier := kind == "logistic" || kind != "linear" && binary
	if supervised && classify != nil {
		if kind == "logistic" && !*classify {
			return nil, fmt.Errorf("logistic is a classifier, use linear")
		}
		if kind == "linear" && *classify {
			return nil, fmt.Errorf("linear isn't a classifier, use logistic")
		}
		classifier = *classify
	}
	x, y := d.X[:n], []float64(nil)
	if supervised {
		y = d.Y[:n]
		switch {
		case !finite(d.Y):
			return nil, fmt.Errorf("the target has missing values")
		case classifier && !binary:
			return nil, fmt.Errorf("a classifier needs a target of 0 and 1")
		case !slices.ContainsFunc(y, func(v float64) bool { return v != y[0] }):
			return nil, fmt.Errorf("the target is the same in every training row")
		}
	}
	m := &Model{
		Info: Info{
			Name: name, Kind: kind, Classifier: classifier, Features: d.Features, Options: o,
			RowsTrain: n, RowsTest: len(d.X) - n, Test: Metrics{}, Created: time.Now().UTC().Truncate(time.Second),
		},
		Mean: make([]float64, k), SD: make([]float64, k),
	}
	column := make([]float64, n)
	for j := range k {
		for i, r := range x {
			column[i] = r[j]
		}
		m.Mean[j] = mean(column)
		s := 0.0
		for _, v := range column {
			s += (v - m.Mean[j]) * (v - m.Mean[j])
		}
		if s = math.Sqrt(s / float64(n)); s > 1e-12*math.Abs(m.Mean[j]) {
			m.SD[j] = s
		}
	}
	z := make([][]float64, n)
	for i, r := range x {
		z[i] = m.scale(r)
	}
	var err error
	switch kind {
	case "linear":
		m.Fit, m.Importance, err = linear(z, y, o)
	case "logistic":
		m.Fit, m.Importance, err = logistic(z, y, o)
	case "boost":
		m.Fit, m.Importance, err = boost(ctx, z, y, classifier, o)
	case "neural":
		m.Fit, m.Importance, err = neural(ctx, z, y, classifier, o)
	default:
		if m.Fit.Centres = analysis.KMeans(z, o.Clusters, 300); m.Fit.Centres == nil {
			err = fmt.Errorf("there are more clusters than rows")
		}
	}
	if err != nil {
		return nil, err
	}
	if total := mean(m.Importance) * float64(len(m.Importance)); total > 0 {
		for i := range m.Importance {
			m.Importance[i] /= total
		}
	}
	m.Train = m.evaluate(x, y)
	if n < len(d.X) {
		if supervised {
			y = d.Y[n:]
		}
		m.Test = m.evaluate(d.X[n:], y)
	}
	return m, nil
}

func finite(x []float64) bool {
	return !slices.ContainsFunc(x, func(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) })
}

func (m *Model) scale(x []float64) []float64 {
	z := make([]float64, len(x))
	for i, v := range x {
		if m.SD[i] > 0 {
			z[i] = (v - m.Mean[i]) / m.SD[i]
		}
	}
	return z
}

// Predict returns a value, the probability of 1, or the cluster (from 1) for a
// row in the order of Features. NaN if a value is missing.
func (m *Model) Predict(x []float64) float64 {
	if len(x) != len(m.Features) || !finite(x) {
		return math.NaN()
	}
	z, v := m.scale(x), m.Fit.Intercept
	switch m.Kind {
	case "boost":
		for _, t := range m.Fit.Trees {
			i := 0
			for t[i].Feature >= 0 {
				if z[t[i].Feature] <= t[i].Value {
					i = t[i].Left
				} else {
					i = t[i].Right
				}
			}
			v += t[i].Value
		}
	case "neural":
		v += forward(m.Fit.Layers, z) * m.Fit.Scale
	case "kmeans":
		return float64(analysis.Nearest(z, m.Fit.Centres) + 1)
	default:
		v += dot(m.Fit.Weights, z)
	}
	if m.Classifier {
		return analysis.Sigmoid(v)
	}
	return v
}

func (m *Model) evaluate(x [][]float64, y []float64) Metrics {
	p := make([]float64, len(x))
	for i, r := range x {
		p[i] = m.Predict(r)
	}
	n := float64(len(x))
	out := Metrics{}
	switch {
	case m.Kind == "kmeans":
		s := 0.0
		for i, r := range x {
			for j, v := range m.scale(r) {
				d := v - m.Fit.Centres[int(p[i])-1][j]
				s += d * d
			}
		}
		out["mean_squared_distance"] = s / n
	case m.Classifier:
		tp, fp, tn, fn := analysis.Confusion(y, p)
		out["accuracy"] = (tp + tn) / n
		// what the more common class alone would score
		out["baseline_accuracy"] = max(mean(y), 1-mean(y))
		out["precision"], out["recall"] = tp/(tp+fp), tp/(tp+fn)
		out["auc"], out["log_loss"] = analysis.AUC(y, p), analysis.LogLoss(y, p)
	default:
		out["rmse"], out["mae"], out["r2"] = math.Sqrt(analysis.MSE(y, p)), analysis.MAE(y, p), analysis.R2(y, p)
	}
	for k, v := range out {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			delete(out, k)
		}
	}
	return out
}
