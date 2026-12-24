package all

import (
	"encoding/json"
	"math"
	"runtime/debug"
	"testing"

	"github.com/rangertaha/tamcp/internal/tools/indicators/talib"
)

func bars(n int) map[string]any {
	in := map[string]any{}
	for _, k := range []string{"open", "high", "low", "close", "volume", "values", "a", "b", "periods"} {
		x := make([]float64, n)
		for i := range x {
			t := float64(i)
			x[i] = 100 + 6*math.Sin(t*0.11) + 3*math.Cos(t*0.37)
			switch k {
			case "high":
				x[i] += 1.5
			case "low":
				x[i] -= 1.5
			case "open", "b":
				x[i] += math.Sin(t)
			case "volume":
				x[i] *= 1000
			case "periods":
				x[i] = float64(5 + i%10)
			}
		}
		in[k] = x
	}
	return in
}

// Every indicator has to return something that can be sent as JSON, and must
// not panic, whatever the series length and numeric arguments are.
func TestEveryIndicatorRuns(t *testing.T) {
	for _, e := range talib.Catalog() {
		t.Run(e.Name, func(t *testing.T) {
			t.Parallel()
			for _, n := range []int{0, 1, 3, 120} {
				for _, p := range []any{nil, 1, -3, 500} {
					run(t, e, n, p)
				}
			}
		})
	}
}

func run(t *testing.T, e *talib.Entry, n int, param any) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%d bars, params %v: panic: %v\n%s", n, param, r, debug.Stack())
		}
	}()
	if param == 500 && (e.Name == "hmm" || e.Name == "lstm") {
		param = 3 // model size, 500 takes minutes to train
	}
	args := bars(n)
	for _, p := range e.Params {
		if _, isSeries := args[p.Name]; !isSeries && param != nil && p.Name != "epochs" && p.Name != "max_iter" {
			args[p.Name] = param
		}
	}
	out, _, err := e.Run(args)
	if err != nil {
		return
	}
	if _, err := json.Marshal(out); err != nil {
		t.Errorf("%d bars, params %v: %v", n, param, err)
	}
}
