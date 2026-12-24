package csv

import (
	"maps"
	"slices"
	"testing"
)

const file = "../../../../examples/prices.csv"

func TestLoadBars(t *testing.T) {
	out, err := loadBars(file, input{Symbol: "abj"})
	if err != nil {
		t.Fatal(err)
	}
	if got := slices.Sorted(maps.Keys(out.Series)); !slices.Equal(got, []string{"close", "high", "low", "open", "vol"}) {
		t.Errorf("columns %v, want only the numeric ones", got)
	}
	if out.Count == 0 || out.Series["open"][0] != 486.3505 {
		t.Errorf("%d rows, open %v", out.Count, out.Series["open"])
	}
}

func TestLoadBarsErrors(t *testing.T) {
	for want, in := range map[string]input{
		file + " has no rows for NOPE": {Symbol: "NOPE"},
		file + ` has no column "price", it has timestamp, sym, open, close, high, low, vol`: {Fields: []string{"price"}},
	} {
		if _, err := loadBars(file, in); err == nil || err.Error() != want {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}
