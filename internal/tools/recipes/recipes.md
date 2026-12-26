# Analysis recipes

Each block is one complete call. Copy it, then change the tickers, dates and numbers.

How to build your own:

1. Recipes with `query`, `get_bars`, `screen` or `analyze_tickers` need the lake tools and the table in the SQL, see `list_datasets`. Without them, use arrays from the user or a provider tool.
2. Filter on `date`. Get one value per row first, like a return, and use a subquery for each step.
3. Turn the rows into an array with `list(x ORDER BY date)` and round it. Pass that array to `analysis`, `indicator` or `train_model`. The arrays in these examples are short, real ones should have at least 30 values.
4. For long series do the math in SQL: `avg`, `stddev`, `corr`, `quantile_cont` and window functions don't need an array.
5. Check the answer: count the values, look for null (there is no answer), and remember that prices aren't adjusted. A split looks like a huge loss.

## Return and risk of some tickers

Total return, volatility, Sharpe ratio, drawdown, beta and correlation in one call.

```json
{"tool": "analyze_tickers", "arguments": {"tickers": ["SPY", "QQQ", "TLT"], "from": "2025-01-02", "to": "2025-12-31"}}
```

## Distribution of daily returns, fat tails and outliers

Get the returns, then describe them. A `jarque_bera` above 6 means that they aren't normal, `excess_kurtosis` above 0 means fat tails.

```json
{"tool": "query", "arguments": {"sql": "SELECT ticker, list(round(r, 5) ORDER BY date) AS returns FROM (SELECT ticker, date, close / lag(close) OVER (PARTITION BY ticker ORDER BY date) - 1 AS r FROM stocks_day WHERE ticker = 'SPY' AND date BETWEEN DATE '2025-01-02' AND DATE '2025-12-31') WHERE r IS NOT NULL GROUP BY ticker"}}
```

```json
{"tool": "analysis", "arguments": {"name": "describe", "args": {"x": [0.004, -0.012, 0.007, 0.001, -0.031, 0.015, 0.002, -0.003, 0.009, -0.006]}}}
```

```json
{"tool": "analysis", "arguments": {"name": "jarque_bera", "args": {"x": [0.004, -0.012, 0.007, 0.001, -0.031, 0.015, 0.002, -0.003, 0.009, -0.006]}}}
```

## Prices adjusted for splits

Needs the table `splits`. Use `adjusted` for anything that compares prices over time.

```json
{"tool": "query", "arguments": {"sql": "SELECT p.date, p.close, p.close * coalesce(product(s.split_from / s.split_to), 1) AS adjusted FROM stocks_day p LEFT JOIN splits s ON s.ticker = p.ticker AND s.execution_date > p.date AND s.execution_date <= current_date WHERE p.ticker = 'NVDA' AND p.date BETWEEN DATE '2025-06-02' AND DATE '2025-06-13' GROUP BY p.date, p.close ORDER BY p.date"}}
```

## Is the mean return different from zero? Is it chance?

`t_test` returns t and the p-value. Below 0.05 is the usual limit, but use a lower one if you tried many things. `mean_interval` is the range of the mean. `ljung_box` tests if one day says something about the next ones.

```json
{"tool": "analysis", "arguments": {"name": "t_test", "args": {"x": [0.004, -0.012, 0.007, 0.001, -0.031, 0.015, 0.002, -0.003, 0.009, -0.006], "mean": 0}}}
```

```json
{"tool": "analysis", "arguments": {"name": "mean_interval", "args": {"x": [0.004, -0.012, 0.007, 0.001, -0.031, 0.015, 0.002, -0.003, 0.009, -0.006], "confidence": 0.95}}}
```

```json
{"tool": "analysis", "arguments": {"name": "ljung_box", "args": {"x": [0.004, -0.012, 0.007, 0.001, -0.031, 0.015, 0.002, -0.003, 0.009, -0.006], "lags": 3}}}
```

## Compare two groups, like Mondays and other days

`t_test_2` compares the means, `mann_whitney` works for any distribution. Both return the p-value last.

```json
{"tool": "query", "arguments": {"sql": "SELECT isodow(date) = 1 AS monday, count(*) AS days, avg(r) AS mean, list(round(r, 5) ORDER BY date) AS returns FROM (SELECT date, close / lag(close) OVER (ORDER BY date) - 1 AS r FROM stocks_day WHERE ticker = 'SPY' AND date BETWEEN DATE '2025-01-02' AND DATE '2025-12-31') WHERE r IS NOT NULL GROUP BY monday"}}
```

```json
{"tool": "analysis", "arguments": {"name": "t_test_2", "args": {"x": [0.004, -0.012, 0.007, 0.001, -0.031], "y": [0.015, 0.002, -0.003, 0.009, -0.006]}}}
```

```json
{"tool": "analysis", "arguments": {"name": "mann_whitney", "args": {"x": [0.004, -0.012, 0.007, 0.001, -0.031], "y": [0.015, 0.002, -0.003, 0.009, -0.006]}}}
```

## Correlation of two tickers

Correlate the returns, not the prices. Two prices that both go up always look related.

```json
{"tool": "query", "arguments": {"sql": "SELECT corr(a, b) AS correlation, count(*) AS days, list(round(a, 5) ORDER BY date) AS spy, list(round(b, 5) ORDER BY date) AS tlt FROM (SELECT date, max(r) FILTER (ticker = 'SPY') AS a, max(r) FILTER (ticker = 'TLT') AS b FROM (SELECT ticker, date, close / lag(close) OVER (PARTITION BY ticker ORDER BY date) - 1 AS r FROM stocks_day WHERE ticker IN ('SPY', 'TLT') AND date BETWEEN DATE '2025-01-02' AND DATE '2025-12-31') GROUP BY date) WHERE a IS NOT NULL AND b IS NOT NULL"}}
```

```json
{"tool": "analysis", "arguments": {"name": "corr_test", "args": {"x": [0.004, -0.012, 0.007, 0.001, -0.031, 0.015], "y": [-0.002, 0.005, -0.001, 0.003, 0.011, -0.007]}}}
```

## Pairs trading: does the spread of two stocks return to its mean?

A `dickey_fuller` below -2.86 suggests that it does. Pass the column `spread`.

```json
{"tool": "query", "arguments": {"sql": "SELECT list(round(s, 5) ORDER BY date) AS spread FROM (SELECT date, ln(max(close) FILTER (ticker = 'KO')) - ln(max(close) FILTER (ticker = 'PEP')) AS s FROM stocks_day WHERE ticker IN ('KO', 'PEP') AND date BETWEEN DATE '2025-01-02' AND DATE '2025-12-31' GROUP BY date) WHERE s IS NOT NULL"}}
```

```json
{"tool": "analysis", "arguments": {"name": "dickey_fuller", "args": {"x": [0.021, 0.004, -0.013, 0.009, 0.017, -0.006, -0.019, 0.003, 0.012, -0.008, 0.006, -0.011]}}}
```

## Common factors: eigenvalues and principal components

The rows are days and the columns are tickers. `pca_variance` is the share of each factor, `eigenvector` the weights of the first one. Its sign has no meaning.

```json
{"tool": "query", "arguments": {"sql": "SELECT list([round(a, 5), round(b, 5), round(c, 5)] ORDER BY date) AS returns FROM (SELECT date, max(r) FILTER (ticker = 'SPY') AS a, max(r) FILTER (ticker = 'QQQ') AS b, max(r) FILTER (ticker = 'TLT') AS c FROM (SELECT ticker, date, close / lag(close) OVER (PARTITION BY ticker ORDER BY date) - 1 AS r FROM stocks_day WHERE ticker IN ('SPY', 'QQQ', 'TLT') AND date BETWEEN DATE '2025-01-02' AND DATE '2025-12-31') GROUP BY date) WHERE a IS NOT NULL AND b IS NOT NULL AND c IS NOT NULL"}}
```

```json
{"tool": "analysis", "arguments": {"name": "pca_variance", "args": {"rows": [[0.004, 0.006, -0.002], [-0.012, -0.017, 0.005], [0.007, 0.008, -0.001], [0.001, -0.002, 0.003], [-0.031, -0.04, 0.011], [0.015, 0.021, -0.007]]}}}
```

```json
{"tool": "analysis", "arguments": {"name": "corr_matrix", "args": {"rows": [[0.004, 0.006, -0.002], [-0.012, -0.017, 0.005], [0.007, 0.008, -0.001], [0.001, -0.002, 0.003], [-0.031, -0.04, 0.011], [0.015, 0.021, -0.007]]}}}
```

```json
{"tool": "analysis", "arguments": {"name": "eigenvector", "args": {"a": [[1, 0.9, -0.4], [0.9, 1, -0.5], [-0.4, -0.5, 1]], "n": 1}}}
```

## Portfolio weights with the least variance

Make the rows of returns as in the recipe for common factors. Pass them to `cov_matrix`, its result to `min_variance_weights`, and both to `portfolio_variance`. The volatility per year is `sqrt(252 * variance)`. A negative weight is a short sale.

```json
{"tool": "analysis", "arguments": {"name": "cov_matrix", "args": {"rows": [[0.004, 0.006, -0.002], [-0.012, -0.017, 0.005], [0.007, 0.008, -0.001], [0.001, -0.002, 0.003], [-0.031, -0.04, 0.011], [0.015, 0.021, -0.007]]}}}
```

```json
{"tool": "analysis", "arguments": {"name": "min_variance_weights", "args": {"cov": [[0.00025, 0.0002, -0.00005], [0.0002, 0.0004, -0.00006], [-0.00005, -0.00006, 0.0001]]}}}
```

```json
{"tool": "analysis", "arguments": {"name": "portfolio_variance", "args": {"weights": [0.25, 0.1, 0.65], "cov": [[0.00025, 0.0002, -0.00005], [0.0002, 0.0004, -0.00006], [-0.00005, -0.00006, 0.0001]]}}}
```

## Implied volatility and greeks of an option

`years` is the days left divided by 365, `type` is call or put. `bs_greeks` returns delta, gamma, vega, theta and rho.

```json
{"tool": "analysis", "arguments": {"name": "implied_volatility", "args": {"price": 6.5, "spot": 100, "strike": 105, "years": 0.5, "rate": 0.03, "type": "call"}}}
```

```json
{"tool": "analysis", "arguments": {"name": "bs_greeks", "args": {"spot": 100, "strike": 105, "years": 0.5, "rate": 0.03, "volatility": 0.283, "type": "call"}}}
```

## Bars with indicators

`get_bars` loads the earlier bars that the indicators need. The name of an indicator is found with `{"name": "help:moving average"}` in `indicator`.

```json
{"tool": "get_bars", "arguments": {"tickers": ["NVDA"], "from": "2025-11-03", "to": "2025-11-14", "indicators": ["rsi(close, 14)", "sma(close, 50)", "macd(close, 12, 26, 9)"]}}
```

The same on an array:

```json
{"tool": "indicator", "arguments": {"name": "rsi", "args": {"values": [44.3, 44.1, 44.2, 43.6, 44.3, 44.8, 45.1, 45.4, 45.8, 46.1], "period": 5}}}
```

## Find stocks that meet conditions

```json
{"tool": "screen", "arguments": {"conditions": ["close > sma(close, 50)", "rsi(close, 14) < 70"], "sort": "rsi(close, 14)", "date": "2025-12-30"}}
```

## Backtest a signal: what happens after it?

The signal uses the past and `lead` looks ahead. Compare the days after the signal with the other days, then test the difference as in the recipe for two groups. Five day returns overlap, so there are fewer independent values than rows.

```json
{"tool": "query", "arguments": {"sql": "SELECT close > average AS above, count(*) AS days, avg(next) AS mean_next_5, stddev(next) AS sd FROM (SELECT date, close, avg(close) OVER (ORDER BY date ROWS 49 PRECEDING) AS average, row_number() OVER (ORDER BY date) AS n, lead(close, 5) OVER (ORDER BY date) / close - 1 AS next FROM stocks_day WHERE ticker = 'SPY' AND date BETWEEN DATE '2025-01-02' AND DATE '2025-12-31') WHERE n >= 50 AND next IS NOT NULL GROUP BY above ORDER BY above"}}
```

## Indicators in SQL, like the days after a low RSI

An indicator is a window function per ticker, in order of time. It starts at the first row that `WHERE` lets through, so read some months more and cut them off with `QUALIFY` or in the outer query. `lag`, `avg` and other functions can't read an indicator directly, use a subquery.

```json
{"tool": "query", "arguments": {"sql": "SELECT ticker, date, close, rsi(close, 14) OVER w AS r, (macd(close) OVER w).signal AS signal FROM stocks_day WHERE ticker IN ('SPY', 'KO') AND date BETWEEN DATE '2025-01-02' AND DATE '2025-12-31' WINDOW w AS (PARTITION BY ticker ORDER BY date) QUALIFY r < 40 AND date >= DATE '2025-06-02' ORDER BY ticker, date"}}
```

```json
{"tool": "query", "arguments": {"sql": "SELECT r < 40 AS low, count(*) AS days, avg(next) AS mean_next_5, stddev(next) AS sd FROM (SELECT ticker, date, rsi(close, 14) OVER w AS r, lead(close, 5) OVER w / close - 1 AS next FROM stocks_day WHERE date BETWEEN DATE '2025-01-02' AND DATE '2025-12-31' WINDOW w AS (PARTITION BY ticker ORDER BY date)) WHERE r IS NOT NULL AND next IS NOT NULL GROUP BY low ORDER BY low"}}
```

## Trend and forecast

`polyfit` returns the start and the change per step. `holt_winters` continues the recent pattern, it doesn't know the market.

```json
{"tool": "analysis", "arguments": {"name": "polyfit", "args": {"x": [0, 1, 2, 3, 4, 5, 6, 7], "y": [100, 101.2, 100.8, 102.5, 103.1, 102.9, 104.4, 105], "degree": 1}}}
```

```json
{"tool": "analysis", "arguments": {"name": "holt_winters", "args": {"x": [100, 101.2, 100.8, 102.5, 103.1, 102.9, 104.4, 105], "n": 3}}}
```

## Groups of similar days, clusters

Each row is a day with its return and range. The result has the centre of each group, `nearest_cluster` tells the group of a day. Scale the columns first if their sizes are very different.

```json
{"tool": "analysis", "arguments": {"name": "kmeans", "args": {"rows": [[0.004, 0.008], [-0.012, 0.021], [0.007, 0.009], [0.001, 0.006], [-0.031, 0.045], [0.015, 0.019]], "k": 2}}}
```

```json
{"tool": "analysis", "arguments": {"name": "nearest_cluster", "args": {"x": [-0.02, 0.03], "centres": [[0.004, 0.008], [-0.031, 0.045]]}}}
```

## Slope, area, root and minimum of a formula

Variables are x, y, z and t.

```json
{"tool": "analysis", "arguments": {"name": "deriv", "args": {"f": "x^2 * ln(x)", "x": 2}}}
```

```json
{"tool": "analysis", "arguments": {"name": "integral_of", "args": {"f": "exp(-x^2 / 2) / sqrt(2 * pi)", "a": -1.96, "b": 1.96}}}
```

```json
{"tool": "analysis", "arguments": {"name": "find_root", "args": {"f": "x^3 - 2", "a": 0, "b": 2}}}
```

```json
{"tool": "analysis", "arguments": {"name": "find_minimum", "args": {"f": "(x - 1)^2 + 3", "a": -5, "b": 5}}}
```

## Surface through points, like volatility by strike and expiration

Points are x, y and z. `surface_z` reads the fitted surface at another point.

```json
{"tool": "analysis", "arguments": {"name": "surface_fit", "args": {"points": [[90, 0.1, 0.31], [100, 0.1, 0.24], [110, 0.1, 0.22], [90, 0.5, 0.28], [100, 0.5, 0.23], [110, 0.5, 0.21], [90, 1, 0.26], [100, 1, 0.22], [110, 1, 0.205]]}}}
```

```json
{"tool": "analysis", "arguments": {"name": "surface_z", "args": {"surface": [1.4, -0.02, -0.1, 0.00009, 0.0005, 0.02], "x": 95, "y": 0.25}}}
```

## Tone and names in news

The first call needs the table `news`. `sentiment` counts words, so read the text before you trust a score. `ner` finds companies, tickers, amounts and dates.

```json
{"tool": "query", "arguments": {"sql": "SELECT published_utc, title, tickers FROM news WHERE date BETWEEN DATE '2025-11-03' AND DATE '2025-11-14' AND list_contains(tickers, 'NVDA') ORDER BY published_utc DESC LIMIT 10"}}
```

```json
{"tool": "sentiment", "arguments": {"text": "Nvidia shares jumped after record revenue beat expectations"}}
```

```json
{"tool": "ner", "arguments": {"text": "Nvidia (NVDA) rose 4.2% on November 6, 2025 after a $5 billion order from Microsoft"}}
```

```json
{"tool": "analysis", "arguments": {"name": "jaro_winkler", "args": {"a": "Nvidia Corp", "b": "NVIDIA Corporation"}}}
```

## Train a model and predict

The features only use the past and `lead` makes the target. Set `gap` to the rows the target looks ahead. Report `test_metrics`: an `r2` near 0 or an `auc` near 0.5 means that the model found nothing.

```json
{"tool": "query", "arguments": {"sql": "SELECT list(round(size, 5) ORDER BY date) AS size, list(round(week, 5) ORDER BY date) AS week, list(round(next, 5) ORDER BY date) AS target FROM (SELECT date, size, avg(size) OVER (ORDER BY date ROWS 4 PRECEDING) AS week, lead(size) OVER (ORDER BY date) AS next FROM (SELECT date, abs(close / lag(close) OVER (ORDER BY date) - 1) AS size FROM stocks_day WHERE ticker = 'SPY' AND date BETWEEN DATE '2025-01-02' AND DATE '2025-12-31') WHERE size IS NOT NULL) WHERE next IS NOT NULL"}}
```

```json
{"tool": "train_model", "arguments": {"name": "example-move", "kind": "linear", "replace": true, "gap": 1, "features": {"size": [0.004, 0.012, 0.007, 0.001, 0.031, 0.015, 0.002, 0.003, 0.009, 0.006, 0.011, 0.005, 0.008, 0.002, 0.013, 0.004], "week": [0.006, 0.007, 0.008, 0.006, 0.011, 0.013, 0.011, 0.01, 0.012, 0.007, 0.006, 0.007, 0.008, 0.006, 0.008, 0.006]}, "target": [0.012, 0.007, 0.001, 0.031, 0.015, 0.002, 0.003, 0.009, 0.006, 0.011, 0.005, 0.008, 0.002, 0.013, 0.004, 0.007]}}
```

```json
{"tool": "predict", "arguments": {"model": "example-move", "features": {"size": [0.02, 0.003], "week": [0.009, 0.007]}}}
```

```json
{"tool": "delete_model", "arguments": {"name": "example-move"}}
```
