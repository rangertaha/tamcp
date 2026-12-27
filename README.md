# tamcp

[![Release](https://img.shields.io/github/v/release/rangertaha/tamcp?include_prereleases)](https://github.com/rangertaha/tamcp/releases)
[![Go version](https://img.shields.io/github/go-mod/go-version/rangertaha/tamcp)](go.mod)
[![License](https://img.shields.io/github/license/rangertaha/tamcp)](LICENSE)

A technical analysis [MCP](https://modelcontextprotocol.io) server written in Go. It gives
Claude Code, Claude Desktop or any MCP client 330 indicators, chart tools, market data and
broker tools over stdio.

It builds to a single binary, uses HCL for configuration and SQLite for storage.

* 330 indicators behind one `indicator` tool (the TA-Lib functions plus community indicators)
* 230 functions for statistics, matrices, calculus, probability and text behind one `analysis` tool
* Models that are trained on your numbers, saved, and used for predictions
* Line, scatter, histogram, bar and terminal sparkline charts, from arrays or a CSV file
* Market data from a local CSV, Massive, Polymarket and Kalshi
* Broker tools for Coinbase, Polymarket and Kalshi (stubs, off by default)
* Market data on disk: downloads from Massive, SQL, bars with indicators, screens and exports
* The prices of today in the same tables, from the live feeds of Massive
* Sentiment of finance text, and the names, tickers and amounts in it

## Installation

Download the file for your system from the [releases](https://github.com/rangertaha/tamcp/releases) and put `tamcp` in
your `PATH`. The Linux binary needs glibc 2.35 or later (Ubuntu 22.04, Debian 12). The Windows binary is only tested
in Wine.

## Build

You need [Go](https://go.dev/doc/install) 1.26 or later and a C compiler, for DuckDB and SQLite.

```sh
git clone https://github.com/rangertaha/tamcp
cd tamcp
make build
```

The binary ends up in `./bin/tamcp`.

## Usage

Start the server on stdio with the local config

```sh
./bin/tamcp --config ./config.hcl server
```

Add it to Claude Code

```sh
claude mcp add tamcp -- /absolute/path/to/bin/tamcp server
```

Then ask something like "compute RSI(14) on these closes" and Claude will call the `indicator` tool.

Commands

```sh
tamcp server                      # run the MCP server over stdio
tamcp live                        # add the prices of today to the tables, until Ctrl-C
tamcp init                        # write global and user config and a systemd unit
tamcp init --user                 # just ~/.config/tamcp/config.hcl (also --global, --service, --all)
tamcp init --clean                # remove what init created, also your config
tamcp version                     # version, commit, build date and Go version
tamcp service install             # Windows service (also uninstall, start, stop)
```

Global flags are `--config`/`-c PATH`, `--level`/`-l LEVEL` and `--debug`.

## Configuration

HCL files are merged in this order, later ones override earlier ones

1. Global, `/etc/tamcp/config.hcl`
2. User, `~/.config/tamcp/config.hcl`
3. Project, passed with `--config` (for example `./config.hcl`)

Stdout is used by MCP, so logs go to stderr or a file.

```hcl
datadir = "./data"

logging {
  level = "debug"
  file  = ""    # empty logs to stderr
}

database {
  driver = "sqlite"
  dsn    = "./data/tamcp.db"
}

tool "plots" {
  enabled    = true
  output_dir = "./data/plots"
  width      = 800
  height     = 480
  dpi        = 96
  auto_open  = true   # open each PNG in the image viewer, set false on servers
}

provider "csv" {
  enabled     = true
  prices_path = "./examples/prices.csv"
  orders_path = "./examples/orders.csv"
}
```

The `massive`, `polymarket` and `kalshi` providers and the `coinbase`, `polymarket` and `kalshi`
brokers are disabled in the config that `tamcp init` writes. Brokers are always off without a config. See [config.hcl](config.hcl) for all the blocks.

## Tools

### indicator

All 330 indicators go through one tool, which keeps the tool list small. [docs/indicators.md](docs/indicators.md) lists
them with their arguments and outputs

```json
{ "name": "rsi", "args": { "values": [44.34, 44.09, 44.15], "period": 14 } }
```

Use `{"name": "help"}` to list them all, or `{"name": "help:rsi"}` for one indicator's arguments.
An unknown name returns the closest matches.

Arguments can be written in other ways, these are the same as above:

```json
{ "name": "rsi(14)", "args": { "close": [44.34, 44.09, 44.15] } }
{ "name": "RSI", "values": "44.34, 44.09, 44.15", "length": "14" }
```

An unknown argument, a missing one or a wrong value is an error that says what is expected.

The output has one value per bar. The first bars are `null` until the indicator has enough data,
for example 19 bars for `sma` with period 20. The output can be used as the input of another
indicator or a plot, nulls included. Candlestick patterns return 0 when there is no pattern.

| Group | Count | Examples |
|---|--:|---|
| momentum | 88 | `rsi`, `macd`, `stoch`, `cci`, `kdj`, `wt`, `tdi`, `qqe`, `fisher`, `tsi` |
| candlestick | 61 | `cdldoji`, `cdlhammer`, `cdlengulfing`, `cdlmorningstar`, `cdl3blackcrows` |
| overlap | 47 | `sma`, `ema`, `bbands`, `supertrend`, `ichimoku`, `frama`, `vidya`, `alma` |
| volume | 34 | `obv`, `ad`, `cmf`, `mfi_signal`, `vwap`, `vwap_anchored`, `kvo`, `efi` |
| statistic | 24 | `stddev`, `var`, `linearreg`, `correl`, `beta`, `zscore`, `kurtosis`, `skew` |
| volatility | 24 | `atr`, `natr`, `kc`, `bbw`, `bb_squeeze`, `ulcer`, `chop`, `garch` |
| math | 15 | `sin`, `cos`, `sqrt`, `log10`, `ceil`, `floor`, `exp` |
| operator | 11 | `add`, `sub`, `mult`, `div`, `min`, `max`, `minmax` |
| price | 10 | `avgprice`, `medprice`, `typprice`, `wclprice`, `hlc3`, `ohlc4`, `heikin_ashi` |
| trend | 9 | `adx_signal`, `vhf`, `ttm_trend`, `trend_score`, `fractal`, `csi` |
| cycle | 7 | `cyber_cycle`, `decycler`, `ht_dcperiod`, `ht_dcphase`, `ht_sine`, `ht_trendmode` |

The community indicators are based on [Pandas TA](https://pypi.org/project/pandas-ta/),
[techan](https://github.com/sdcoffey/techan), [cinar/indicator](https://github.com/cinar/indicator),
[ta-rs](https://github.com/greyblake/ta-rs) and Yatala.

### analysis

230 functions go through this tool. They take numbers, arrays, matrices, formulas or text

```json
{ "name": "t_test", "args": { "x": [1.2, 0.8, 1.1, 1.4], "mean": 1 } }
{ "name": "integral_of", "args": { "f": "exp(-x^2)", "a": "-Infinity", "b": "Infinity" } }
{ "name": "bs_price", "args": { "spot": 100, "strike": 105, "years": 0.5, "rate": 0.03, "volatility": 0.2, "type": "call" } }
```

Use `{"name": "help"}` to list them, `{"name": "help:t_test"}` for the arguments of one, or words like
`{"name": "help:compare two groups"}` to search by topic. The result is `null` when there is no answer, like the inverse
of a singular matrix.

| Group | Count | Examples |
|---|--:|---|
| matrix | 39 | `mat_mul`, `mat_inverse`, `eigenvalues`, `svd_values`, `cov_matrix`, `pca_scores`, `min_variance_weights` |
| probability | 26 | `normal_cdf`, `t_quantile`, `binomial_pmf`, `poisson_cdf`, `combinations`, `bayes` |
| calculus | 22 | `deriv`, `integral_of`, `limit_of`, `find_root`, `find_minimum`, `taylor`, `ode_solve`, `curl` |
| descriptive statistics | 20 | `describe`, `skewness`, `iqr`, `trimmed_mean`, `gini`, `outlier_count` |
| 3d | 20 | `cross_product`, `rotate_3d`, `plane_fit`, `surface_fit`, `interpolate_3d` |
| time series | 18 | `derivative`, `integral`, `time_weighted_avg`, `moving_average`, `interpolate`, `locf` |
| vector | 16 | `vec_dot`, `vec_cosine`, `vec_norm`, `vec_distance` |
| text | 16 | `tokens`, `stems`, `ngrams`, `flesch_reading_ease`, `sentiment_score`, `jaro_winkler` |
| statistical test | 14 | `t_test`, `corr_test`, `anova`, `chi2_test`, `ks_test`, `ljung_box`, `dickey_fuller` |
| metric | 12 | `rmse`, `r2_score`, `auc`, `f1_score`, `confusion_matrix` |
| calculus of samples | 9 | `gradient`, `trapezoid`, `interp`, `polyfit`, `poly_roots` |
| neural network | 9 | `softmax`, `relu`, `gelu`, `dense_layer` |
| machine learning | 6 | `kmeans`, `holt_winters`, `standardize`, `one_hot` |
| option pricing | 3 | `bs_price`, `bs_greeks`, `implied_volatility` |

### Recipes and prompts

`recipes` has complete examples by task, like the risk of some tickers, a test of two groups, portfolio weights,
the backtest of a signal or training a model. Every call in them is run by the tests

```json
{ "search": "portfolio" }
```

Clients that support resources can read all of them at `tamcp://recipes`.

| Prompt | Argument | What it does |
|---|---|---|
| `analyze_question` | `question` | answers a question with data, and tests if it could be chance |
| `build_model` | `goal` | trains models and compares them with a simple guess |
| `analyze_series` | `symbol` | trend, momentum and volatility of a price series |
| `detect_patterns` | `symbol` | candlestick patterns in the last bars |
| `trend_summary` | `symbol` | a short summary of the trend |

### Models

`train_model` trains a model on arrays and saves it in the database. The kinds are `linear`, `logistic`,
`boost` (gradient boosted trees), `neural` and `kmeans`

```json
{ "name": "up", "kind": "boost", "features": { "rsi": [55.1, 61.3], "roc": [0.4, 1.2] }, "target": [0, 1] }
```

The arrays need at least 10 rows to train on, in time order. The last 20% of the rows are not used for the training,
`test_metrics` are the results on them. If the target looks more than one row ahead, set `gap` to that
number of rows, otherwise the training sees part of the test.

`predict` runs a saved model on new arrays, `list_models` shows the saved ones and `delete_model` deletes one.

### Market data on disk

The `lake` tools keep market data in Parquet files, in `lake/` in the datadir or in the `dir` of the config.
DuckDB reads them, so whole markets fit in one query.

| Tool | What it does |
|---|---|
| `list_datasets`, `describe_table` | tables, columns and days that are here |
| `query` | a `SELECT` in DuckDB SQL, as rows, as a summary, or written to a file |
| `get_bars` | bars with indicators, like `rsi(close, 14)` or `macd(close).signal` |
| `screen` | tickers that meet conditions, like `close > sma(close, 200)` |
| `market_overview` | gainers, losers, most active and unusual volume of a day |
| `analyze_tickers` | return, volatility, Sharpe ratio, drawdown, beta and correlation |
| `find_tickers` | tickers by symbol or name, needs the table `tickers` |
| `list_remote_datasets`, `sync_plan`, `find_gaps` | what can be downloaded, and what is missing |
| `sync_start`, `backfill_start`, `sync_status`, `sync_cancel` | downloads in the background |
| `live_start`, `live_stop`, `live_status` | the prices of today, from the live feeds |
| `export_plan`, `export_start`, `export_status`, `export_cancel` | a copy in another folder, like an external disk |
| `verify_lake`, `doctor` | checks of the files and of the settings |

Downloads need a [Massive](https://massive.com) account. The flat files (bars of stocks, options, indices, futures,
crypto and forex) use the S3 keys, and the other 47 tables (news, tickers, splits, dividends, statements, filings, ...)
use the `apikey` of the `massive` provider.

```hcl
tool "lake" {
  enabled     = true
  allow_sync  = true   # false: agents can read, but not download
  max_sync_gb = 50

  s3 {
    access_key = "..."
    secret_key = "..."
  }
}
```

* Queries can only read the lake. Other files, the network and changes are blocked
* Trades and quotes are gigabytes per day, set `allow_tick_data` to download them
* Prices aren't adjusted for splits, the tables `splits` and `dividends` have what is needed
* Indicators work in SQL too, as window functions

```sql
SELECT ticker, date, close, rsi(close, 14) OVER (PARTITION BY ticker ORDER BY date) AS r
FROM stocks_day
WHERE ticker IN ('AAPL', 'SPY') AND date >= DATE '2024-06-01'
QUALIFY r < 30 AND date >= DATE '2025-01-01'
```

An indicator starts at the first row that `WHERE` lets through, so read some months more and cut them off with `QUALIFY`.
Indicators with more than one output have fields, like `(macd(close) OVER (...)).signal`. DuckDB has some functions
with the same name, like `stddev`. `ta_stddev` is always the indicator.

#### Prices of today

The flat file of a day comes the day after. `live_start` adds the prices of today to the same tables, from the
websockets of Massive, for as long as the server runs. To run it without a client, use

```sh
tamcp live                         # the feeds of the config, until Ctrl-C
tamcp live --feed crypto_minute
```

| Feed | Table |
|---|---|
| `stocks_minute`, `crypto_minute`, `forex_minute` | the minute table with the same name |
| `stocks_second` | `stocks_second`, large. There are no flat files of it |
| `indices_values` | `us_indices_values`, large, needs `allow_tick_data` |

```hcl
tool "lake" {
  enabled = true

  live {
    feeds   = ["stocks_minute", "crypto_minute", "forex_minute"]
    flush   = 300                     # seconds between writes
    delayed = ["stocks", "indices"]   # markets that are 15 minutes behind in your plan
  }
}
```

* It uses the `apikey` of the `massive` provider, and your plan needs access to the websockets
* New rows can be queried after a write, so up to `flush` seconds later. The rows that wait are written when it stops
* The flat file of a day replaces its live rows when you download it, with `transactions` and the minutes that were missed
* The daily tables don't get live rows
* One program can run the feeds of a lake at a time, and Massive allows one connection per market
* A lake in a bucket needs `write = true`, see below

#### A lake in a bucket

The tables can also be in a bucket on Google Cloud Storage, S3 or another service with the S3 API. The layout is the
one of massive-mcp, and both can use the same bucket

```hcl
tool "lake" {
  enabled = true
  url     = "gs://my-bucket/massive"   # or s3://my-bucket/massive

  bucket {
    credentials_file = ""   # gs: a service account key
    access_key       = ""   # s3
    secret_key       = ""
    region           = ""
    write            = false   # true: downloads and live prices go to the bucket
  }
}
```

* Google uses `gcloud auth application-default login` when there is no `credentials_file`. S3 uses `AWS_ACCESS_KEY_ID`
  and `AWS_SECRET_ACCESS_KEY`, but not the profiles of the AWS CLI
* Without `write` the bucket is only read, and the download tools are off. `export_start` copies tables to a folder
* With `write` the account needs to list, read, create, change and delete objects. On Google it signs in with `gcloud` or
  `credentials_file`, not with an `access_key`
* Several computers can download to one bucket. Before the first write tamcp checks that the service supports conditional
  writes, and stops if it doesn't
* Files that a new download replaces are deleted an hour later, by the next download of that table
* A bucket takes about one change of a table per second, so many small days are slower than in a folder
* Small files are kept on disk, 4 GB at most (`cache_mb`)
* DuckDB downloads its `httpfs` extension (9 MB) the first time
* Queries read from the bucket, which can cost money. Filter on `date`, and be careful with trades and quotes

### Other tools

* Plots: `plot_line`, `plot_scatter`, `plot_histogram`, `plot_bar`, `plot_terminal`, `plot_csv_line`,
  `plot_csv_scatter`, `plot_csv_histogram`. Each one saves a PNG to `data/plots/` and returns the
  path and the image inline (`plot_terminal` returns text)
* Providers: `csv_bars`, `massive_bars`, `massive_quote`, `massive_tickers`, `polymarket_markets`,
  `polymarket_market`, `kalshi_markets`, `kalshi_events`
* Brokers: `coinbase_place_order`, `coinbase_cancel_order`, `coinbase_balance`, `polymarket_place_order`,
  `polymarket_cancel_order`, `kalshi_place_order`, `kalshi_cancel_order`
* `sentiment` takes `{"text": "..."}` and returns positive, neutral or negative with a score from -1 to 1. It
  uses a list of finance words with negation, so it doesn't understand context
* `ner` takes `{"text": "..."}` and returns the people, organizations, locations, tickers, amounts, percentages
  and dates in it. It uses rules and lists of names, so it misses names it doesn't know

Sample data is in `examples/` (`prices.csv`, `orders.csv`, `pivot.csv`, `tickers.csv`), so the
indicator and plot tools work without any API keys.

## Adding an indicator

1. Add the math in `internal/tools/indicators/talib/` (or `community.go`)
2. Create `internal/tools/indicators/<name>/tool.go` with an `init()` that calls `talib.RegisterEntry(...)`.
   The helpers in `talib/runners.go` (`RunRealPeriod`, `RunHLC`, `RunOHLC`, ...) cover the common signatures
3. Add an import to `internal/tools/indicators/all/all.go`

The `indicator` tool description and `help` list are built from the registry.

## TODO

* Real broker implementations (they're stubs now)

## License

Copyright (C) 2026 Rangertaha

This program is free software: you can redistribute it and/or modify it under the terms of the GNU
General Public License as published by the Free Software Foundation, either version 3 of the License,
or (at your option) any later version.

This program is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without even
the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public
License for more details.

The full text is in [LICENSE](LICENSE) (SPDX: `GPL-3.0-or-later`).
