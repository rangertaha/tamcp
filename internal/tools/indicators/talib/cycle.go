package talib

import "math"

// Hilbert Transform indicators, based on John Ehlers' adaptive cycle analysis.
// They share one pipeline: 4-bar smoothing, detrender, in-phase and quadrature
// parts, and the dominant cycle period from the angle between them.
//
// The pipeline feeds back on itself, so where it starts changes the first
// values. The start bars and lookbacks are those of TA-Lib.
const (
	htShortStart = 12 // HT_DCPERIOD, HT_PHASOR and MAMA
	htLongStart  = 37 // the ones that use the phase or the trendline
	htShort      = 32 // bars before the first value
	htLong       = 63
)

// htState holds the pipeline values of every bar.
type htState struct {
	start        int
	smooth       []float64 // 4-bar weighted average of price
	i1, q1       []float64 // in-phase and quadrature
	smoothPeriod []float64 // dominant cycle period
}

// hilbert is the Hilbert transform filter at bar i.
func hilbert(x []float64, i int, adj float64) float64 {
	return (0.0962*x[i] + 0.5769*x[i-2] - 0.5769*x[i-4] - 0.0962*x[i-6]) * adj
}

// htCompute runs the pipeline from bar start on. All values before it are 0.
func htCompute(price []float64, start int) *htState {
	n := len(price)
	series := func() []float64 { return make([]float64, n) }
	s := &htState{start: start, smooth: series(), i1: series(), q1: series(), smoothPeriod: series()}
	detrender, jI, jQ := series(), series(), series()
	var i2, q2, re, im, period float64
	for i := start; i < n; i++ {
		s.smooth[i] = (4*price[i] + 3*price[i-1] + 2*price[i-2] + price[i-3]) / 10
		adj := 0.075*period + 0.54
		detrender[i] = hilbert(s.smooth, i, adj)
		s.q1[i] = hilbert(detrender, i, adj)
		s.i1[i] = detrender[i-3]
		jI[i] = hilbert(s.i1, i, adj)
		jQ[i] = hilbert(s.q1, i, adj)

		prevI2, prevQ2, prev := i2, q2, period
		i2 = 0.2*(s.i1[i]-jQ[i]) + 0.8*i2
		q2 = 0.2*(s.q1[i]+jI[i]) + 0.8*q2
		re = 0.2*(i2*prevI2+q2*prevQ2) + 0.8*re
		im = 0.2*(i2*prevQ2-q2*prevI2) + 0.8*im
		if im != 0 && re != 0 {
			period = 2 * math.Pi / math.Atan(im/re)
		}
		period = max(min(period, 1.5*prev), 0.67*prev)
		period = min(max(period, 6), 50)
		period = 0.2*period + 0.8*prev
		s.smoothPeriod[i] = 0.33*period + 0.67*s.smoothPeriod[i-1]
	}
	return s
}

// cycle is the dominant cycle period of bar i in whole bars.
func (s *htState) cycle(i int) int { return int(s.smoothPeriod[i] + 0.5) }

// phase returns the dominant cycle phase in degrees.
func (s *htState) phase() []float64 {
	out := make([]float64, len(s.smooth))
	var phase float64
	for i := s.start; i < len(out); i++ {
		var re, im float64
		n := s.cycle(i)
		for j := 0; j < n; j++ {
			sin, cos := math.Sincos(2 * math.Pi * float64(j) / float64(n))
			re += sin * s.smooth[i-j]
			im += cos * s.smooth[i-j]
		}
		switch {
		case im != 0:
			phase = math.Atan(re/im) * 180 / math.Pi
		case re < 0:
			phase -= 90
		case re > 0:
			phase += 90
		}
		// 90 degrees, and one bar for the lag of the 4-bar average.
		phase += 90 + 360/s.smoothPeriod[i]
		if im < 0 {
			phase += 180
		}
		if phase > 315 {
			phase -= 360
		}
		out[i] = phase
	}
	return out
}

// trendline averages the price over the dominant cycle, and smooths that over 4 bars.
func (s *htState) trendline(price []float64) []float64 {
	out := make([]float64, len(price))
	var t1, t2, t3 float64
	for i := s.start; i < len(price); i++ {
		var t float64
		if n := s.cycle(i); n > 0 {
			t = windowSum(price, i, n) / float64(n)
		}
		out[i] = (4*t + 3*t1 + 2*t2 + t3) / 10
		t1, t2, t3 = t, t1, t2
	}
	return out
}

// sineWave returns the sine of a phase in degrees, and the sine 45 degrees ahead.
func sineWave(phase float64) (sine, lead float64) {
	return math.Sin(phase * math.Pi / 180), math.Sin((phase + 45) * math.Pi / 180)
}

// blank sets the first k values to NaN.
func blank(x []float64, k int) []float64 {
	for i := 0; i < k && i < len(x); i++ {
		x[i] = math.NaN()
	}
	return x
}

// HTTRENDLINEFn — Hilbert Transform Instantaneous Trendline.
func HTTRENDLINEFn(real []float64) []float64 {
	return blank(htCompute(real, htLongStart).trendline(real), htLong)
}

// HTDCPERIODFn — Dominant Cycle Period (smoothed).
func HTDCPERIODFn(real []float64) []float64 {
	return blank(htCompute(real, htShortStart).smoothPeriod, htShort)
}

// HTDCPHASEFn — Dominant Cycle Phase, in degrees.
func HTDCPHASEFn(real []float64) []float64 {
	return blank(htCompute(real, htLongStart).phase(), htLong)
}

// HTPHASORFn — Hilbert Transform Phasor Components: in-phase and quadrature.
func HTPHASORFn(real []float64) (inPhase, quadrature []float64) {
	s := htCompute(real, htShortStart)
	return blank(s.i1, htShort), blank(s.q1, htShort)
}

// HTSINEFn — Hilbert Transform SineWave: sin(phase) and sin(phase + 45°).
// The two lines cross one or two bars before a cycle turns.
func HTSINEFn(real []float64) (sine, leadSine []float64) {
	sine, leadSine = HTDCPHASEFn(real), make([]float64, len(real))
	for i, p := range sine {
		sine[i], leadSine[i] = sineWave(p)
	}
	return
}

// HTTRENDMODEFn — 1 when the market trends, 0 when it cycles.
//
// It cycles for half a period after the sine lines cross, and while the phase
// moves at about the speed of the cycle. A price 1.5% or more away from the
// trendline is always a trend.
func HTTRENDMODEFn(real []float64) []float64 {
	s := htCompute(real, htLongStart)
	phase, line := s.phase(), s.trendline(real)
	out := make([]float64, len(real))
	var days int
	var prevPhase, prevSine, prevLead float64
	for i := s.start; i < len(real); i++ {
		sine, lead := sineWave(phase[i])
		if sine > lead && prevSine <= prevLead || sine < lead && prevSine >= prevLead {
			days = 0
		}
		days++
		period, move := s.smoothPeriod[i], phase[i]-prevPhase
		cycles := float64(days) < 0.5*period || move > 0.67*360/period && move < 1.5*360/period
		far := line[i] != 0 && math.Abs((s.smooth[i]-line[i])/line[i]) >= 0.015
		if far || !cycles {
			out[i] = 1
		}
		prevPhase, prevSine, prevLead = phase[i], sine, lead
	}
	return blank(out, htLong)
}
