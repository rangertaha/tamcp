package lake

import (
	"fmt"
	"strings"
)

// Dataset is a kind of file that can be downloaded, and the table it goes to.
type Dataset struct {
	Table  string `json:"table"`
	Prefix string `json:"prefix"`
	// Bars are sorted by ticker and time. Trades and quotes stay in the order
	// of the file.
	Bars bool `json:"-"`
	// types of the columns, for files that are documented
	types map[string]string
	// rest is set when it comes from the REST API
	rest *restTable
}

// Doc says what is in a table of the REST API.
func (d Dataset) Doc() string {
	if d.rest == nil {
		return ""
	}
	return d.rest.Doc
}

// LiveOnly says if the table only gets rows from a live feed.
func (d Dataset) LiveOnly() bool { return strings.HasPrefix(d.Prefix, livePrefix) }

// Snapshot says if the table is downloaded as a whole, without days.
func (d Dataset) Snapshot() bool { return d.rest != nil && d.rest.Day == "" }

var barTypes = map[string]string{
	"ticker": "VARCHAR", "volume": "DOUBLE", "open": "DOUBLE", "close": "DOUBLE", "high": "DOUBLE",
	"low": "DOUBLE", "window_start": "BIGINT", "transactions": "BIGINT",
}

var tradeTypes = map[string]string{
	"ticker": "VARCHAR", "conditions": "VARCHAR", "correction": "BIGINT", "exchange": "BIGINT", "id": "VARCHAR",
	"participant_timestamp": "BIGINT", "price": "DOUBLE", "sequence_number": "BIGINT", "sip_timestamp": "BIGINT",
	"size": "DOUBLE", "tape": "BIGINT", "trf_id": "BIGINT", "trf_timestamp": "BIGINT",
}

var datasets = []Dataset{
	{"stocks_day", "us_stocks_sip/day_aggs_v1", true, barTypes, nil},
	{"stocks_minute", "us_stocks_sip/minute_aggs_v1", true, barTypes, nil},
	{"stocks_trades", "us_stocks_sip/trades_v1", false, tradeTypes, nil},
	{"stocks_quotes", "us_stocks_sip/quotes_v1", false, nil, nil},
	{"options_day", "us_options_opra/day_aggs_v1", true, barTypes, nil},
	{"options_minute", "us_options_opra/minute_aggs_v1", true, barTypes, nil},
	{"options_trades", "us_options_opra/trades_v1", false, nil, nil},
	{"options_quotes", "us_options_opra/quotes_v1", false, nil, nil},
	{"crypto_day", "global_crypto/day_aggs_v1", true, nil, nil},
	{"crypto_minute", "global_crypto/minute_aggs_v1", true, nil, nil},
	{"crypto_trades", "global_crypto/trades_v1", false, nil, nil},
	{"forex_day", "global_forex/day_aggs_v1", true, nil, nil},
	{"forex_minute", "global_forex/minute_aggs_v1", true, nil, nil},
	{"forex_quotes", "global_forex/quotes_v1", false, nil, nil},
	{"indices_day", "us_indices/day_aggs_v1", true, nil, nil},
	{"indices_minute", "us_indices/minute_aggs_v1", true, nil, nil},
	{"us_indices_values", "us_indices/values_v1", false, nil, nil},
	{"stocks_second", livePrefix + "stocks_second", true, barTypes, nil},
}

// Datasets lists what can be downloaded.
func Datasets() []Dataset { return datasets }

// FindDataset finds a dataset by its table or prefix.
func FindDataset(name string) (Dataset, error) {
	n := strings.Trim(strings.ToLower(strings.TrimSpace(name)), "/")
	for _, d := range datasets {
		if d.Table == n || d.Prefix == n {
			return d, nil
		}
	}
	return Dataset{}, fmt.Errorf("unknown dataset %q, see list_remote_datasets", name)
}

// Ticks says if the dataset has every trade, quote or value, which is
// gigabytes per day.
func (d Dataset) Ticks() bool { return !d.Bars && d.rest == nil }

func isTime(col string) bool {
	return col == "window_start" || col == "timestamp" || strings.HasSuffix(col, "_timestamp")
}

// numeric columns have numbers in every dataset, also when the first file has
// none.
var numeric = map[string]bool{
	"open": true, "high": true, "low": true, "close": true, "volume": true, "value": true, "price": true,
	"size": true, "bid_price": true, "bid_size": true, "ask_price": true, "ask_size": true, "dollar_volume": true,
	"settlement_price": true, "correction": true, "exchange": true, "ask_exchange": true, "bid_exchange": true,
	"tape": true, "trf_id": true, "sequence_number": true, "report_sequence": true,
}

// forced is the type of a column that doesn't depend on the file.
func (d Dataset) forced(col string) string {
	switch {
	case isTime(col):
		return "BIGINT"
	case col == "conditions", col == "indicators", col == "id", col == "ticker":
		return "VARCHAR"
	}
	return d.types[col]
}

// The names of the types in _table.json.
var typeTags = map[string]string{"BIGINT": "int64", "DOUBLE": "float64", "BOOLEAN": "bool", "VARCHAR": "utf8"}

func tagType(tag string) string {
	for t, g := range typeTags {
		if g == tag {
			return t
		}
	}
	return "VARCHAR"
}
