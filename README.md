# tamcp

A technical analysis [MCP](https://modelcontextprotocol.io) server written in Go. It gives
Claude Code, Claude Desktop or any MCP client 330 indicators, chart tools, market data and
broker tools over stdio.

It builds to a single binary, uses HCL for configuration and SQLite for storage.

* 330 indicators behind one `indicator` tool (the TA-Lib functions plus community indicators)
* Line, scatter, histogram, bar and terminal sparkline charts, from arrays or a CSV file
* Market data from a local CSV, Massive, Polymarket and Kalshi
* Broker tools for Coinbase, Polymarket and Kalshi (stubs, off by default)
* Sentiment and NER tools (placeholders for now)

## Requirements

* [Go](https://go.dev/doc/install)

## Build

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
tamcp init                        # write global and user config and a systemd unit
tamcp init --user                 # just ~/.config/tamcp/config.hcl (also --global, --service, --all)
tamcp init --clean                # remove what init created
tamcp version                     # version, commit, build date and Go version
tamcp service install             # Windows service (also uninstall, start, stop)
```

Global flags are `--config`/`-c PATH`, `--level`/`-l LEVEL` and `--debug`.

## Configuration

HCL files are merged in this order, later ones override earlier ones

1. Embedded defaults (`internal/config/config.hcl`)
2. Global, `/etc/tamcp/config.hcl`
3. User, `~/.config/tamcp/config.hcl`
4. Project, passed with `--config` (for example `./config.hcl`)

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
brokers are disabled until you add credentials. See [config.hcl](config.hcl) for all the blocks.

## Tools

### indicator

All 330 indicators go through one tool, which keeps the tool list small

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
| volume | 34 | `obv`, `ad`, `cmf`, `mfi`, `vwap`, `vwap_anchored`, `kvo`, `efi` |
| statistic | 24 | `stddev`, `var`, `linearreg`, `correl`, `beta`, `zscore`, `kurtosis`, `skew` |
| volatility | 24 | `atr`, `natr`, `kc`, `donchian`, `bbw`, `squeeze`, `ulcer`, `chandelier_exit` |
| math | 15 | `sin`, `cos`, `sqrt`, `log10`, `ceil`, `floor`, `exp` |
| operator | 11 | `add`, `sub`, `mult`, `div`, `min`, `max`, `minmax` |
| price | 10 | `avgprice`, `medprice`, `typprice`, `wclprice`, `hlc3`, `ohlc4`, `heikin_ashi` |
| trend | 9 | `pivot_cpr`, `camarilla`, `woodie`, `fib_pivots`, `demark_pivots`, `aroon` |
| cycle | 7 | `ssf`, `gaussian`, `cyber_cycle`, `decycler`, `reflex`, `trendflex`, `ht_dcperiod` |

The community indicators are based on [Pandas TA](https://github.com/twopirllc/pandas-ta),
[techan](https://github.com/sdcoffey/techan), [cinar/indicator](https://github.com/cinar/indicator),
[ta-rs](https://github.com/greyblake/ta-rs) and Yatala.

### Other tools

* Plots: `plot_line`, `plot_scatter`, `plot_histogram`, `plot_bar`, `plot_terminal`, `plot_csv_line`,
  `plot_csv_scatter`, `plot_csv_histogram`. Each one saves a PNG to `data/plots/` and returns the
  path and the image inline (`plot_terminal` returns text)
* Providers: `csv_bars`, `massive_bars`, `massive_quote`, `massive_tickers`, `polymarket_markets`,
  `polymarket_market`, `kalshi_markets`, `kalshi_events`
* Brokers: `coinbase_place_order`, `coinbase_cancel_order`, `coinbase_balance`, `polymarket_place_order`,
  `polymarket_cancel_order`, `kalshi_place_order`, `kalshi_cancel_order`
* NLP: `sentiment`, `ner` take `{"text": "..."}` and return a stub result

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
* Model-backed `sentiment` and `ner`
* Add `cmd/_dumpindicators` back so `make indicators-md` works, and commit `docs/indicators.md`

## License

Copyright (C) 2026 Rangertaha

This program is free software: you can redistribute it and/or modify it under the terms of the GNU
General Public License as published by the Free Software Foundation, either version 3 of the License,
or (at your option) any later version.

This program is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY; without even
the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public
License for more details.

The full text is in [LICENSE](LICENSE) (SPDX: `GPL-3.0-or-later`).
