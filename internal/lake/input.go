package lake

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ParseDay reads a day the way people write it: 2025-01-31, today, yesterday
// or an age like 30d, 6m, 1y.
func ParseDay(s string, today time.Time) (string, error) {
	t := strings.ToLower(strings.TrimSpace(s))
	switch t {
	case "today", "now", "latest":
		return today.Format(DayFormat), nil
	case "yesterday":
		return today.AddDate(0, 0, -1).Format(DayFormat), nil
	}
	head, _, _ := strings.Cut(strings.ReplaceAll(t, " ", "t"), "t")
	for _, f := range []string{DayFormat, "2006/01/02", "20060102"} {
		if d, err := time.Parse(f, head); err == nil {
			return d.Format(DayFormat), nil
		}
	}
	bad := fmt.Errorf("%q isn't a date, use 2025-01-31, today, yesterday, or an age like 30d, 6m, 1y", s)
	age := strings.TrimSpace(strings.TrimSuffix(strings.TrimLeft(t, "-"), "ago"))
	i := strings.IndexFunc(age, func(r rune) bool { return r < '0' || r > '9' })
	if i <= 0 {
		return "", bad
	}
	n, err := strconv.Atoi(age[:i])
	if err != nil || n > 100000 {
		return "", bad
	}
	var d time.Time
	switch strings.TrimSpace(age[i:]) {
	case "d", "day", "days":
		d = today.AddDate(0, 0, -n)
	case "w", "week", "weeks":
		d = today.AddDate(0, 0, -7*n)
	case "m", "mo", "month", "months":
		d = monthsBack(today, n)
	case "y", "year", "years":
		d = monthsBack(today, 12*n)
	default:
		return "", bad
	}
	if d.Year() < 1 {
		return "", bad
	}
	return d.Format(DayFormat), nil
}

// monthsBack stays in the month: a month before March 31 is February 28.
func monthsBack(t time.Time, n int) time.Time {
	d := t.AddDate(0, -n, 0)
	if d.Day() != t.Day() {
		d = d.AddDate(0, 0, -d.Day())
	}
	return d
}

func addDays(day string, n int) string {
	d, err := time.Parse(DayFormat, day)
	if err != nil {
		return day
	}
	return d.AddDate(0, 0, n).Format(DayFormat)
}

var quoteCurrencies = []string{"USDT", "USDC", "USD", "EUR", "GBP", "JPY", "BTC", "ETH", "AUD", "CAD"}

// names are what a ticker can be called in a table, the most likely first.
// Tables of crypto, forex, indices and options have a prefix, and pairs a
// dash: btcusd is X:BTC-USD.
func names(table, ticker string) []string {
	t := strings.TrimPrefix(strings.TrimSpace(ticker), "$")
	if t == "" {
		return nil
	}
	prefix := ""
	for _, p := range [][2]string{{"crypto", "X:"}, {"forex", "C:"}, {"indices", "I:"}, {"options", "O:"}} {
		if strings.Contains(table, p[0]) {
			prefix = p[1]
			break
		}
	}
	if prefix == "X:" || prefix == "C:" {
		pair := strings.NewReplacer("/", "-", "_", "-").Replace(strings.TrimPrefix(strings.ToUpper(t), prefix))
		bare := strings.ReplaceAll(pair, "-", "")
		cut := strings.Index(pair, "-")
		if cut < 0 && prefix == "C:" && len(bare) == 6 {
			cut = 3
		}
		for _, q := range quoteCurrencies {
			if cut < 0 && len(bare) > len(q) && strings.HasSuffix(bare, q) {
				cut = len(bare) - len(q)
			}
		}
		if cut < 0 {
			return []string{prefix + bare}
		}
		return []string{prefix + bare[:cut] + "-" + bare[cut:], prefix + bare}
	}
	if !strings.Contains(t, ":") {
		t = prefix + t
	}
	if up := strings.ToUpper(t); up != t {
		return []string{up, t} // some tickers have small letters, like BACpL
	}
	return []string{t}
}

// splitTickers also takes lists written as text, like "AAPL, MSFT".
func splitTickers(given []string) []string {
	var out []string
	for _, s := range given {
		for _, t := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(",; \n\t", r) }) {
			if !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	}
	return out
}

func inList(v []string) string {
	q := make([]string, len(v))
	for i, s := range v {
		q[i] = quote(s)
	}
	return "(" + strings.Join(q, ", ") + ")"
}
