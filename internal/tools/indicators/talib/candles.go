package talib

import "math"

// Candlestick patterns, with the rules and default settings of TA-Lib: 100 is
// bullish, -100 bearish and 0 no pattern. TA-Lib doesn't look at the trend
// before a pattern, so a hammer in an uptrend is one too.

// candles are the bars a pattern looks at.
type candles struct{ o, h, l, c []float64 }

// setting is what long, short, near and so on mean: factor times the average
// size of the bars before, or of the bar itself when bars is 0.
type setting struct {
	size   func(k *candles, i int) float64
	bars   int
	factor float64
}

var (
	bodyLong        = setting{(*candles).body, 10, 1}
	bodyShort       = setting{(*candles).body, 10, 1}
	bodyDoji        = setting{(*candles).span, 10, 0.1}
	shadowLong      = setting{(*candles).body, 0, 1}
	shadowVeryLong  = setting{(*candles).body, 0, 2}
	shadowShort     = setting{(*candles).shadow, 10, 1}
	shadowVeryShort = setting{(*candles).span, 10, 0.1}
	near            = setting{(*candles).span, 5, 0.2}
	far             = setting{(*candles).span, 5, 0.6}
	equal           = setting{(*candles).span, 5, 0.05}
)

// penetration is how deep the last candle of a star closes in the first body.
const penetration = 0.3

func (k *candles) avg(s setting, i int) float64 {
	if s.bars == 0 {
		return s.factor * s.size(k, i)
	}
	var sum float64
	for j := i - s.bars; j < i; j++ {
		sum += s.size(k, j)
	}
	return s.factor * (sum / float64(s.bars))
}

func (k *candles) body(i int) float64   { return math.Abs(k.c[i] - k.o[i]) }
func (k *candles) span(i int) float64   { return k.h[i] - k.l[i] }
func (k *candles) shadow(i int) float64 { return (k.span(i) - k.body(i)) / 2 }
func (k *candles) top(i int) float64    { return max(k.o[i], k.c[i]) }
func (k *candles) bottom(i int) float64 { return min(k.o[i], k.c[i]) }
func (k *candles) upper(i int) float64  { return k.h[i] - k.top(i) }
func (k *candles) lower(i int) float64  { return k.bottom(i) - k.l[i] }

func (k *candles) white(i int) bool   { return k.c[i] >= k.o[i] }
func (k *candles) black(i int) bool   { return !k.white(i) }
func (k *candles) long(i int) bool    { return k.body(i) > k.avg(bodyLong, i) }
func (k *candles) short(i int) bool   { return k.body(i) < k.avg(bodyShort, i) }
func (k *candles) doji(i int) bool    { return k.body(i) <= k.avg(bodyDoji, i) }
func (k *candles) noUpper(i int) bool { return k.upper(i) < k.avg(shadowVeryShort, i) }
func (k *candles) noLower(i int) bool { return k.lower(i) < k.avg(shadowVeryShort, i) }

// gapUp and gapDown compare the bodies of bar i and an earlier one.
func (k *candles) gapUp(i, before int) bool   { return k.bottom(i) > k.top(before) }
func (k *candles) gapDown(i, before int) bool { return k.top(i) < k.bottom(before) }

// equal says if two prices are about the same for the bars before i.
func (k *candles) equal(a, b float64, i int) bool {
	d := k.avg(equal, i)
	return a <= b+d && a >= b-d
}

// color is 1 for a white candle and -1 for a black one.
func (k *candles) color(i int) int {
	if k.white(i) {
		return 1
	}
	return -1
}

// signal is bullish or bearish by the color of bar i.
func (k *candles) signal(i int, ok bool) int {
	if !ok {
		return 0
	}
	return k.color(i) * 100
}

func buy(ok bool) int {
	if ok {
		return 100
	}
	return 0
}

func sell(ok bool) int { return -buy(ok) }

// kick is two marubozu of opposite colors with a gap between them.
func (k *candles) kick(i int) bool {
	gap := k.black(i-1) && k.white(i) && k.l[i] > k.h[i-1] || k.white(i-1) && k.black(i) && k.h[i] < k.l[i-1]
	return gap && k.long(i-1) && k.noUpper(i-1) && k.noLower(i-1) && k.long(i) && k.noUpper(i) && k.noLower(i)
}

// harami is a small body inside the long one before it.
func (k *candles) harami(i int, small bool) int {
	if !small || !k.long(i-1) || k.top(i) > k.top(i-1) || k.bottom(i) < k.bottom(i-1) {
		return 0
	}
	if k.top(i) < k.top(i-1) && k.bottom(i) > k.bottom(i-1) {
		return -k.color(i-1) * 100
	}
	return -k.color(i-1) * 80
}

// scan runs a pattern on every bar from first on.
func scan(open, high, low, close []float64, first int, pattern func(k *candles, i int) int) []int {
	k := &candles{open, high, low, close}
	out := make([]int, len(open))
	for i := first; i < len(out); i++ {
		out[i] = pattern(k, i)
	}
	return out
}

// hikkake finds an inside bar followed by a false breakout, and doubles the
// signal when one of the next three bars closes back over the inside bar.
func hikkake(open, high, low, close []float64, first int, inside func(k *candles, i int, up bool) bool) []int {
	var signal, left int
	var top, bottom float64
	out := scan(open, high, low, close, first-3, func(k *candles, i int) int {
		left--
		up, down := k.h[i] > k.h[i-1] && k.l[i] > k.l[i-1], k.h[i] < k.h[i-1] && k.l[i] < k.l[i-1]
		switch {
		case k.h[i-1] < k.h[i-2] && k.l[i-1] > k.l[i-2] && (up || down) && inside(k, i, up):
			signal, left, top, bottom = buy(down)+sell(up), 4, k.h[i-1], k.l[i-1]
			return signal
		case left > 0 && (signal > 0 && k.c[i] > top || signal < 0 && k.c[i] < bottom):
			left = 0
			return 2 * signal
		}
		return 0
	})
	clear(out[:min(first, len(out))])
	return out
}

// CDLHIKKAKEFn: inside bar and a false breakout, 200 or -200 when it is confirmed.
func CDLHIKKAKEFn(open, high, low, close []float64) []int {
	return hikkake(open, high, low, close, 5, func(*candles, int, bool) bool { return true })
}

// CDLHIKKAKEMODFn: hikkake with two inside bars, the first closes near its low or high.
func CDLHIKKAKEMODFn(open, high, low, close []float64) []int {
	return hikkake(open, high, low, close, 10, func(k *candles, i int, up bool) bool {
		if k.h[i-2] >= k.h[i-3] || k.l[i-2] <= k.l[i-3] {
			return false
		}
		if up {
			return k.c[i-2] >= k.h[i-2]-k.avg(near, i-2)
		}
		return k.c[i-2] <= k.l[i-2]+k.avg(near, i-2)
	})
}

// CDL2CROWSFn: long white candle, then two black ones that open above it, the second closes inside it.
func CDL2CROWSFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		return sell(k.white(i-2) && k.black(i-1) && k.gapUp(i-1, i-2) && k.long(i-2) && k.black(i) &&
			k.o[i] < k.o[i-1] && k.o[i] > k.c[i-1] && k.c[i] > k.o[i-2] && k.c[i] < k.c[i-2])
	})
}

// CDL3BLACKCROWSFn: three black candles after a white one, each opens in the body before it and closes near its low.
func CDL3BLACKCROWSFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 13, func(k *candles, i int) int {
		return sell(k.white(i-3) && k.black(i-2) && k.black(i-1) && k.black(i) &&
			k.o[i-1] < k.o[i-2] && k.o[i-1] > k.c[i-2] && k.o[i] < k.o[i-1] && k.o[i] > k.c[i-1] &&
			k.h[i-3] > k.c[i-2] && k.c[i-2] > k.c[i-1] && k.c[i-1] > k.c[i] &&
			k.noLower(i-2) && k.noLower(i-1) && k.noLower(i))
	})
}

// CDL3INSIDEFn: harami that the third candle confirms.
func CDL3INSIDEFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		if !k.long(i-2) || k.body(i-1) > k.avg(bodyShort, i-1) || k.top(i-1) >= k.top(i-2) || k.bottom(i-1) <= k.bottom(i-2) {
			return 0
		}
		if k.white(i - 2) {
			return sell(k.black(i) && k.c[i] < k.o[i-2])
		}
		return buy(k.white(i) && k.c[i] > k.o[i-2])
	})
}

// CDL3LINESTRIKEFn: three candles of one color, and one of the other that takes back all of them.
func CDL3LINESTRIKEFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 8, func(k *candles, i int) int {
		near := func(j int) bool { // opens within or near the body before it
			return k.o[j] >= k.bottom(j-1)-k.avg(near, j-1) && k.o[j] <= k.top(j-1)+k.avg(near, j-1)
		}
		if k.white(i-3) != k.white(i-2) || k.white(i-2) != k.white(i-1) || k.white(i) == k.white(i-1) || !near(i-2) || !near(i-1) {
			return 0
		}
		if k.white(i - 1) {
			return buy(k.c[i-1] > k.c[i-2] && k.c[i-2] > k.c[i-3] && k.o[i] > k.c[i-1] && k.c[i] < k.o[i-3])
		}
		return sell(k.c[i-1] < k.c[i-2] && k.c[i-2] < k.c[i-3] && k.o[i] < k.c[i-1] && k.c[i] > k.o[i-3])
	})
}

// CDL3OUTSIDEFn: engulfing that the third candle confirms.
func CDL3OUTSIDEFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 3, func(k *candles, i int) int {
		if k.white(i - 1) {
			return buy(k.black(i-2) && k.c[i-1] > k.o[i-2] && k.o[i-1] < k.c[i-2] && k.c[i] > k.c[i-1])
		}
		return sell(k.white(i-2) && k.o[i-1] > k.c[i-2] && k.c[i-1] < k.o[i-2] && k.c[i] < k.c[i-1])
	})
}

// CDL3STARSINSOUTHFn: three smaller and smaller black candles with higher lows.
func CDL3STARSINSOUTHFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		return buy(k.black(i-2) && k.black(i-1) && k.black(i) &&
			k.long(i-2) && k.lower(i-2) > k.avg(shadowLong, i-2) &&
			k.body(i-1) < k.body(i-2) && k.o[i-1] > k.c[i-2] && k.o[i-1] <= k.h[i-2] &&
			k.l[i-1] < k.c[i-2] && k.l[i-1] >= k.l[i-2] && k.lower(i-1) > k.avg(shadowVeryShort, i-1) &&
			k.short(i) && k.noLower(i) && k.noUpper(i) && k.l[i] > k.l[i-1] && k.h[i] < k.h[i-1])
	})
}

// CDL3WHITESOLDIERSFn: three white candles, each opens in or near the body before it and closes near its high.
func CDL3WHITESOLDIERSFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		return buy(k.white(i-2) && k.white(i-1) && k.white(i) && k.noUpper(i-2) && k.noUpper(i-1) && k.noUpper(i) &&
			k.c[i] > k.c[i-1] && k.c[i-1] > k.c[i-2] &&
			k.o[i-1] > k.o[i-2] && k.o[i-1] <= k.c[i-2]+k.avg(near, i-2) &&
			k.o[i] > k.o[i-1] && k.o[i] <= k.c[i-1]+k.avg(near, i-1) &&
			k.body(i-1) > k.body(i-2)-k.avg(far, i-2) && k.body(i) > k.body(i-1)-k.avg(far, i-1) &&
			k.body(i) > k.avg(bodyShort, i))
	})
}

// CDLABANDONEDBABYFn: doji with a gap on both sides, shadows included, between two candles of opposite colors.
func CDLABANDONEDBABYFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		if !k.long(i-2) || !k.doji(i-1) || k.body(i) <= k.avg(bodyShort, i) {
			return 0
		}
		if k.white(i - 2) {
			return sell(k.black(i) && k.l[i-1] > k.h[i-2] && k.h[i] < k.l[i-1] && k.c[i] < k.c[i-2]-k.body(i-2)*penetration)
		}
		return buy(k.white(i) && k.h[i-1] < k.l[i-2] && k.l[i] > k.h[i-1] && k.c[i] > k.c[i-2]+k.body(i-2)*penetration)
	})
}

// CDLADVANCEBLOCKFn: three white candles that lose strength: smaller bodies or longer upper shadows.
func CDLADVANCEBLOCKFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		if !k.white(i-2) || !k.white(i-1) || !k.white(i) || k.c[i] <= k.c[i-1] || k.c[i-1] <= k.c[i-2] ||
			k.o[i-1] <= k.o[i-2] || k.o[i-1] > k.c[i-2]+k.avg(near, i-2) ||
			k.o[i] <= k.o[i-1] || k.o[i] > k.c[i-1]+k.avg(near, i-1) ||
			!k.long(i-2) || k.upper(i-2) >= k.avg(shadowShort, i-2) {
			return 0
		}
		b1, b2, b3 := k.body(i-2), k.body(i-1), k.body(i)
		return sell(b2 < b1-k.avg(far, i-2) && b3 < b2+k.avg(near, i-1) ||
			b3 < b2-k.avg(far, i-1) ||
			b3 < b2 && b2 < b1 && (k.upper(i) > k.avg(shadowShort, i) || k.upper(i-1) > k.avg(shadowShort, i-1)) ||
			b3 < b2 && k.upper(i) > k.avg(shadowLong, i))
	})
}

// CDLBELTHOLDFn: long candle that opens at its low (white) or high (black).
func CDLBELTHOLDFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 10, func(k *candles, i int) int {
		return k.signal(i, k.long(i) && (k.white(i) && k.noLower(i) || k.black(i) && k.noUpper(i)))
	})
}

// CDLBREAKAWAYFn: gap in the direction of a long candle, two more candles that way, and one that closes in the gap.
func CDLBREAKAWAYFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 14, func(k *candles, i int) int {
		if !k.long(i-4) || k.white(i-4) != k.white(i-3) || k.white(i-3) != k.white(i-1) || k.white(i-1) == k.white(i) {
			return 0
		}
		if k.black(i - 4) {
			return buy(k.gapDown(i-3, i-4) && k.h[i-2] < k.h[i-3] && k.l[i-2] < k.l[i-3] &&
				k.h[i-1] < k.h[i-2] && k.l[i-1] < k.l[i-2] && k.c[i] > k.o[i-3] && k.c[i] < k.c[i-4])
		}
		return sell(k.gapUp(i-3, i-4) && k.h[i-2] > k.h[i-3] && k.l[i-2] > k.l[i-3] &&
			k.h[i-1] > k.h[i-2] && k.l[i-1] > k.l[i-2] && k.c[i] < k.o[i-3] && k.c[i] > k.c[i-4])
	})
}

// CDLCLOSINGMARUBOZUFn: long candle that closes at its high (white) or low (black).
func CDLCLOSINGMARUBOZUFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 10, func(k *candles, i int) int {
		return k.signal(i, k.long(i) && (k.white(i) && k.noUpper(i) || k.black(i) && k.noLower(i)))
	})
}

// CDLCONCEALBABYSWALLFn: four black candles: two without shadows, one with a gap and an upper shadow, and one that engulfs it.
func CDLCONCEALBABYSWALLFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 13, func(k *candles, i int) int {
		return buy(k.black(i-3) && k.black(i-2) && k.black(i-1) && k.black(i) &&
			k.noLower(i-3) && k.noUpper(i-3) && k.noLower(i-2) && k.noUpper(i-2) &&
			k.gapDown(i-1, i-2) && k.upper(i-1) > k.avg(shadowVeryShort, i-1) && k.h[i-1] > k.c[i-2] &&
			k.h[i] > k.h[i-1] && k.l[i] < k.l[i-1])
	})
}

// CDLCOUNTERATTACKFn: two long candles of opposite colors with the same close.
func CDLCOUNTERATTACKFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return k.signal(i, k.white(i-1) != k.white(i) && k.long(i-1) && k.long(i) && k.equal(k.c[i], k.c[i-1], i-1))
	})
}

// CDLDARKCLOUDCOVERFn: long white candle, then a black one that opens above its high and closes deep in its body.
func CDLDARKCLOUDCOVERFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return sell(k.white(i-1) && k.long(i-1) && k.black(i) && k.o[i] > k.h[i-1] &&
			k.c[i] > k.o[i-1] && k.c[i] < k.c[i-1]-k.body(i-1)*0.5)
	})
}

// CDLDOJIFn: open and close are about equal.
func CDLDOJIFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 10, func(k *candles, i int) int {
		return buy(k.doji(i))
	})
}

// CDLDOJISTARFn: long candle and a doji with a gap in its direction.
func CDLDOJISTARFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		if !k.long(i-1) || !k.doji(i) {
			return 0
		}
		if k.white(i - 1) {
			return sell(k.gapUp(i, i-1))
		}
		return buy(k.gapDown(i, i-1))
	})
}

// CDLDRAGONFLYDOJIFn: doji with only a lower shadow.
func CDLDRAGONFLYDOJIFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 10, func(k *candles, i int) int {
		return buy(k.doji(i) && k.noUpper(i) && k.lower(i) > k.avg(shadowVeryShort, i))
	})
}

// CDLENGULFINGFn: body that engulfs one of the other color. It is 80 when one end of the bodies is equal.
func CDLENGULFINGFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 2, func(k *candles, i int) int {
		if k.white(i) == k.white(i-1) || k.top(i) < k.top(i-1) || k.bottom(i) > k.bottom(i-1) {
			return 0
		}
		switch top, bottom := k.top(i) > k.top(i-1), k.bottom(i) < k.bottom(i-1); {
		case top && bottom:
			return k.color(i) * 100
		case top || bottom:
			return k.color(i) * 80
		}
		return 0
	})
}

// CDLEVENINGDOJISTARFn: long white candle, a doji above it, and a black candle that closes deep in the first body.
func CDLEVENINGDOJISTARFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		return sell(k.white(i-2) && k.long(i-2) && k.gapUp(i-1, i-2) && k.doji(i-1) &&
			k.black(i) && k.body(i) > k.avg(bodyShort, i) && k.c[i] < k.c[i-2]-k.body(i-2)*penetration)
	})
}

// CDLEVENINGSTARFn: long white candle, a short one above it, and a black candle that closes deep in the first body.
func CDLEVENINGSTARFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		return sell(k.white(i-2) && k.long(i-2) && k.gapUp(i-1, i-2) && k.body(i-1) <= k.avg(bodyShort, i-1) &&
			k.black(i) && k.body(i) > k.avg(bodyShort, i) && k.c[i] < k.c[i-2]-k.body(i-2)*penetration)
	})
}

// CDLGAPSIDESIDEWHITEFn: two alike white candles side by side after a gap.
func CDLGAPSIDESIDEWHITEFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 7, func(k *candles, i int) int {
		if !k.white(i-1) || !k.white(i) || !k.equal(k.o[i], k.o[i-1], i-1) || math.Abs(k.body(i)-k.body(i-1)) > k.avg(near, i-1) {
			return 0
		}
		if k.gapUp(i-1, i-2) {
			return buy(k.gapUp(i, i-2))
		}
		return sell(k.gapDown(i-1, i-2) && k.gapDown(i, i-2))
	})
}

// CDLGRAVESTONEDOJIFn: doji with only an upper shadow. It is 100 like in TA-Lib, also when it is bearish.
func CDLGRAVESTONEDOJIFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 10, func(k *candles, i int) int {
		return buy(k.doji(i) && k.noLower(i) && k.upper(i) > k.avg(shadowVeryShort, i))
	})
}

// CDLHAMMERFn: short body with a long lower shadow, under or near the low before it.
func CDLHAMMERFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return buy(k.short(i) && k.lower(i) > k.avg(shadowLong, i) && k.noUpper(i) && k.bottom(i) <= k.l[i-1]+k.avg(near, i-1))
	})
}

// CDLHANGINGMANFn: short body with a long lower shadow, above or near the high before it.
func CDLHANGINGMANFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return sell(k.short(i) && k.lower(i) > k.avg(shadowLong, i) && k.noUpper(i) && k.bottom(i) >= k.h[i-1]-k.avg(near, i-1))
	})
}

// CDLHARAMIFn: short body inside a long one. It is 80 when one end of the bodies is equal.
func CDLHARAMIFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return k.harami(i, k.body(i) <= k.avg(bodyShort, i))
	})
}

// CDLHARAMICROSSFn: doji inside a long body. It is 80 when one end of the bodies is equal.
func CDLHARAMICROSSFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return k.harami(i, k.doji(i))
	})
}

// CDLHIGHWAVEFn: short body with very long shadows.
func CDLHIGHWAVEFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 10, func(k *candles, i int) int {
		return k.signal(i, k.short(i) && k.upper(i) > k.avg(shadowVeryLong, i) && k.lower(i) > k.avg(shadowVeryLong, i))
	})
}

// CDLHOMINGPIGEONFn: short black body inside a long black one.
func CDLHOMINGPIGEONFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return buy(k.black(i-1) && k.black(i) && k.long(i-1) && k.body(i) <= k.avg(bodyShort, i) &&
			k.o[i] < k.o[i-1] && k.c[i] > k.c[i-1])
	})
}

// CDLIDENTICAL3CROWSFn: three black candles that close near their low, each opens at the close before it.
func CDLIDENTICAL3CROWSFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		return sell(k.black(i-2) && k.black(i-1) && k.black(i) && k.noLower(i-2) && k.noLower(i-1) && k.noLower(i) &&
			k.c[i-2] > k.c[i-1] && k.c[i-1] > k.c[i] &&
			k.equal(k.o[i-1], k.c[i-2], i-2) && k.equal(k.o[i], k.c[i-1], i-1))
	})
}

// CDLINNECKFn: long black candle, then a white one that opens under its low and closes just in its body.
func CDLINNECKFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return sell(k.black(i-1) && k.long(i-1) && k.white(i) && k.o[i] < k.l[i-1] &&
			k.c[i] >= k.c[i-1] && k.c[i] <= k.c[i-1]+k.avg(equal, i-1))
	})
}

// CDLINVERTEDHAMMERFn: short body with a long upper shadow and a gap down.
func CDLINVERTEDHAMMERFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return buy(k.gapDown(i, i-1) && k.short(i) && k.upper(i) > k.avg(shadowLong, i) && k.noLower(i))
	})
}

// CDLKICKINGFn: two marubozu of opposite colors with a gap.
func CDLKICKINGFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return k.signal(i, k.kick(i))
	})
}

// CDLKICKINGBYLENGTHFn: two marubozu of opposite colors with a gap, the longer one has the direction.
func CDLKICKINGBYLENGTHFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		if k.body(i) > k.body(i-1) {
			return k.signal(i, k.kick(i))
		}
		return k.signal(i-1, k.kick(i))
	})
}

// CDLLADDERBOTTOMFn: three falling black candles, a black one with an upper shadow, and a white one above it.
func CDLLADDERBOTTOMFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 14, func(k *candles, i int) int {
		return buy(k.black(i-4) && k.black(i-3) && k.black(i-2) && k.o[i-4] > k.o[i-3] && k.o[i-3] > k.o[i-2] &&
			k.c[i-4] > k.c[i-3] && k.c[i-3] > k.c[i-2] &&
			k.black(i-1) && k.upper(i-1) > k.avg(shadowVeryShort, i-1) &&
			k.white(i) && k.o[i] > k.o[i-1] && k.c[i] > k.h[i-1])
	})
}

// CDLLONGLEGGEDDOJIFn: doji with a long shadow.
func CDLLONGLEGGEDDOJIFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 10, func(k *candles, i int) int {
		return buy(k.doji(i) && (k.lower(i) > k.avg(shadowLong, i) || k.upper(i) > k.avg(shadowLong, i)))
	})
}

// CDLLONGLINEFn: long body with short shadows.
func CDLLONGLINEFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 10, func(k *candles, i int) int {
		return k.signal(i, k.long(i) && k.upper(i) < k.avg(shadowShort, i) && k.lower(i) < k.avg(shadowShort, i))
	})
}

// CDLMARUBOZUFn: long body without shadows.
func CDLMARUBOZUFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 10, func(k *candles, i int) int {
		return k.signal(i, k.long(i) && k.noUpper(i) && k.noLower(i))
	})
}

// CDLMATCHINGLOWFn: two black candles with the same close.
func CDLMATCHINGLOWFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 6, func(k *candles, i int) int {
		return buy(k.black(i-1) && k.black(i) && k.equal(k.c[i], k.c[i-1], i-1))
	})
}

// CDLMATHOLDFn: long white candle, three short ones that stay in its upper half, and a white one above them all.
func CDLMATHOLDFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 14, func(k *candles, i int) int {
		if !k.white(i-4) || !k.black(i-3) || !k.white(i) || !k.long(i-4) || !k.short(i-3) || !k.short(i-2) || !k.short(i-1) {
			return 0
		}
		floor := k.c[i-4] - k.body(i-4)*0.5
		return buy(k.gapUp(i-3, i-4) && k.bottom(i-2) < k.c[i-4] && k.bottom(i-1) < k.c[i-4] &&
			k.bottom(i-2) > floor && k.bottom(i-1) > floor && k.top(i-2) < k.o[i-3] && k.top(i-1) < k.top(i-2) &&
			k.o[i] > k.c[i-1] && k.c[i] > max(k.h[i-3], k.h[i-2], k.h[i-1]))
	})
}

// CDLMORNINGDOJISTARFn: long black candle, a doji under it, and a white candle that closes deep in the first body.
func CDLMORNINGDOJISTARFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		return buy(k.black(i-2) && k.long(i-2) && k.gapDown(i-1, i-2) && k.doji(i-1) &&
			k.white(i) && k.body(i) > k.avg(bodyShort, i) && k.c[i] > k.c[i-2]+k.body(i-2)*penetration)
	})
}

// CDLMORNINGSTARFn: long black candle, a short one under it, and a white candle that closes deep in the first body.
func CDLMORNINGSTARFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		return buy(k.black(i-2) && k.long(i-2) && k.gapDown(i-1, i-2) && k.body(i-1) <= k.avg(bodyShort, i-1) &&
			k.white(i) && k.body(i) > k.avg(bodyShort, i) && k.c[i] > k.c[i-2]+k.body(i-2)*penetration)
	})
}

// CDLONNECKFn: long black candle, then a white one that opens under its low and closes at it.
func CDLONNECKFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return sell(k.black(i-1) && k.long(i-1) && k.white(i) && k.o[i] < k.l[i-1] && k.equal(k.c[i], k.l[i-1], i-1))
	})
}

// CDLPIERCINGFn: long black candle, then a long white one that opens under its low and closes above its middle.
func CDLPIERCINGFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return buy(k.black(i-1) && k.long(i-1) && k.white(i) && k.long(i) && k.o[i] < k.l[i-1] &&
			k.c[i] < k.o[i-1] && k.c[i] > k.c[i-1]+k.body(i-1)*0.5)
	})
}

// CDLRICKSHAWMANFn: doji with two long shadows and the body near the middle.
func CDLRICKSHAWMANFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 10, func(k *candles, i int) int {
		mid, d := k.l[i]+(k.h[i]-k.l[i])/2, k.avg(near, i)
		return buy(k.doji(i) && k.lower(i) > k.avg(shadowLong, i) && k.upper(i) > k.avg(shadowLong, i) &&
			k.bottom(i) <= mid+d && k.top(i) >= mid-d)
	})
}

// CDLRISEFALL3METHODSFn: long candle, three short ones against it within its range, and a long one that goes on.
func CDLRISEFALL3METHODSFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 14, func(k *candles, i int) int {
		if k.white(i-4) == k.white(i-3) || k.white(i-3) != k.white(i-2) || k.white(i-2) != k.white(i-1) || k.white(i-1) == k.white(i) ||
			!k.long(i-4) || !k.short(i-3) || !k.short(i-2) || !k.short(i-1) || !k.long(i) {
			return 0
		}
		for j := i - 3; j < i; j++ {
			if k.bottom(j) >= k.h[i-4] || k.top(j) <= k.l[i-4] {
				return 0
			}
		}
		s := float64(k.color(i - 4))
		return k.signal(i-4, s*k.c[i-2] < s*k.c[i-3] && s*k.c[i-1] < s*k.c[i-2] && s*k.o[i] > s*k.c[i-1] && s*k.c[i] > s*k.c[i-4])
	})
}

// CDLSEPARATINGLINESFn: two candles of opposite colors with the same open, the second is a long belt hold.
func CDLSEPARATINGLINESFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return k.signal(i, k.white(i-1) != k.white(i) && k.equal(k.o[i], k.o[i-1], i-1) && k.long(i) &&
			(k.white(i) && k.noLower(i) || k.black(i) && k.noUpper(i)))
	})
}

// CDLSHOOTINGSTARFn: short body with a long upper shadow and a gap up.
func CDLSHOOTINGSTARFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return sell(k.gapUp(i, i-1) && k.short(i) && k.upper(i) > k.avg(shadowLong, i) && k.noLower(i))
	})
}

// CDLSHORTLINEFn: short body with short shadows.
func CDLSHORTLINEFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 10, func(k *candles, i int) int {
		return k.signal(i, k.short(i) && k.upper(i) < k.avg(shadowShort, i) && k.lower(i) < k.avg(shadowShort, i))
	})
}

// CDLSPINNINGTOPFn: short body with shadows longer than it.
func CDLSPINNINGTOPFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 10, func(k *candles, i int) int {
		return k.signal(i, k.short(i) && k.upper(i) > k.body(i) && k.lower(i) > k.body(i))
	})
}

// CDLSTALLEDPATTERNFn: two long white candles and a short one at the top of the second.
func CDLSTALLEDPATTERNFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		return sell(k.white(i-2) && k.white(i-1) && k.white(i) && k.c[i] > k.c[i-1] && k.c[i-1] > k.c[i-2] &&
			k.long(i-2) && k.long(i-1) && k.noUpper(i-1) && k.o[i-1] > k.o[i-2] && k.o[i-1] <= k.c[i-2]+k.avg(near, i-2) &&
			k.short(i) && k.o[i] >= k.c[i-1]-k.body(i)-k.avg(near, i-1))
	})
}

// CDLSTICKSANDWICHFn: white candle between two black ones with the same close.
func CDLSTICKSANDWICHFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 7, func(k *candles, i int) int {
		return buy(k.black(i-2) && k.white(i-1) && k.black(i) && k.l[i-1] > k.c[i-2] && k.equal(k.c[i], k.c[i-2], i-2))
	})
}

// CDLTAKURIFn: doji with a very long lower shadow and no upper one.
func CDLTAKURIFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 10, func(k *candles, i int) int {
		return buy(k.doji(i) && k.noUpper(i) && k.lower(i) > k.avg(shadowVeryLong, i))
	})
}

// CDLTASUKIGAPFn: gap, and a candle of the other color that closes in it.
func CDLTASUKIGAPFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 7, func(k *candles, i int) int {
		if k.white(i-1) == k.white(i) || k.o[i] <= k.bottom(i-1) || k.o[i] >= k.top(i-1) ||
			math.Abs(k.body(i-1)-k.body(i)) >= k.avg(near, i-1) {
			return 0
		}
		if k.white(i - 1) {
			return buy(k.gapUp(i-1, i-2) && k.c[i] < k.o[i-1] && k.c[i] > k.top(i-2))
		}
		return sell(k.gapDown(i-1, i-2) && k.c[i] > k.o[i-1] && k.c[i] < k.bottom(i-2))
	})
}

// CDLTHRUSTINGFn: long black candle, then a white one that opens under its low and closes in the lower half of its body.
func CDLTHRUSTINGFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 11, func(k *candles, i int) int {
		return sell(k.black(i-1) && k.long(i-1) && k.white(i) && k.o[i] < k.l[i-1] &&
			k.c[i] > k.c[i-1]+k.avg(equal, i-1) && k.c[i] <= k.c[i-1]+k.body(i-1)*0.5)
	})
}

// CDLTRISTARFn: three doji, the second with a gap.
func CDLTRISTARFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		if d := k.avg(bodyDoji, i-2); k.body(i-2) > d || k.body(i-1) > d || k.body(i) > d {
			return 0
		}
		if k.gapUp(i-1, i-2) {
			return sell(k.top(i) < k.top(i-1))
		}
		return buy(k.gapDown(i-1, i-2) && k.bottom(i) > k.bottom(i-1))
	})
}

// CDLUNIQUE3RIVERFn: long black candle, a black one inside it with a lower low, and a short white one.
func CDLUNIQUE3RIVERFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		return buy(k.black(i-2) && k.long(i-2) && k.black(i-1) && k.c[i-1] > k.c[i-2] && k.o[i-1] <= k.o[i-2] &&
			k.l[i-1] < k.l[i-2] && k.white(i) && k.short(i) && k.o[i] > k.l[i-1])
	})
}

// CDLUPSIDEGAP2CROWSFn: long white candle and two black ones above it, the second engulfs the first.
func CDLUPSIDEGAP2CROWSFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 12, func(k *candles, i int) int {
		return sell(k.white(i-2) && k.long(i-2) && k.black(i-1) && k.body(i-1) <= k.avg(bodyShort, i-1) && k.gapUp(i-1, i-2) &&
			k.black(i) && k.o[i] > k.o[i-1] && k.c[i] < k.c[i-1] && k.c[i] > k.c[i-2])
	})
}

// CDLXSIDEGAP3METHODSFn: two candles of one color with a gap, and one of the other color that fills it.
func CDLXSIDEGAP3METHODSFn(open, high, low, close []float64) []int {
	return scan(open, high, low, close, 2, func(k *candles, i int) int {
		if k.white(i-2) != k.white(i-1) || k.white(i-1) == k.white(i) || k.o[i] >= k.top(i-1) || k.o[i] <= k.bottom(i-1) ||
			k.c[i] >= k.top(i-2) || k.c[i] <= k.bottom(i-2) {
			return 0
		}
		if k.white(i - 2) {
			return buy(k.gapUp(i-1, i-2))
		}
		return sell(k.gapDown(i-1, i-2))
	})
}
