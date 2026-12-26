package search

import (
	"slices"
	"testing"
)

func TestFind(t *testing.T) {
	titles := []string{"sma", "correl", "cov"}
	texts := []string{"moving average", "correlation of two series", "covariance of two series"}
	for q, want := range map[string][]int{
		"correlation":               {1},
		"Correlations of series?":   {1},
		"two series":                {1, 2},
		"the average":               {0},
		"cov two":                   {2},
		"average of something else": {0},
		"nothing here":              {},
		"of the":                    {},
		"":                          {},
	} {
		if got := Find(q, titles, texts); !slices.Equal(got, want) {
			t.Errorf("%q finds %v, want %v", q, got, want)
		}
	}
}
