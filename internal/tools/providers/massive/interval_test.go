package massive

import (
	"testing"
	"time"
)

func TestParseInterval(t *testing.T) {
	for s, want := range map[string]struct {
		multiplier int
		timespan   string
		base       int
	}{
		"1m": {1, "minute", 1}, "15min": {15, "minute", 15}, "4h": {4, "hour", 240}, "day": {1, "day", 1},
		"1D": {1, "day", 1}, "2w": {2, "week", 14}, "1M": {1, "month", 31}, "1mo": {1, "month", 31}, "30s": {30, "second", 30},
	} {
		iv, err := parseInterval(s)
		if err != nil || iv.multiplier != want.multiplier || iv.timespan != want.timespan || iv.base != want.base {
			t.Errorf("%s is %+v, %v", s, iv, err)
		}
	}
	for _, s := range []string{"", "5", "0d", "-1d", "1x", "9999y", "99999d"} {
		if iv, err := parseInterval(s); err == nil {
			t.Errorf("%q is %+v, want an error", s, iv)
		}
	}
}

// The time before the end date has to have enough trading hours in it, and can't overflow.
func TestLookback(t *testing.T) {
	for _, s := range []string{"1s", "1m", "1h", "1d", "1w", "1mo", "1q", "1y"} {
		iv, err := parseInterval(s)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range []int{1, 120, iv.maxBars()} {
			got := iv.lookback(n)
			need := time.Duration(n) * iv.length
			if iv.length <= day { // 252 days a year, and 6.5 hours a day
				need = need / 252 * 365
			}
			if iv.length < day {
				need = need / 13 * 48
			}
			if got < need {
				t.Errorf("%d bars of %s need %v, got %v", n, s, need, got)
			}
		}
	}
}
