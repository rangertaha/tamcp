package talib

import (
	"math"
	"testing"
)

func series(n int) []float64 {
	x := make([]float64, n)
	for i := range x {
		t := float64(i)
		x[i] = 100 + 0.05*t + 6*math.Sin(t*0.11) + 3*math.Cos(t*0.37)
	}
	return x
}

func add(x []float64, d float64) []float64 {
	out := make([]float64, len(x))
	for i := range x {
		out[i] = x[i] + d
	}
	return out
}

// Expected values come from massive-mcp, which has the same indicators in Rust.
func TestValuesMatchMassive(t *testing.T) {
	x := series(200)
	tests := []struct {
		name string
		got  []float64
		want float64
	}{
		{"trix", TRIXFn(x, 10), -0.09037874626711474},
		{"gaussian", GAUSSIANFn(x, 14), 109.90835548835965},
		{"decycler", DECYCLERFn(x, 20), 109.26578241295519},
		{"reflex", REFLEXFn(x, 20), -1.7955718110064158},
		{"hma", HMAFn(x, 14), 108.02763568027986},
		{"zlhma", ZLHMAFn(x, 14), 101.44698634357924},
		{"ultosc", ULTOSCFn(add(x, 1), add(x, -1.5), x, 7, 14, 28), 58.24116638560804},
		{"ultosc reversed", ULTOSCFn(add(x, 1), add(x, -1.5), x, 28, 14, 7), 58.24116638560804},
	}
	for _, tt := range tests {
		if got := tt.got[199]; math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TRIX used to read the smoothed series period-1 bars late.
func TestTRIXFirstValue(t *testing.T) {
	out := TRIXFn(series(200), 10)
	for i, v := range out {
		if !math.IsNaN(v) {
			if i != 28 {
				t.Errorf("first value at %d, want 28", i)
			}
			return
		}
	}
	t.Error("no values")
}

// Used to diverge at period 4.
func TestDecyclerPeriod4(t *testing.T) {
	x := series(200)
	for i, v := range DECYCLERFn(x, 4) {
		if math.IsNaN(v) || math.Abs(v-x[i]) > 20 {
			t.Fatalf("decycler[%d] = %v for input %v", i, v, x[i])
		}
	}
}

func TestIchimokuNegativeDisplacement(t *testing.T) {
	x := series(100)
	_, _, _, _, chikou := ICHIMOKUFn(x, x, x, 9, 26, 52, -26)
	if chikou[50] != x[50] {
		t.Errorf("chikou[50] = %v, want %v", chikou[50], x[50])
	}
}

func TestNullBeforeEnoughData(t *testing.T) {
	x := series(60)
	run := RunRealPeriod("sma", 20, SMAFn)
	out, _, err := run(map[string]any{"values": x})
	if err != nil {
		t.Fatal(err)
	}
	s := jsonSafe(out).(map[string]any)["values"].([]any)
	for i, v := range s {
		if (v == nil) != (i < 19) {
			t.Errorf("sma[%d] = %v", i, v)
		}
	}
	// A real 0 stays 0.
	if v := MOMFn(make([]float64, 5), 2); !math.IsNaN(v[1]) || v[2] != 0 {
		t.Errorf("mom = %v, want NaN NaN 0 0 0", v)
	}
}

// Smoothing used to start on the zeros in front of the RSI.
func TestSmoothingStartsOnFirstValue(t *testing.T) {
	x := series(60)
	rsi, out := RSIFn(x, 14), RSISMOOTHFn(x, 14, 5)
	want := (rsi[14] + rsi[15] + rsi[16] + rsi[17] + rsi[18]) / 5
	if !math.IsNaN(out[17]) || math.Abs(out[18]-want) > 1e-9 {
		t.Errorf("got %v, %v, want NaN, %v", out[17], out[18], want)
	}
}

// The output of one indicator can be the input of another.
func TestLeadingNullsInInput(t *testing.T) {
	entry := func(run func(map[string]any) (any, string, error), positions bool) func(in any) []any {
		return func(in any) []any {
			args, k, n, err := skipNulls(map[string]any{"values": in, "period": 5})
			if err != nil {
				t.Fatal(err)
			}
			out, _, err := run(args)
			if err != nil {
				t.Fatal(err)
			}
			return padNulls(jsonSafe(out), k, n, positions).(map[string]any)["values"].([]any)
		}
	}
	x := series(60)
	rsi := jsonSafe(RSIFn(x, 14)).([]any)
	got, want := entry(RunRealPeriod("ema", 5, EMAFn), false)(rsi), RSISMOOTHFn(x, 14, 5)
	for i := range want {
		if (got[i] == nil) != math.IsNaN(want[i]) || got[i] != nil && got[i] != want[i] {
			t.Errorf("ema(rsi)[%d] = %v, want %v", i, got[i], want[i])
		}
	}

	in := []any{nil, nil, 1.0, 9.0, 2.0, 3.0, 4.0}
	pos := entry(RunRealPeriod("maxindex", 5, MAXINDEXFn), true)(in)
	if len(pos) != 7 || pos[5] != nil || pos[6] != 3.0 {
		t.Errorf("maxindex = %v, want 3 at the end", pos)
	}

	if _, _, _, err := skipNulls(map[string]any{"values": []any{1.0, nil, 2.0}}); err == nil {
		t.Error("null in the middle of a series is accepted")
	}
}
