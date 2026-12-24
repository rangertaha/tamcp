package talib

import "math"

// MAMAFn — MESA Adaptive Moving Average. Returns mama and fama (Following Adaptive MA).
//
// Reuses the Hilbert transform pipeline (htCompute) to estimate the dominant
// cycle phase, then derives an adaptive smoothing factor alpha that varies
// inversely with the rate of phase change. fama follows mama with half its
// alpha, providing a smoother trailing signal.
//
// fastLimit and slowLimit clamp alpha. TA-Lib defaults: fastLimit=0.5, slowLimit=0.05.
func MAMAFn(real []float64, fastLimit, slowLimit float64) (mama, fama []float64) {
	n := len(real)
	mama = warmup(n, htWarmup)
	fama = warmup(n, htWarmup)
	if n <= htWarmup {
		return
	}
	if fastLimit <= 0 {
		fastLimit = 0.5
	}
	if slowLimit <= 0 {
		slowLimit = 0.05
	}
	st := htCompute(real)
	prevPhase := 0.0
	prevMama, prevFama := real[htWarmup-1], real[htWarmup-1]
	for i := htWarmup; i < n; i++ {
		var phase float64
		if st.i1[i] != 0 {
			phase = math.Atan(st.q1[i]/st.i1[i]) * 180 / math.Pi
		}
		deltaPhase := prevPhase - phase
		if deltaPhase < 1 {
			deltaPhase = 1
		}
		alpha := fastLimit / deltaPhase
		if alpha < slowLimit {
			alpha = slowLimit
		}
		if alpha > fastLimit {
			alpha = fastLimit
		}
		mama[i] = alpha*real[i] + (1-alpha)*prevMama
		fama[i] = 0.5*alpha*mama[i] + (1-0.5*alpha)*prevFama
		prevMama, prevFama = mama[i], fama[i]
		prevPhase = phase
	}
	return
}

// MAVPFn — Moving Average with Variable Period.
// periods[i] specifies the lookback for output[i], clamped to [minPeriod, maxPeriod].
// To avoid recomputing identical-period SMAs, results are cached by period value.
func MAVPFn(real, periods []float64, minPeriod, maxPeriod int, t MaType) []float64 {
	n := len(real)
	out := make([]float64, n)
	if n == 0 || len(periods) != n {
		return warmup(n, n)
	}
	if minPeriod < 2 {
		minPeriod = 2
	}
	if maxPeriod < minPeriod {
		maxPeriod = minPeriod
	}
	cache := make(map[int][]float64)
	for i := 0; i < n; i++ {
		p := int(math.Round(periods[i]))
		if p < minPeriod {
			p = minPeriod
		}
		if p > maxPeriod {
			p = maxPeriod
		}
		series, ok := cache[p]
		if !ok {
			series = MA(real, p, t)
			cache[p] = series
		}
		out[i] = series[i]
	}
	return out
}

// sarSide holds the acceleration factors of one side, long or short.
type sarSide struct{ init, step, max float64 }

func newSarSide(init, step, maximum float64) sarSide {
	if init <= 0 {
		init = 0.02
	}
	if step <= 0 {
		step = 0.02
	}
	if maximum <= 0 {
		maximum = 0.2
	}
	return sarSide{math.Min(init, maximum), math.Min(step, maximum), maximum}
}

// SAREXTFn returns the Parabolic SAR with separate factors for long and short.
// A positive startValue starts long at that value, a negative one starts short.
//
// It follows TA_SAREXT, except that the values are positive when short. The
// value of a bar is the stop computed on the bar before it. On a reversal it is
// the last extreme point, moved outside the range of the last two bars.
func SAREXTFn(high, low []float64,
	startValue, offsetOnReverse,
	afInitLong, afLong, afMaxLong,
	afInitShort, afShort, afMaxShort float64) []float64 {

	n := len(high)
	out := warmup(n, 1)
	if n < 2 {
		return out
	}
	longAF := newSarSide(afInitLong, afLong, afMaxLong)
	shortAF := newSarSide(afInitShort, afShort, afMaxShort)

	long := startValue > 0
	if startValue == 0 {
		// Short only when -DM of the second bar is the larger one.
		upMove := high[1] - high[0]
		downMove := low[0] - low[1]
		long = downMove <= 0 || downMove <= upMove
	}

	sar, ep, af := high[0], low[1], shortAF.init
	if long {
		sar, ep, af = low[0], high[1], longAF.init
	}
	if startValue != 0 {
		sar = math.Abs(startValue)
	}

	for i := 1; i < n; i++ {
		// The second bar has no stop from before it, so its range is used alone.
		prev := max(i-1, 1)
		lowest := math.Min(low[prev], low[i])
		highest := math.Max(high[prev], high[i])

		switch {
		case long && low[i] <= sar:
			long = false
			sar = math.Max(ep, highest)
			sar += sar * offsetOnReverse
			out[i] = sar
			ep, af = low[i], shortAF.init
		case !long && high[i] >= sar:
			long = true
			sar = math.Min(ep, lowest)
			sar -= sar * offsetOnReverse
			out[i] = sar
			ep, af = high[i], longAF.init
		default:
			out[i] = sar
			if long && high[i] > ep {
				ep, af = high[i], math.Min(af+longAF.step, longAF.max)
			} else if !long && low[i] < ep {
				ep, af = low[i], math.Min(af+shortAF.step, shortAF.max)
			}
		}

		// Stop for the next bar.
		sar += af * (ep - sar)
		if long {
			sar = math.Min(sar, lowest)
		} else {
			sar = math.Max(sar, highest)
		}
	}
	return out
}

// MACDEXTFn — MACD with separate MA-type selection for fast, slow, and signal lines.
func MACDEXTFn(real []float64, fastPeriod int, fastMA MaType, slowPeriod int, slowMA MaType, signalPeriod int, signalMA MaType) (macd, signal, hist []float64) {
	n := len(real)
	macd = warmup(n, max(fastPeriod, slowPeriod)-1)
	signal = warmup(n, max(fastPeriod, slowPeriod)+signalPeriod-2)
	hist = warmup(n, max(fastPeriod, slowPeriod)+signalPeriod-2)
	if fastPeriod < 1 || slowPeriod < 1 || signalPeriod < 1 {
		return
	}
	if fastPeriod > slowPeriod {
		fastPeriod, slowPeriod = slowPeriod, fastPeriod
		fastMA, slowMA = slowMA, fastMA
	}
	if n < slowPeriod {
		return
	}
	fast := MA(real, fastPeriod, fastMA)
	slow := MA(real, slowPeriod, slowMA)
	tmp := make([]float64, n-(slowPeriod-1))
	for i := slowPeriod - 1; i < n; i++ {
		tmp[i-(slowPeriod-1)] = fast[i] - slow[i]
	}
	sig := MA(tmp, signalPeriod, signalMA)
	for i := slowPeriod - 1; i < n; i++ {
		macd[i] = tmp[i-(slowPeriod-1)]
	}
	signalStart := slowPeriod - 1 + signalPeriod - 1
	for i := signalStart; i < n; i++ {
		signal[i] = sig[i-(slowPeriod-1)]
		hist[i] = macd[i] - signal[i]
	}
	return
}
