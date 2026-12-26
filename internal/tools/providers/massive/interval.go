package massive

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// maxBase is the most base bars Massive reads for one request.
const maxBase = 50000

const day = 24 * time.Hour

// interval is a bar size like 5m or 1d.
type interval struct {
	multiplier int
	timespan   string // name in the API
	base       int    // base bars in one bar: seconds, minutes or days
	length     time.Duration
}

var intervalRe = regexp.MustCompile(`^(\d{0,4})\s*([a-zA-Z]+)$`)

func parseInterval(s string) (interval, error) {
	bad := fmt.Errorf("interval %q is not valid, use a number and a unit like 1m, 5m, 1h, 1d, 1w or 1mo", s)
	m := intervalRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return interval{}, bad
	}
	n := 1
	if m[1] != "" {
		n, _ = strconv.Atoi(m[1])
	}
	if n < 1 {
		return interval{}, bad
	}
	unit := strings.ToLower(m[2])
	if m[2] == "M" { // 1M is a month, 1m a minute
		unit = "mo"
	}
	iv := interval{multiplier: n}
	switch unit {
	case "s", "sec", "second", "seconds":
		iv.timespan, iv.base, iv.length = "second", n, time.Second
	case "m", "min", "minute", "minutes":
		iv.timespan, iv.base, iv.length = "minute", n, time.Minute
	case "h", "hr", "hour", "hours":
		iv.timespan, iv.base, iv.length = "hour", 60*n, time.Hour
	case "d", "day", "days":
		iv.timespan, iv.base, iv.length = "day", n, day
	case "w", "wk", "week", "weeks":
		iv.timespan, iv.base, iv.length = "week", 7*n, 7*day
	case "mo", "month", "months":
		iv.timespan, iv.base, iv.length = "month", 31*n, 31*day
	case "q", "quarter", "quarters":
		iv.timespan, iv.base, iv.length = "quarter", 92*n, 92*day
	case "y", "yr", "year", "years":
		iv.timespan, iv.base, iv.length = "year", 366*n, 366*day
	default:
		return interval{}, bad
	}
	iv.length *= time.Duration(n)
	if iv.maxBars() < 1 {
		return interval{}, fmt.Errorf("interval %q is too long", s)
	}
	return iv, nil
}

// maxBars is how many bars fit in one request, with one to spare because the last can be cut off.
func (iv interval) maxBars() int { return maxBase/iv.base - 1 }

// lookback is a time that has at least n bars in it. Stocks trade 6.5 hours on about 250 days a year.
func (iv interval) lookback(n int) time.Duration {
	d := time.Duration(n) * iv.length
	if iv.length < day {
		d = d * 24 / 6
	}
	return d + d/2 + 10*day // d*3 can overflow
}

// parseTime reads a date or an RFC3339 time, and returns it the way the API takes it.
func parseTime(name, s string) (time.Time, string, error) {
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t, s, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return t, "", fmt.Errorf("%s %q is not a date, use 2025-01-31 or 2025-01-31T15:04:05Z", name, s)
	}
	return t, strconv.FormatInt(t.UnixMilli(), 10), nil
}

// prefixes are what tickers start with in each market.
var prefixes = map[string]string{
	"stocks": "", "options": "O:", "indices": "I:", "crypto": "X:", "forex": "C:", "fx": "C:",
}

// ticker returns the symbol as Massive writes it. Case matters there (BACpA is a preferred stock), so
// only a symbol without capitals is changed.
func ticker(symbol, market string) (string, error) {
	symbol = strings.TrimSpace(symbol)
	if symbol == "" {
		return "", fmt.Errorf("symbol is empty, give a ticker like AAPL")
	}
	prefix, ok := prefixes[market]
	if !ok {
		return "", fmt.Errorf("market %q is not valid, use stocks, options, indices, crypto or forex", market)
	}
	if strings.ToLower(symbol) == symbol {
		symbol = strings.ToUpper(symbol)
	}
	if !strings.HasPrefix(symbol, prefix) {
		symbol = prefix + symbol
	}
	return symbol, nil
}
