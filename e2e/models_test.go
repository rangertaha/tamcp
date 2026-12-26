//go:build e2e

package e2e

import (
	"math"
	"reflect"
	"testing"
)

func TestModels(t *testing.T) {
	t.Parallel()
	s := start(t, "")
	var a, b, line, side []any
	for i := range 300 {
		x, y := math.Sin(float64(i)*1.7), math.Cos(float64(i)*0.9)
		a, b = append(a, x), append(b, y)
		line = append(line, 3*x-y+2)
		side = append(side, map[bool]int{true: 1}[x > 0])
	}
	a[5] = nil
	features := map[string]any{"a": a, "b": b}
	type info struct {
		Name       string
		Classifier bool
		RowsTrain  int                `json:"rows_train"`
		RowsTest   int                `json:"rows_test"`
		Test       map[string]float64 `json:"test_metrics"`
	}
	for kind, target := range map[string][]any{"linear": line, "boost": line, "neural": side, "logistic": side, "kmeans": nil} {
		args := map[string]any{"name": kind, "kind": kind, "features": features}
		if target != nil {
			args["target"] = target
		}
		var out struct {
			Model info
			Notes []string
		}
		s.ok(t, "train_model", args, &out)
		m := out.Model
		if m.RowsTrain != 238 || m.RowsTest != 60 || len(out.Notes) != 1 || len(m.Test) == 0 {
			t.Errorf("%s: %+v", kind, out)
		}
		if m.Classifier != (kind == "neural" || kind == "logistic") || m.Classifier && m.Test["auc"] < 0.95 || !m.Classifier && target != nil && m.Test["r2"] < 0.9 {
			t.Errorf("%s: %+v", kind, m)
		}
		var p struct {
			Predictions []*float64
			Meaning     string
		}
		s.ok(t, "predict", map[string]any{"model": kind, "features": features}, &p)
		if len(p.Predictions) != 300 || p.Predictions[5] != nil || p.Predictions[6] == nil || p.Meaning == "" {
			t.Errorf("%s: wrong predictions", kind)
		}
		if kind == "linear" && math.Abs(*p.Predictions[0]-line[0].(float64)) > 0.02 {
			t.Errorf("linear predicts %v, want %v", *p.Predictions[0], line[0])
		}
	}
	linear := map[string]any{"name": "linear", "kind": "linear", "features": features, "target": line}
	s.fails(t, "train_model", linear, "replace")
	linear["replace"] = true
	s.ok(t, "train_model", linear, &struct{}{})
	s.fails(t, "train_model", map[string]any{"name": "x", "kind": "linear", "features": features, "target": line[:9]}, "target has 9 values")
	s.fails(t, "train_model", map[string]any{"name": "x", "kind": "svm", "features": features, "target": line}, "no kind")
	s.fails(t, "predict", map[string]any{"model": "linear", "features": map[string]any{"a": a}}, "needs the features a, b")
	s.fails(t, "predict", map[string]any{"model": "nope", "features": features}, "the saved ones are")
	s.ok(t, "delete_model", map[string]any{"name": "boost"}, &struct{}{})
	s.fails(t, "delete_model", map[string]any{"name": "boost"}, "no model")
	var list struct{ Models []info }
	s.ok(t, "list_models", nil, &list)
	var names []string
	for _, m := range list.Models {
		names = append(names, m.Name)
	}
	if want := []string{"kmeans", "linear", "logistic", "neural"}; !reflect.DeepEqual(names, want) {
		t.Errorf("the models are %v, want %v", names, want)
	}
}
