# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0] - 2026-12-26

### Added
- The prices of today in the lake, from the live feeds of Massive: `live_start`, `live_stop` and `live_status`, and
  `tamcp live` to run them without a client.
- The dataset `us_indices_values`.
- Downloads and live prices can go to a lake in a bucket, with `write = true` in the `bucket` block. Without it a bucket
  is only read, like before.

### Fixed
- A server that is ended with a signal finishes what it is writing.

## [0.1.0] - 2026-12-26

Many indicators had wrong values and are fixed, so expect other numbers than before. The values before an indicator has
enough data are `null` and not 0.

### Fixed
- Database warnings were written to stdout, where they broke the connection to the client. They go to
  stderr now.
- `trix` and `trix_signal` were `period - 1` bars late.
- `reflex` had the sign of the slope reversed.
- `gaussian` used the 2-pole coefficient for a 4-pole filter.
- `decycler` diverged at period 4, and used the wrong cutoff at other periods.
- `hma` and `zlhma` rounded the last WMA length up for some periods (14, for example).
- `ultosc` gave different results when the periods were passed in another order.
- `macd`, `macdext`, `macdfix`, `macd_hist`, `macd_pct` and `stc` crashed on short series.
- Negative periods crashed many indicators.
- NaN and infinite values are returned as `null`. `acos`, `asin` and `ifisher` failed before.
- `lstm` returns an error when training diverges.
- Smoothed indicators (`rsi_smoothed`, `tsi`, `mama`, `massi` and most signal lines, for example)
  started on the zeros in front of their input. They now start on its first valid value, which
  changes their first values.
- `aberration`, `brar`, `trix` and a few others had no value when the series was only just long enough.
- `cmo` started from sums instead of averages, so about its first 250 values were off. This changes
  `vidya` too, it uses `cmo`.
- `sar` and `sarext` moved the stop one bar late and handled reversals differently from TA-Lib.
- Candlestick patterns used simplified rules, nearly all of the 61 gave other signals than TA-Lib. They
  follow its rules now.
- `ht_dcperiod`, `ht_dcphase`, `ht_phasor`, `ht_sine`, `ht_trendline`, `ht_trendmode` and `mama` follow TA-Lib's
  Hilbert transform, so all of their values change.
- `macd`, `macdfix`, `adosc`, `kama`, `beta`, `linearreg_intercept` and the directional movement indicators
  (`adx`, `plus_di` and others) didn't match TA-Lib in some cases.
- `cci`, `mfi`, `willr` and the stochastics gave other values than TA-Lib when the price doesn't move.
- The `filename` of a plot could be a path like `../../chart.png`, which wrote outside `output_dir`. It has to
  be a name now.
- `fisher` doubled its input, so its values were too large and stayed at the limit in a trend.
- `ifisher` returned `null` for values above about 355, like most prices.
- `fcb` moved its bands two bars before the fractal was known.
- `minindex`, `maxindex` and `minmaxindex` take the last bar when two are equal.
- An unknown argument was ignored, so a misspelled `period` used the default. It is an error now, and so
  is a period under 1.
- Series of different lengths are an error, they crashed the server or gave wrong values.
- `help` didn't list the arguments of 24 indicators, like `macd`, `bbands` and `stoch`.
- The error of a failed request to Massive had the API key in it.
- `massive_bars` and `massive_quote` requested addresses that don't exist. Bars take `1w` and `1mo` too, and
  both dates are optional. Quotes are only for stocks and have the sizes instead of `last` and `volume`, which
  Massive doesn't send with them.
- `kalshi_markets` showed 0 for every price and volume, Kalshi had renamed the fields. Prices are still in
  cents but can have a fraction now, and `yes_probability` is left out when a market has no orders.
- `kalshi_events` never listed the markets of an event. Its `status` was always empty and is gone.
- `csv_bars` returned zeros for columns that aren't numbers, and nothing for an unknown column or symbol.

- A provider stayed off when the broker with the same name was off, for example Kalshi after `tamcp init`.
- The server didn't start with the config of `tamcp init --user`. The data of a user goes to
  `~/.local/share/tamcp` now, and only the user can read the config.
- `make clean` and `make server` deleted the config files of tamcp.

### Added
- `analysis` tool with 230 functions: statistics, time series, matrices, calculus, probability,
  option pricing, 3D, machine learning and text.
- `train_model`, `predict`, `list_models` and `delete_model`: linear and logistic regression, boosted trees,
  neural networks and k-means, saved in the database.
- Market data on disk with DuckDB: 21 tools for downloads from Massive, SQL, bars with indicators, screens,
  a market overview and exports. The binary is about 90 MB larger because of DuckDB.
- `docs/indicators.md` lists all indicators with their arguments, defaults and outputs.
- Indicators in the SQL of `query`, like `rsi(close, 14) OVER (PARTITION BY ticker ORDER BY date)`.
- `recipes` has complete examples of the tools by task, also as the resource `tamcp://recipes`.
- Prompts `analyze_question` and `build_model`.
- `help:<words>` of `indicator` and `analysis` searches by topic.
- The tables can be read from a bucket on Google Cloud Storage or S3 (`url` of `tool "lake"`).
- `ner` finds people, organizations, locations, tickers, amounts, percentages and dates, it was a placeholder.
  Its `model` option in the config isn't used anymore.
- `sentiment` scores finance text, it was a placeholder. Its `model` option in the config isn't used anymore.
- Arguments can be written in other ways: `close` or `prices` for `values`, `length` for `period`, numbers as
  text, one value instead of a list, `rsi(14)` as the name, or the arguments next to the name.
- Leading `null` values are accepted as input by the indicators and the line, scatter, terminal and
  histogram plots.
- Tests for the indicators.
- End-to-end tests, `make e2e` calls every tool of a running server.
- License: GPL-3.0-or-later.
- Binaries for Linux and Windows, `make dist` builds them.

### Changed
- Go 1.26.12 or later is needed to build it.
- Brokers are off unless the config turns them on. They are still placeholders.
- The variable `MCPP_DB_DSN` is `TAMCP_DB_DSN` now.
- Errors are one sentence that says what is wrong and what is expected.
- Indicators return `null` instead of 0 for the bars before they have enough data. The last bars of
  `fractal` and of `chikou` in `ichimoku` are `null` too, they depend on bars that don't exist yet.
- Renamed the project, binary, module, and on-disk paths from `mcpp` to `tamcp`.
  Module path is now `github.com/rangertaha/tamcp`; default config locations
  moved to `/etc/tamcp/`, `~/.config/tamcp/`, default DB to `./data/tamcp.db`,
  and the systemd unit to `tamcp.service`.

## 0.0.1 - 2026-04-25

### Added
- MCP server (`tamcp`) speaking JSON-RPC over stdio per the Model Context Protocol.
- `indicator` dispatcher tool exposing 330 indicators behind a single MCP tool, with
  `help` and `help:<name>` discovery.
  - 162 TA-Lib v0.4 functions (overlap, momentum, volume, volatility, statistic,
    cycle, candlestick patterns, math).
  - 168 community indicators sourced from Pandas TA, sdcoffey/techan,
    cinar/indicator, Ta-Lib-Rust, and Yatala (supertrend, ichimoku, vwap, kdj, wt,
    squeeze/squeeze_pro, fisher, vortex, chande_kroll, chandelier_exit,
    alligator/gator, frama, vidya, hwma/hwc, tdi, qqe, ssf, gaussian, cyber_cycle,
    decycler, reflex/trendflex, pivot variants, kc/kcb, donchian, bbp/bbw,
    bb_squeeze, crsi, tsi/kst/coppock, cmf/mfi_signal/obv_signal, and more).
- Plot tools backed by gonum/plot, writing PNGs to `data/plots/` and returning a
  base64 inline copy: `plot_line`, `plot_scatter`, `plot_histogram`, `plot_bar`,
  `plot_terminal`, `plot_csv_line`, `plot_csv_scatter`, `plot_csv_histogram`.
- Optional `auto_open` for plot tools (`xdg-open` / `open` / `rundll32`).
- Data providers: `csv_bars`, `massive_bars` / `massive_quote` / `massive_tickers`,
  `polymarket_markets` / `polymarket_market`, `kalshi_markets` / `kalshi_events`.
- Broker stubs: `coinbase_*`, `polymarket_*`, `kalshi_*` (disabled by default).
- NLP placeholders: `sentiment`, `ner`.
- HCL configuration with global / user / project merge and `-c <path>` override.
- SQLite persistence via GORM (`./data/tamcp.db`).
- Windows Service Control Manager integration (`internal/winservice`).
- Makefile targets: `run`, `build`, `init`, `server`, `test`, `fmt`, `vet`,
  `tidy`, `clean`, `bump` (semver tag bumper).
- Build-time version metadata (`Version`, `Commit`, `BuildDate`) wired via ldflags.

[Unreleased]: https://github.com/rangertaha/tamcp/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/rangertaha/tamcp/releases/tag/v0.2.0
[0.1.0]: https://github.com/rangertaha/tamcp/releases/tag/v0.1.0
