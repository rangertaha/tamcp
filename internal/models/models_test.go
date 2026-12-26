package models

import (
	"context"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func data(n int, y func(x []float64) float64) Data {
	r := newRandom(7)
	d := Data{Features: []string{"a", "b", "constant"}, Train: n * 8 / 10}
	for range n {
		x := []float64{r.unit()*4 - 2, r.unit()*40 + 100, 3}
		d.X, d.Y = append(d.X, x), append(d.Y, y(x))
	}
	return d
}

func train(t *testing.T, kind string, d Data, o Options) *Model {
	t.Helper()
	m, err := Train(context.Background(), kind, kind, nil, d, o)
	if err != nil {
		t.Fatalf("%s: %v", kind, err)
	}
	return m
}

func one(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func TestRegressions(t *testing.T) {
	o := Defaults()
	o.Lambda = 0
	m := train(t, "linear", data(500, func(x []float64) float64 { return 2*x[0] - 0.1*x[1] + 5 }), o)
	if v := m.Predict([]float64{1, 100, 3}); math.Abs(v+3) > 1e-6 {
		t.Errorf("got %v, want -3", v)
	}
	if m.Test["r2"] < 0.999999 || m.RowsTest != 100 || m.Importance[2] != 0 {
		t.Errorf("got %+v", m.Info)
	}
	if !math.IsNaN(m.Predict([]float64{math.NaN(), 1, 3})) || !math.IsNaN(m.Predict([]float64{1})) {
		t.Error("a missing feature must give NaN")
	}
	// a curve that a straight line can't follow
	curve := data(2000, func(x []float64) float64 { return x[0] * x[0] })
	if m := train(t, "linear", curve, o); m.Test["r2"] > 0.1 {
		t.Errorf("linear fits a curve: %v", m.Test)
	}
	for _, kind := range []string{"boost", "neural"} {
		if m := train(t, kind, curve, Defaults()); m.Classifier || m.Test["r2"] < 0.95 || m.Importance[0] < 0.8 {
			t.Errorf("got %+v", m.Info)
		}
	}
}

func TestClassifiersAndClusters(t *testing.T) {
	ring := data(2000, func(x []float64) float64 { return one(math.Abs(x[0]) < 1) })
	for _, kind := range []string{"boost", "neural"} {
		if m := train(t, kind, ring, Defaults()); !m.Classifier || m.Test["auc"] < 0.95 {
			t.Errorf("got %+v", m.Info)
		}
	}
	side := data(1000, func(x []float64) float64 { return one(x[0] > 0) })
	if m := train(t, "logistic", side, Defaults()); m.Test["accuracy"] < 0.95 {
		t.Errorf("got %+v", m.Info)
	}
	o := Defaults()
	o.Clusters = 3
	side.Y = nil
	if c := train(t, "kmeans", side, o).Predict(side.X[0]); c < 1 || c > 3 {
		t.Errorf("cluster %v", c)
	}
}

func TestStore(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "t.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if c, err := db.DB(); err == nil {
			c.Close()
		}
	})
	s, err := NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load("x"); err == nil || !strings.Contains(err.Error(), "none are saved") {
		t.Error(err)
	}
	d, o := data(300, func(x []float64) float64 { return math.Sin(x[0]) }), Defaults()
	o.Epochs = 5
	for _, kind := range []string{"linear", "boost", "neural", "kmeans"} {
		a, b := train(t, kind, d, o), train(t, kind, d, o)
		if s.Exists(kind) || s.Save(a, false) != nil || !s.Exists(kind) || s.Save(a, false) == nil || s.Save(a, true) != nil {
			t.Fatalf("%s isn't saved once", kind)
		}
		c, err := s.Load(kind)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range d.X {
			if v := a.Predict(x); v != b.Predict(x) || v != c.Predict(x) {
				t.Fatalf("%s: %v, again %v, loaded %v", kind, v, b.Predict(x), c.Predict(x))
			}
		}
	}
	if list, err := s.List(); err != nil || len(list) != 4 || list[0].Name != "boost" {
		t.Errorf("got %v, %v", list, err)
	}
	if err := s.Delete("boost"); err != nil {
		t.Error(err)
	}
	if err := s.Delete("boost"); err == nil || !strings.Contains(err.Error(), "kmeans, linear, neural") {
		t.Error(err)
	}
}

func TestTrainErrors(t *testing.T) {
	line := func(x []float64) float64 { return x[0] }
	yes, ctx := true, context.Background()
	deep, holes := Defaults(), data(100, line)
	deep.Depth = 99
	holes.X[3] = []float64{1, math.NaN(), 3}
	for want, run := range map[string]func() (*Model, error){
		"0 and 1":  func() (*Model, error) { return Train(ctx, "t", "logistic", nil, data(100, line), Defaults()) },
		"logistic": func() (*Model, error) { return Train(ctx, "t", "linear", &yes, data(100, line), Defaults()) },
		"depth":    func() (*Model, error) { return Train(ctx, "t", "boost", nil, data(100, line), deep) },
		"too few":  func() (*Model, error) { return Train(ctx, "t", "linear", nil, data(8, line), Defaults()) },
		"the same": func() (*Model, error) {
			return Train(ctx, "t", "linear", nil, data(100, func([]float64) float64 { return 1 }), Defaults())
		},
		"missing values": func() (*Model, error) { return Train(ctx, "t", "linear", nil, holes, Defaults()) },
		"no kind":        func() (*Model, error) { return Train(ctx, "t", "svm", nil, data(100, line), Defaults()) },
		"the name":       func() (*Model, error) { return Train(ctx, "../t", "linear", nil, data(100, line), Defaults()) },
	} {
		if _, err := run(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	for _, kind := range []string{"boost", "neural"} {
		if _, err := Train(stopped, "t", kind, nil, data(100, line), Defaults()); err != context.Canceled {
			t.Errorf("%s: %v", kind, err)
		}
	}
}
