package all

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"

	"github.com/rangertaha/tamcp/internal/tools/indicators/talib"
)

// The candles and signals are written by e2e/testdata/known_values.py.
func TestCandlesMatchTALib(t *testing.T) {
	b, err := os.ReadFile("testdata/candles.json")
	if err != nil {
		t.Fatal(err)
	}
	var known struct {
		Open, High, Low, Close []float64
		Signals                map[string]map[string]int
	}
	if err := json.Unmarshal(b, &known); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"open": known.Open, "high": known.High, "low": known.Low, "close": known.Close}
	for _, e := range talib.Catalog() {
		if e.Group != "candlestick" {
			continue
		}
		want, ok := known.Signals[e.Name]
		if !ok {
			t.Errorf("%s isn't in candles.json", e.Name)
			continue
		}
		out, _, err := e.Run(args)
		if err != nil {
			t.Errorf("%s: %v", e.Name, err)
			continue
		}
		b, _ := json.Marshal(out)
		var got struct{ Values []int }
		if err := json.Unmarshal(b, &got); err != nil || len(got.Values) != len(known.Open) {
			t.Errorf("%s has %d values, want %d (%v)", e.Name, len(got.Values), len(known.Open), err)
			continue
		}
		wrong := 0
		for i, v := range got.Values {
			if w := want[strconv.Itoa(i)]; v != w {
				if wrong++; wrong == 1 {
					t.Errorf("%s is %d at %d, want %d", e.Name, v, i, w)
				}
			}
		}
		if wrong > 1 {
			t.Errorf("%s has %d wrong bars", e.Name, wrong)
		}
	}
}
