// Package models registers the tools that train, list, run and delete models.
// The models are saved in the database.
package models

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/tamcp/internal/models"
	"github.com/rangertaha/tamcp/internal/tools"
)

// Name of the plugin.
const Name = "models"

type plugin struct{ store *models.Store }

func (p *plugin) Name() string { return Name }

func (p *plugin) Attach(ctx *tools.Context) error {
	if ctx.DB == nil {
		return nil // nowhere to save them
	}
	store, err := models.NewStore(ctx.DB)
	if err != nil {
		return err
	}
	p.store = store
	local := false
	mcp.AddTool(ctx.Server, &mcp.Tool{
		Name: "train_model",
		Description: "Train a model on arrays of numbers and save it. The rows must be in time order: the last ones test the model, " +
			"and test_metrics on them are the ones to report. Kinds: linear, logistic, boost (trees), neural, kmeans (clusters, no target). " +
			"A target must only use what comes after the features, like the return of the next day.",
		Annotations: &mcp.ToolAnnotations{Title: "Train a model", OpenWorldHint: &local},
	}, p.train)
	mcp.AddTool(ctx.Server, &mcp.Tool{
		Name:        "predict",
		Description: "Run a saved model on arrays of numbers. Returns a value, the probability of 1, or the cluster from 1 for each row, null where a feature is missing.",
		Annotations: &mcp.ToolAnnotations{Title: "Predict", ReadOnlyHint: true, OpenWorldHint: &local},
	}, p.predict)
	mcp.AddTool(ctx.Server, &mcp.Tool{
		Name:        "list_models",
		Description: "Saved models with their features, metrics on test rows and the importance of each feature.",
		Annotations: &mcp.ToolAnnotations{Title: "List models", ReadOnlyHint: true, OpenWorldHint: &local},
	}, p.list)
	mcp.AddTool(ctx.Server, &mcp.Tool{
		Name:        "delete_model",
		Description: "Delete a saved model.",
		Annotations: &mcp.ToolAnnotations{Title: "Delete a model", OpenWorldHint: &local},
	}, p.remove)
	return nil
}

type trainInput struct {
	Name         string                `json:"name" jsonschema:"name to save it under, a-z 0-9 _ and -"`
	Kind         string                `json:"kind" jsonschema:"linear, logistic, boost, neural or kmeans"`
	Features     map[string][]*float64 `json:"features" jsonschema:"arrays of the same length by name, like {\"rsi\": [55, 61], \"volume\": [100, 120]}"`
	Target       []*float64            `json:"target,omitempty" jsonschema:"what to predict, one value per row. Not for kmeans"`
	Classify     *bool                 `json:"classify,omitempty" jsonschema:"predict the probability of 1 (default: when the target has only 0 and 1)"`
	TestShare    *float64              `json:"test_share,omitempty" jsonschema:"share of the rows, at the end, kept for testing: 0 to 0.9 (default 0.2)"`
	Gap          *int                  `json:"gap,omitempty" jsonschema:"rows left out between training and test, at least as many as the target looks ahead (default 1)"`
	Lambda       *float64              `json:"lambda,omitempty" jsonschema:"penalty on large weights (default 0.001)"`
	LearningRate *float64              `json:"learning_rate,omitempty" jsonschema:"step size of boost and neural (default 0.1 and 0.003)"`
	Epochs       *int                  `json:"epochs,omitempty" jsonschema:"neural: passes over the data (default 50)"`
	Hidden       []int                 `json:"hidden,omitempty" jsonschema:"neural: neurons per hidden layer (default [16, 8])"`
	Trees        *int                  `json:"trees,omitempty" jsonschema:"boost: number of trees (default 100)"`
	Depth        *int                  `json:"depth,omitempty" jsonschema:"boost: depth of a tree (default 3)"`
	Clusters     *int                  `json:"clusters,omitempty" jsonschema:"kmeans: number of clusters (default 4)"`
	Seed         *uint64               `json:"seed,omitempty" jsonschema:"the same seed gives the same model (default 1)"`
	Replace      bool                  `json:"replace,omitempty" jsonschema:"overwrite a model with the same name"`
}

type trainOutput struct {
	Model models.Info `json:"model"`
	Notes []string    `json:"notes,omitempty"`
}

func set[T any](to *T, v *T) {
	if v != nil {
		*to = *v
	}
}

// rows turns columns into rows, with NaN for missing values.
func rows(features map[string][]*float64, names []string) ([][]float64, error) {
	n := len(features[names[0]])
	x := make([][]float64, n)
	for i := range x {
		x[i] = make([]float64, len(names))
	}
	for j, name := range names {
		if len(features[name]) != n {
			return nil, fmt.Errorf("%s has %d values and %s has %d", name, len(features[name]), names[0], n)
		}
		for i, v := range features[name] {
			if x[i][j] = math.NaN(); v != nil {
				x[i][j] = *v
			}
		}
	}
	return x, nil
}

func (p *plugin) train(ctx context.Context, _ *mcp.CallToolRequest, in trainInput) (*mcp.CallToolResult, trainOutput, error) {
	none := trainOutput{}
	if len(in.Features) == 0 {
		return nil, none, fmt.Errorf("features must have at least one array")
	}
	if !in.Replace && p.store.Exists(in.Name) {
		return nil, none, fmt.Errorf("there is a model %s already, use another name or replace", in.Name)
	}
	o, share, gap := models.Defaults(), 0.2, 1
	set(&o.Lambda, in.Lambda)
	set(&o.LearningRate, in.LearningRate)
	set(&o.Epochs, in.Epochs)
	set(&o.Trees, in.Trees)
	set(&o.Depth, in.Depth)
	set(&o.Clusters, in.Clusters)
	set(&o.Seed, in.Seed)
	set(&share, in.TestShare)
	set(&gap, in.Gap)
	if in.Hidden != nil {
		o.Hidden = in.Hidden
	}
	if !(share >= 0 && share <= 0.9) || gap < 0 {
		return nil, none, fmt.Errorf("test_share must be 0 to 0.9, and gap 0 or more")
	}
	names := slices.Sorted(maps.Keys(in.Features))
	x, err := rows(in.Features, names)
	if err != nil {
		return nil, none, err
	}
	out, d := trainOutput{}, models.Data{Features: names}
	if in.Kind == "kmeans" {
		if in.Target != nil {
			out.Notes = append(out.Notes, "kmeans doesn't use the target")
		}
	} else if len(in.Target) != len(x) {
		return nil, none, fmt.Errorf("target has %d values and the features have %d", len(in.Target), len(x))
	}
	// split first, so that the gap is in rows of the input
	test := int(math.Round(share * float64(len(x))))
	end := len(x) - test
	dropped := 0
	for i, r := range x {
		if test > 0 && i >= end-gap && i < end {
			continue
		}
		missing := slices.ContainsFunc(r, math.IsNaN)
		if in.Kind != "kmeans" {
			missing = missing || in.Target[i] == nil
		}
		if missing {
			dropped++
			continue
		}
		d.X = append(d.X, r)
		if in.Kind != "kmeans" {
			d.Y = append(d.Y, *in.Target[i])
		}
		if i < end {
			d.Train++
		}
	}
	if dropped > 0 {
		out.Notes = append(out.Notes, fmt.Sprintf("%d of %d rows have missing values and were left out", dropped, len(x)))
	}
	m, err := models.Train(ctx, in.Name, in.Kind, in.Classify, d, o)
	if err != nil {
		return nil, none, err
	}
	if err := p.store.Save(m, in.Replace); err != nil {
		return nil, none, err
	}
	if m.RowsTest == 0 {
		out.Notes = append(out.Notes, "the model wasn't tested, there are no test rows")
	}
	out.Model = m.Info
	return nil, out, nil
}

type predictInput struct {
	Model    string                `json:"model" jsonschema:"name of a saved model"`
	Features map[string][]*float64 `json:"features" jsonschema:"the arrays the model was trained with, by name"`
}

type predictOutput struct {
	Predictions []*float64 `json:"predictions"`
	Meaning     string     `json:"meaning"`
}

func (p *plugin) predict(_ context.Context, _ *mcp.CallToolRequest, in predictInput) (*mcp.CallToolResult, predictOutput, error) {
	none := predictOutput{}
	m, err := p.store.Load(in.Model)
	if err != nil {
		return nil, none, err
	}
	for _, name := range m.Features {
		if in.Features[name] == nil {
			return nil, none, fmt.Errorf("%s needs the features %s", m.Name, strings.Join(m.Features, ", "))
		}
	}
	for name := range in.Features {
		if !slices.Contains(m.Features, name) {
			return nil, none, fmt.Errorf("%s has no feature %q, use %s", m.Name, name, strings.Join(m.Features, ", "))
		}
	}
	x, err := rows(in.Features, m.Features)
	if err != nil {
		return nil, none, err
	}
	out := predictOutput{Predictions: make([]*float64, len(x)), Meaning: "value"}
	switch {
	case m.Kind == "kmeans":
		out.Meaning = "cluster"
	case m.Classifier:
		out.Meaning = "probability of 1"
	}
	for i, r := range x {
		if v := m.Predict(r); !math.IsNaN(v) && !math.IsInf(v, 0) {
			out.Predictions[i] = &v
		}
	}
	return nil, out, nil
}

type listInput struct {
	Name string `json:"name,omitempty" jsonschema:"only this model"`
}

type listOutput struct {
	Models []models.Info `json:"models"`
}

func (p *plugin) list(_ context.Context, _ *mcp.CallToolRequest, in listInput) (*mcp.CallToolResult, listOutput, error) {
	out := listOutput{Models: []models.Info{}}
	if in.Name != "" {
		m, err := p.store.Load(in.Name)
		if err != nil {
			return nil, out, err
		}
		out.Models = append(out.Models, m.Info)
		return nil, out, nil
	}
	list, err := p.store.List()
	for _, m := range list {
		out.Models = append(out.Models, m.Info)
	}
	return nil, out, err
}

type deleteInput struct {
	Name string `json:"name" jsonschema:"name of a saved model"`
}

type deleteOutput struct {
	Deleted string `json:"deleted"`
}

func (p *plugin) remove(_ context.Context, _ *mcp.CallToolRequest, in deleteInput) (*mcp.CallToolResult, deleteOutput, error) {
	if err := p.store.Delete(in.Name); err != nil {
		return nil, deleteOutput{}, err
	}
	return nil, deleteOutput{in.Name}, nil
}

func init() { tools.Register(&plugin{}) }
