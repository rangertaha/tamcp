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
		if v != 0 {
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
