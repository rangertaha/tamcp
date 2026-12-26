# Indicators

All 330 indicators of the `indicator` tool, with their arguments and defaults. Arguments without a default are arrays.

This file is made by `make indicators-md`.

* [candlestick](#candlestick) (61)
* [cycle](#cycle) (7)
* [math](#math) (15)
* [momentum](#momentum) (88)
* [operator](#operator) (11)
* [overlap](#overlap) (47)
* [price](#price) (10)
* [statistic](#statistic) (24)
* [trend](#trend) (9)
* [volatility](#volatility) (24)
* [volume](#volume) (34)

## candlestick

| Indicator | Description | Outputs |
|---|---|---|
| `cdl2crows(open, high, low, close)` | Two Crows candlestick pattern |  |
| `cdl3blackcrows(open, high, low, close)` | Three Black Crows candlestick pattern |  |
| `cdl3inside(open, high, low, close)` | Three Inside Up/Down candlestick pattern |  |
| `cdl3linestrike(open, high, low, close)` | Three Line Strike candlestick pattern |  |
| `cdl3outside(open, high, low, close)` | Three Outside Up/Down candlestick pattern |  |
| `cdl3starsinsouth(open, high, low, close)` | Three Stars in the South candlestick pattern |  |
| `cdl3whitesoldiers(open, high, low, close)` | Three White Soldiers candlestick pattern |  |
| `cdlabandonedbaby(open, high, low, close)` | Abandoned Baby candlestick pattern |  |
| `cdladvanceblock(open, high, low, close)` | Advance Block candlestick pattern |  |
| `cdlbelthold(open, high, low, close)` | Belt-hold candlestick pattern |  |
| `cdlbreakaway(open, high, low, close)` | Breakaway candlestick pattern |  |
| `cdlclosingmarubozu(open, high, low, close)` | Closing Marubozu candlestick pattern |  |
| `cdlconcealbabyswall(open, high, low, close)` | Concealing Baby Swallow candlestick pattern |  |
| `cdlcounterattack(open, high, low, close)` | Counterattack candlestick pattern |  |
| `cdldarkcloudcover(open, high, low, close)` | Dark Cloud Cover candlestick pattern |  |
| `cdldoji(open, high, low, close)` | Doji candlestick pattern |  |
| `cdldojistar(open, high, low, close)` | Doji Star candlestick pattern |  |
| `cdldragonflydoji(open, high, low, close)` | Dragonfly Doji candlestick pattern |  |
| `cdlengulfing(open, high, low, close)` | Engulfing candlestick pattern |  |
| `cdleveningdojistar(open, high, low, close)` | Evening Doji Star candlestick pattern |  |
| `cdleveningstar(open, high, low, close)` | Evening Star candlestick pattern |  |
| `cdlgapsidesidewhite(open, high, low, close)` | Gap Side-by-Side White candlestick pattern |  |
| `cdlgravestonedoji(open, high, low, close)` | Gravestone Doji candlestick pattern |  |
| `cdlhammer(open, high, low, close)` | Hammer candlestick pattern |  |
| `cdlhangingman(open, high, low, close)` | Hanging Man candlestick pattern |  |
| `cdlharami(open, high, low, close)` | Harami candlestick pattern |  |
| `cdlharamicross(open, high, low, close)` | Harami Cross candlestick pattern |  |
| `cdlhighwave(open, high, low, close)` | High-Wave candlestick pattern |  |
| `cdlhikkake(open, high, low, close)` | Hikkake candlestick pattern |  |
| `cdlhikkakemod(open, high, low, close)` | Hikkake Modified candlestick pattern |  |
| `cdlhomingpigeon(open, high, low, close)` | Homing Pigeon candlestick pattern |  |
| `cdlidentical3crows(open, high, low, close)` | Identical Three Crows candlestick pattern |  |
| `cdlinneck(open, high, low, close)` | In-Neck candlestick pattern |  |
| `cdlinvertedhammer(open, high, low, close)` | Inverted Hammer candlestick pattern |  |
| `cdlkicking(open, high, low, close)` | Kicking candlestick pattern |  |
| `cdlkickingbylength(open, high, low, close)` | Kicking by Length candlestick pattern |  |
| `cdlladderbottom(open, high, low, close)` | Ladder Bottom candlestick pattern |  |
| `cdllongleggeddoji(open, high, low, close)` | Long-Legged Doji candlestick pattern |  |
| `cdllongline(open, high, low, close)` | Long Line candlestick pattern |  |
| `cdlmarubozu(open, high, low, close)` | Marubozu candlestick pattern |  |
| `cdlmatchinglow(open, high, low, close)` | Matching Low candlestick pattern |  |
| `cdlmathold(open, high, low, close)` | Mat Hold candlestick pattern |  |
| `cdlmorningdojistar(open, high, low, close)` | Morning Doji Star candlestick pattern |  |
| `cdlmorningstar(open, high, low, close)` | Morning Star candlestick pattern |  |
| `cdlonneck(open, high, low, close)` | On-Neck candlestick pattern |  |
| `cdlpiercing(open, high, low, close)` | Piercing candlestick pattern |  |
| `cdlrickshawman(open, high, low, close)` | Rickshaw Man candlestick pattern |  |
| `cdlrisefall3methods(open, high, low, close)` | Rising/Falling Three Methods candlestick pattern |  |
| `cdlseparatinglines(open, high, low, close)` | Separating Lines candlestick pattern |  |
| `cdlshootingstar(open, high, low, close)` | Shooting Star candlestick pattern |  |
| `cdlshortline(open, high, low, close)` | Short Line candlestick pattern |  |
| `cdlspinningtop(open, high, low, close)` | Spinning Top candlestick pattern |  |
| `cdlstalledpattern(open, high, low, close)` | Stalled Pattern candlestick pattern |  |
| `cdlsticksandwich(open, high, low, close)` | Stick Sandwich candlestick pattern |  |
| `cdltakuri(open, high, low, close)` | Takuri candlestick pattern |  |
| `cdltasukigap(open, high, low, close)` | Tasuki Gap candlestick pattern |  |
| `cdlthrusting(open, high, low, close)` | Thrusting candlestick pattern |  |
| `cdltristar(open, high, low, close)` | Tristar candlestick pattern |  |
| `cdlunique3river(open, high, low, close)` | Unique Three River candlestick pattern |  |
| `cdlupsidegap2crows(open, high, low, close)` | Upside Gap Two Crows candlestick pattern |  |
| `cdlxsidegap3methods(open, high, low, close)` | Up/Down-side Gap Three Methods candlestick pattern |  |

## cycle

| Indicator | Description | Outputs |
|---|---|---|
| `cyber_cycle(values, alpha=0.07)` | Ehlers Cyber Cycle: dominant cycle component of a smoothed price series. |  |
| `decycler(values, period=50)` | Ehlers High-Pass Decycler: low-pass component (real - HP). Removes cycles shorter than `period`. |  |
| `ht_dcperiod(values)` | Hilbert Transform Dominant Cycle Period |  |
| `ht_dcphase(values)` | Hilbert Transform Dominant Cycle Phase |  |
| `ht_phasor(values)` | Hilbert Transform Phasor (in_phase, quadrature). | `in_phase`, `quadrature` |
| `ht_sine(values)` | Hilbert Transform SineWave (sine, lead_sine). | `lead_sine`, `sine` |
| `ht_trendmode(values)` | Hilbert Transform trend/cycle mode |  |

## math

| Indicator | Description | Outputs |
|---|---|---|
| `acos(values)` | Vector Trigonometric ACos |  |
| `asin(values)` | Vector Trigonometric ASin |  |
| `atan(values)` | Vector Trigonometric ATan |  |
| `ceil(values)` | Vector Ceil |  |
| `cos(values)` | Vector Trigonometric Cos |  |
| `cosh(values)` | Vector Trigonometric Cosh |  |
| `exp(values)` | Vector Arithmetic Exp |  |
| `floor(values)` | Vector Floor |  |
| `ln(values)` | Vector Log Natural |  |
| `log10(values)` | Vector Log10 |  |
| `sin(values)` | Vector Trigonometric Sin |  |
| `sinh(values)` | Vector Trigonometric Sinh |  |
| `sqrt(values)` | Vector Square Root |  |
| `tan(values)` | Vector Trigonometric Tan |  |
| `tanh(values)` | Vector Trigonometric Tanh |  |

## momentum

| Indicator | Description | Outputs |
|---|---|---|
| `adx(high, low, close, period=14)` | Average Directional Movement Index |  |
| `adxr(high, low, close, period=14)` | Average Directional Movement Index Rating |  |
| `ao(high, low)` | Awesome Oscillator: SMA((H+L)/2, 5) − SMA((H+L)/2, 34). |  |
| `ao_acc(high, low)` | Bill Williams' Acceleration/Deceleration: AO - SMA(AO, 5). |  |
| `apo(values, fast_period=12, slow_period=26, matype=SMA)` | Absolute Price Oscillator |  |
| `aroon(high, low, period=14)` | Aroon up/down. Returns down, up. | `down`, `up` |
| `aroonosc(high, low, period=14)` | Aroon Oscillator |  |
| `bbp(values, period=20, nbdevup=2, nbdevdn=2)` | Bollinger %B: (close - lower) / (upper - lower). |  |
| `bbp_signal(values, period=20, nbdevup=2, nbdevdn=2, signal_period=9)` | Bollinger %B with an EMA-smoothed signal line. | `bbp`, `signal` |
| `bias(values, period=26)` | Bias: 100 \* (close - SMA(close, p)) / SMA(close, p). |  |
| `bop(open, high, low, close)` | Balance of Power |  |
| `brar(open, high, low, close, period=26)` | BRAR. Returns AR (open vs range) and BR (prior close vs range) over `period` bars. | `ar`, `br` |
| `cci(high, low, close, period=14)` | Commodity Channel Index |  |
| `cci_signal(high, low, close, period=20, signal_period=9)` | Commodity Channel Index with an EMA-smoothed signal line. | `cci`, `signal` |
| `cfo(values, period=9)` | Chande Forecast Oscillator: 100 \* (real - TSF(real, p)) / real. |  |
| `cmo(values, period=14)` | Chande Momentum Oscillator |  |
| `coppock(values, long_period=14, short_period=11, wma_period=10)` | Coppock Curve: WMA(ROC(c, long) + ROC(c, short), wma_period). Defaults 14/11/10. |  |
| `crsi(values, rsi_period=3, streak_period=2, rank_period=100)` | Connors RSI = (RSI(close, rsi_period) + RSI(streak, streak_period) + percent_rank(ROC, rank_period)) / 3. |  |
| `cti(values, period=12)` | Correlation Trend Indicator: rolling Pearson correlation of price vs a linear time index over p bars. |  |
| `dem(high, low, period=14)` | DeMarker: SMA(demax, p) / (SMA(demax, p) + SMA(demin, p)) where demax = max(Δhigh, 0), demin = max(-Δlow, 0). |  |
| `donchian_pct(high, low, close, period=20)` | Donchian %B: (close - lower) / (upper - lower) over `period` bars. |  |
| `dpo(values, period=20)` | Detrended Price Oscillator: close[i - (p/2+1)] - SMA(close, p)[i]. |  |
| `dx(high, low, close, period=14)` | Directional Movement Index |  |
| `ema_diff(values, fast_period=12, slow_period=26)` | EMA(real, fast) - EMA(real, slow). The MACD line absent the signal smoothing. |  |
| `er(values, period=10)` | Kaufman Efficiency Ratio: \|close - close[-p]\| / SUM(\|Δclose\|, p). Range [0,1]. |  |
| `eri(high, low, close, period=13)` | Elder Ray Index. Returns bull = high - EMA(close,p) and bear = low - EMA(close,p). | `bear`, `bull` |
| `fisher(high, low, period=9)` | Ehlers Fisher Transform of (H+L)/2. Returns fisher and a one-bar lagged signal series. | `fisher`, `signal` |
| `gator(high, low)` | Gator Oscillator (Bill Williams): upper = \|jaw - teeth\|, lower = -\|teeth - lips\|. | `lower`, `upper` |
| `ifisher(values, amplitude=1)` | Inverse Fisher Transform of a signal. Compresses input into [-1,+1]. Apply `amplitude \* signal` first; commonly run on (RSI-50)\*0.1. |  |
| `inertia(open, high, low, close, rvi_period=14, regression_period=20)` | Inertia: linear regression smoothing of RVI over `regression_period`. |  |
| `kcb(high, low, close, period=20, multiplier=2)` | Keltner %B: (close - lower_kc) / (upper_kc - lower_kc). |  |
| `kdj(high, low, close, period=9)` | KDJ stochastic. Returns k, d, j series. K and D are 2/3-1/3 smoothings of the raw stochastic; J = 3K - 2D. | `d`, `j`, `k` |
| `kst(values, roc1=10, roc2=15, roc3=20, roc4=30, sma1=10, sma2=10, sma3=10, sma4=15, signal_period=9)` | Know Sure Thing: weighted sum of four ROC SMAs plus an SMA-smoothed signal. | `kst`, `signal` |
| `macd(values, fast_period=12, slow_period=26, signal_period=9)` | MACD. Returns macd, signal, histogram. | `histogram`, `macd`, `signal` |
| `macd_hist(values, fast_period=12, slow_period=26, signal_period=9)` | MACD histogram only (macd - signal). Convenience wrapper for plotting just the histogram. |  |
| `macd_pct(values, fast_period=12, slow_period=26, signal_period=9)` | MACD divided by close in percent: 100 \* MACD / close. |  |
| `macd_v(high, low, close, fast_period=12, slow_period=26, signal_period=9)` | MACD-V: (EMA(close, fast) - EMA(close, slow)) / ATR(slow) \* 100. Returns macd_v, signal, histogram. | `histogram`, `macd_v`, `signal` |
| `macd_zero_lag(values, fast_period=12, slow_period=26, signal_period=9)` | Zero-Lag MACD: ZLEMA(fast) - ZLEMA(slow), with ZLEMA signal and histogram. | `histogram`, `macd`, `signal` |
| `macd_zl_hist(values, fast_period=12, slow_period=26, signal_period=9)` | Zero-Lag MACD histogram only (zl_macd - zl_signal). |  |
| `macdext(values, fast_period=12, fast_matype=SMA, slow_period=26, slow_matype=SMA, signal_period=9, signal_matype=SMA)` | MACDEXT with controllable MA kinds. | `histogram`, `macd`, `signal` |
| `macdfix(values, signal_period=9)` | MACDFIX (fast=12, slow=26 fixed). | `histogram`, `macd`, `signal` |
| `mansfield(a, b, period=52)` | Mansfield Relative Strength: 100 \* (a/b - SMA(a/b, p)) / SMA(a/b, p). Compares asset `a` to benchmark `b`. |  |
| `mfi(high, low, close, volume, period=14)` | Money Flow Index |  |
| `minus_di(high, low, close, period=14)` | Minus Directional Indicator |  |
| `minus_dm(high, low, period=14)` | Minus Directional Movement |  |
| `mom(values, period=10)` | Momentum |  |
| `mom_signal(values, period=10, signal_period=9)` | Momentum with an EMA-smoothed signal line. | `mom`, `signal` |
| `pgo(high, low, close, period=14)` | Pretty Good Oscillator: (close - SMA(close,p)) / EMA(TR, p). |  |
| `plus_di(high, low, close, period=14)` | Plus Directional Indicator |  |
| `plus_dm(high, low, period=14)` | Plus Directional Movement |  |
| `ppo(values, fast_period=12, slow_period=26, matype=SMA)` | Percentage Price Oscillator |  |
| `ppo_signal(values, fast_period=12, slow_period=26, signal_period=9, matype=EMA)` | Percentage Price Oscillator with an EMA-smoothed signal line. | `ppo`, `signal` |
| `psl(values, period=12)` | Psychological Line: 100 \* (count of up bars over the last p bars) / p. |  |
| `pwo(values, fast_period=13, slow_period=34)` | Percent Williams Oscillator: 100 \* (WMA(real, fast) - WMA(real, slow)) / WMA(real, slow). |  |
| `qqe(values, period=14, smooth=5, factor=4.236)` | Quantitative Qualitative Estimation (simplified). Returns rsi_ma (EMA of RSI) and dar (dynamic ATR-of-RSI band). | `dar`, `rsi_ma` |
| `reflex(values, period=20)` | Ehlers Reflex: SSF-prefiltered mean-reversion oscillator. Sign-of-momentum companion to TrendFlex. |  |
| `rmi(values, period=14, momentum=4)` | Relative Momentum Index: RSI variant comparing close to close[t-momentum] with Wilder smoothing. |  |
| `roc(values, period=10)` | Rate of change |  |
| `roc_signal(values, period=10, signal_period=9)` | Rate of Change with an EMA-smoothed signal line. Returns roc and signal. | `roc`, `signal` |
| `rocp(values, period=10)` | Rate of change Percentage |  |
| `rocr(values, period=10)` | Rate of change Ratio |  |
| `rocr100(values, period=10)` | Rate of change Ratio (×100) |  |
| `rocs(values, period=10, smooth=10)` | Smoothed ROC: SMA(ROC(real, period), smooth). |  |
| `rsi(values, period=14)` | Relative Strength Index |  |
| `rsi_smoothed(values, rsi_period=14, smooth_period=5)` | EMA-smoothed RSI: EMA(RSI(close, rsi_period), smooth_period). |  |
| `rvi(open, high, low, close, period=10)` | Relative Vigor Index. Returns rvi and a 4-bar SWMA signal. | `rvi`, `signal` |
| `smi(high, low, close, length=10, smooth_period=3, signal_period=3)` | Stochastic Momentum Index. Returns smi and an EMA-smoothed signal. | `signal`, `smi` |
| `squeeze(high, low, close, bb_length=20, bb_mult=2, kc_length=20, kc_mult=1.5, mom_length=12)` | LazyBear Squeeze Momentum. Returns squeeze (1 when Bollinger inside Keltner) and momentum (LINEARREG of detrended price). | `momentum`, `squeeze` |
| `squeeze_pro(high, low, close, bb_length=20, bb_mult=2, kc_length=20, kc_mult_low=2, kc_mult_mid=1.5, kc_mult_high=1, mom_length=12)` | TTM Squeeze Pro. Tracks Bollinger-inside-Keltner compression at 3 KC widths plus the LINEARREG momentum series. | `momentum`, `squeeze_high`, `squeeze_low`, `squeeze_mid` |
| `stc(values, fast_period=23, slow_period=50, cycle=10, factor=0.5)` | Schaff Trend Cycle: double-stochastic of MACD. Defaults fast=23, slow=50, cycle=10, factor=0.5. |  |
| `stoch(high, low, close, fast_k_period=5, slow_k_period=3, slow_k_matype=SMA, slow_d_period=3, slow_d_matype=SMA)` | Stochastic Oscillator (slow). Returns k, d. | `d`, `k` |
| `stoch_diff(high, low, close, fastk_period=14, slowk_period=3, slowd_period=3)` | Stochastic spread: slow K - slow D (SMA-smoothed) over the configured periods. |  |
| `stochf(high, low, close, fast_k_period=5, fast_d_period=3, fast_d_matype=SMA)` | Stochastic Fast. Returns k, d. | `d`, `k` |
| `stochrsi(values, period=14, fast_k_period=5, fast_d_period=3, fast_d_matype=SMA)` | Stochastic RSI | `d`, `k` |
| `swing_index(open, high, low, close)` | Wilder Swing Index (simplified, no limit-move scaling): 50 \* Δclose-style numerator / max(\|h - c[-1]\|, \|l - c[-1]\|). |  |
| `tdi(values, rsi_period=13, mab_period=2, mbl_period=7, band_period=34, dev_mult=1.6185)` | Trader's Dynamic Index. Returns rsi (raw), mab, mbl, upper, middle, lower bands of RSI. | `lower`, `mab`, `mbl`, `middle`, `rsi`, `upper` |
| `tii(values, sma_period=60, sum_period=30)` | Trend Intensity Index: 100 \* SUM(positive deviations) / (SUM(positive) + SUM(negative)) over (sma_period, sum_period). |  |
| `trendflex(values, period=20)` | Ehlers TrendFlex: SSF-prefiltered slope normalised by its rolling RMS. |  |
| `trix(values, period=30)` | 1-day ROC of triple-smoothed EMA |  |
| `trix_signal(values, period=30, signal_period=9)` | TRIX with an SMA signal line. Returns trix and signal. | `signal`, `trix` |
| `tsi(values, long_period=25, short_period=13, signal_period=13)` | True Strength Index. Returns tsi and an EMA-smoothed signal. | `signal`, `tsi` |
| `ultosc(high, low, close, period1=7, period2=14, period3=28)` | Ultimate Oscillator |  |
| `vortex(high, low, close, period=14)` | Vortex Indicator: VI+ and VI− over the look-back period. | `vi_minus`, `vi_plus` |
| `vortex_diff(high, low, close, period=14)` | Vortex spread: VI+ - VI- over `period` bars. |  |
| `willr(high, low, close, period=14)` | Williams' %R |  |
| `willr_signal(high, low, close, period=14, signal_period=9)` | Williams %R with an EMA-smoothed signal line. | `signal`, `willr` |
| `wma_diff(values, fast_period=12, slow_period=26)` | WMA(real, fast) - WMA(real, slow). WMA-based MACD-line analogue. |  |
| `wt(high, low, close, n1=10, n2=21)` | LazyBear Wave Trend Oscillator. Returns wt1 and wt2 (SMA(wt1, 4)). | `wt1`, `wt2` |

## operator

| Indicator | Description | Outputs |
|---|---|---|
| `add(a, b)` | Vector Add (a + b) |  |
| `div(a, b)` | Vector Div (a / b) |  |
| `max(values, period=30)` | Rolling maximum |  |
| `maxindex(values, period=30)` | Index of rolling maximum |  |
| `min(values, period=30)` | Rolling minimum |  |
| `minindex(values, period=30)` | Index of rolling minimum |  |
| `minmax(values, period=30)` | Rolling min and max. Returns min, max. | `max`, `min` |
| `minmaxindex(values, period=30)` | Indices of rolling min and max. | `max_idx`, `min_idx` |
| `mult(a, b)` | Vector Mult (a \* b) |  |
| `sub(a, b)` | Vector Sub (a - b) |  |
| `sum_window(values, period=30)` | Rolling sum (TA-Lib SUM) |  |

## overlap

| Indicator | Description | Outputs |
|---|---|---|
| `alligator(high, low)` | Bill Williams Alligator: jaw=SMMA(13) lagged 8, teeth=SMMA(8) lagged 5, lips=SMMA(5) lagged 3 of (H+L)/2. | `jaw`, `lips`, `teeth` |
| `alma(values, window=9, sigma=6, offset=0.85)` | Arnaud Legoux Moving Average. Gaussian-weighted MA with `offset` (0..1) and `sigma` shape parameters. |  |
| `bbands(values, period=5, nbdevup=2, nbdevdn=2, matype=SMA)` | Bollinger Bands. Returns upper, middle, lower. | `lower`, `middle`, `upper` |
| `camarilla(high, low, close)` | Camarilla Pivot Points using prior bar's HLC. Returns pp, r1..r4, s1..s4. | `pp`, `r1`, `r2`, `r3`, `r4`, `s1`, `s2`, `s3`, `s4` |
| `chande_kroll(high, low, close, atr_period=10, multiplier=1, max_period=9)` | Chande Kroll Stop. Returns long_stop = highest(high - mult\*ATR, max_period) and short_stop = lowest(low + mult\*ATR, max_period). | `long_stop`, `short_stop` |
| `chandelier_exit(high, low, close, period=22, multiplier=3)` | Chandelier Exit: ATR-offset trailing stops from rolling high (long) and rolling low (short). | `long_exit`, `short_exit` |
| `dema(values, period=30)` | Double Exponential Moving Average |  |
| `demark_pivots(open, high, low, close)` | DeMark Pivot Points using prior bar's OHLC. Returns pp, r1, s1. | `pp`, `r1`, `s1` |
| `donchian(high, low, period=20)` | Donchian Channels. Returns upper, middle, lower over the look-back period. | `lower`, `middle`, `upper` |
| `ema(values, period=30)` | Exponential Moving Average |  |
| `fcb(high, low)` | Fractal Chaos Bands: most recent up-fractal high (upper) and down-fractal low (lower), carried forward. | `lower`, `upper` |
| `fib_pivots(high, low, close)` | Fibonacci Pivot Points using prior bar's HLC. Returns pp, r1..r3, s1..s3. | `pp`, `r1`, `r2`, `r3`, `s1`, `s2`, `s3` |
| `frama(high, low, close, period=16)` | Fractal Adaptive Moving Average (Ehlers): EMA whose smoothing constant adapts to the fractal dimension over an even `period`. |  |
| `fwma(values, period=10)` | Fibonacci Weighted MA: weights are F_2..F_(p+1), newest weight largest. |  |
| `gaussian(values, period=20)` | Ehlers 4-pole Gaussian Filter: sharper roll-off than EMA at the same nominal period. |  |
| `gd(values, period=10, v=0.7)` | Generalized DEMA: (1+v) \* EMA(real, p) - v \* EMA(EMA(real, p), p). v=0 → SMA-like; v=1 → DEMA. |  |
| `hilo(high, low, close, high_length=13, low_length=21)` | Gann Hi-Lo activator. Returns hilo (selected MA based on trend) and direction (+1/-1). | `direction`, `hilo` |
| `hma(values, period=20)` | Hull Moving Average (Alan Hull): WMA(2\*WMA(p/2) - WMA(p), √p). |  |
| `ht_trendline(values)` | Hilbert Transform Instantaneous Trendline |  |
| `hwma(values, na=0.2, nb=0.1, nc=0.1)` | Holt-Winters MA: triple-exponential smoothing with level, trend, and acceleration constants. |  |
| `ichimoku(high, low, close, tenkan=9, kijun=26, senkou=52, displacement=26)` | Ichimoku Cloud. Returns tenkan, kijun, senkou_a, senkou_b, chikou. Per-bar element = what's plotted at that bar (Pandas TA convention). | `chikou`, `kijun`, `senkou_a`, `senkou_b`, `tenkan` |
| `kama(values, period=30)` | Kaufman Adaptive Moving Average |  |
| `ma(values, period=30, matype=SMA)` | Moving Average; ma_type selects kernel. |  |
| `mama(values, fast_limit=0.5, slow_limit=0.05)` | MESA Adaptive Moving Average. Returns mama, fama. | `fama`, `mama` |
| `mavp(values, periods, min_period=2, max_period=30, matype=SMA)` | Moving Average with Variable Period. |  |
| `mcginley(values, period=10, k=0.6)` | McGinley Dynamic: MD[i] = MD[i-1] + (c - MD[i-1]) / (k \* p \* (c/MD[i-1])^4). |  |
| `midpoint(values, period=14)` | MidPoint over period: (max+min)/2 |  |
| `midprice(high, low, period=14)` | MidPoint Price over period (high/low) |  |
| `pivot_cpr(high, low, close)` | Central Pivot Range using prior bar's HLC. Returns pivot, top central (tc), and bottom central (bc). | `bc`, `pivot`, `tc` |
| `pwma(values, period=10)` | Pascal Weighted MA: weights are binomial coefficients C(p-1, k); central sample carries the heaviest weight. |  |
| `sar(high, low, acceleration=0.02, maximum=0.2)` | Parabolic SAR. |  |
| `sarext(high, low, start_value=0, offset_on_reverse=0, acceleration_init_long=0.02, acceleration_long=0.02, acceleration_max_long=0.2, acceleration_init_short=0.02, acceleration_short=0.02, acceleration_max_short=0.2)` | Extended Parabolic SAR with separate long/short AF. Values are positive when short, TA-Lib returns them negative. |  |
| `sinwma(values, period=14)` | Sine Weighted MA: weights w[k] = sin((k+1)·π / (p+1)), centred bell-shape. |  |
| `sma(values, period=30)` | Simple Moving Average |  |
| `smma(values, period=14)` | Smoothed Moving Average (a.k.a. Wilder's RMA): (prev\*(p-1)+curr)/p, seeded with the SMA of the first p bars. |  |
| `ssf(values, period=10)` | Ehlers Super Smoother Filter (2-pole Butterworth). Sharper roll-off than EMA at the same period. |  |
| `supertrend(high, low, close, period=10, multiplier=3)` | SuperTrend: ATR-based trend follower. Returns the active band as `trend` and `direction` ∈ {+1,-1}. | `direction`, `trend` |
| `swma(values)` | Symmetric Weighted MA: classic 4-bar [1,2,2,1]/6 filter. |  |
| `t3(values, period=5, v_factor=0.7)` | Tillson T3. |  |
| `tema(values, period=30)` | Triple Exponential Moving Average |  |
| `trima(values, period=30)` | Triangular Moving Average |  |
| `vidya(values, period=14, cmo_period=9)` | Variable Index Dynamic Average: EMA whose smoothing is scaled by \|CMO\|/100 over `cmo_period`. |  |
| `vstop(high, low, close, period=20, multiplier=2)` | Volatility Stop: ATR-based trailing stop. Returns stop price and direction (+1/-1). | `direction`, `stop` |
| `wma(values, period=30)` | Weighted Moving Average |  |
| `woodie(high, low, close)` | Woodie Pivot Points using prior bar's HLC. Returns pp, r1, r2, s1, s2. | `pp`, `r1`, `r2`, `s1`, `s2` |
| `zlema(values, period=20)` | Zero-Lag EMA (Ehlers): EMA of price pre-de-lagged by ⌊(p-1)/2⌋ samples. |  |
| `zlhma(values, period=20)` | Zero-Lag Hull MA: HMA computed on a de-lagged source (src[i] = 2\*real[i] - real[i-(p-1)/2]). |  |

## price

| Indicator | Description | Outputs |
|---|---|---|
| `avgprice(open, high, low, close)` | (open+high+low+close)/4 |  |
| `heikin_ashi(open, high, low, close)` | Heikin-Ashi candles. Returns ha_open, ha_high, ha_low, ha_close. | `ha_close`, `ha_high`, `ha_low`, `ha_open` |
| `hlc3(high, low, close)` | Typical Price: (high + low + close) / 3. |  |
| `medprice(high, low)` | (high+low)/2 |  |
| `medprice_smoothed(high, low, period=14)` | EMA-smoothed Median Price (h+l)/2 over `period` bars. |  |
| `ohlc4(open, high, low, close)` | OHLC Average: (open + high + low + close) / 4. |  |
| `tp_smoothed(high, low, close, period=14)` | EMA of Typical Price (HLC3). |  |
| `typprice(high, low, close)` | (high+low+close)/3 |  |
| `wclprice(high, low, close)` | (high+low+2\*close)/4 |  |
| `wcp_smoothed(high, low, close, period=14)` | EMA-smoothed Weighted Close Price (h+l+2c)/4. |  |

## statistic

| Indicator | Description | Outputs |
|---|---|---|
| `beta(a, b, period=5)` | Beta |  |
| `bsts(values, max_iter=200)` | Bayesian Structural Time Series (local linear trend): fits level + slope state-space model via Kalman-filter ML and returns per-bar level/slope plus one-step forecast. | `iterations`, `level`, `level_series`, `log_likelihood`, `next_stddev`, `next_value`, `sigma_level`, `sigma_obs`, `sigma_slope`, `slope`, `slope_series` |
| `correl(a, b, period=30)` | Pearson's correlation |  |
| `entropy(values, period=10)` | Shannon entropy (natural log) of the sliding window normalised to a probability distribution. Negative or zero values contribute nothing. |  |
| `hmm(values, num_states=2, max_iter=15)` | Gaussian HMM one-step forecast: fits a K-state HMM to log-returns and predicts the next bar's expected return, expected close, and Gaussian-mixture standard deviation. | `expected_log_return`, `expected_return_sd`, `iterations`, `last_close`, `log_likelihood`, `means`, `next_close`, `next_state_prob`, `posteriors`, `transition`, `variances` |
| `kurtosis(values, period=30)` | Rolling sample excess kurtosis over `period` bars: m4/m2² - 3. |  |
| `linearreg(values, period=14)` | Linear Regression |  |
| `linearreg_angle(values, period=14)` | Linear Regression Angle (deg) |  |
| `linearreg_intercept(values, period=14)` | Linear Regression Intercept |  |
| `linearreg_slope(values, period=14)` | Linear Regression Slope |  |
| `linreg_residuals(values, period=20)` | Residuals from a rolling linear regression: real - LINREG(real, p). |  |
| `log_return(values, period=1)` | Natural log return: ln(real[i] / real[i-period]). |  |
| `lstm(values, hidden_size=8, epochs=50, learn_rate=0.05)` | Single-cell LSTM trained via BPTT on log-returns; predicts the next bar's expected log-return and close. | `epochs`, `expected_log_return`, `final_mse`, `hidden_size`, `last_close`, `learn_rate`, `next_close`, `weight_norm` |
| `mad(values, period=30)` | Mean Absolute Deviation around the rolling mean over `period` bars. |  |
| `median(values, period=30)` | Rolling median over `period` bars. |  |
| `percent_return(values, period=1)` | Percent return: 100 \* (real[i] - real[i-period]) / real[i-period]. |  |
| `quantile(values, period=30, q=0.5)` | Rolling quantile q ∈ [0,1] with linear interpolation. |  |
| `return_zscore(values, period=30)` | Rolling Z-score of one-bar percent returns. |  |
| `skew(values, period=30)` | Rolling sample skewness over `period` bars: m3 / m2^(3/2). |  |
| `slope_pct(values, period=20)` | 100 \* LINREG slope / LINREG value over `period` bars. Comparable across instruments. |  |
| `stddev(values, period=5, nbdev=1)` | Standard deviation |  |
| `tsf(values, period=14)` | Time Series Forecast |  |
| `var(values, period=5)` | Variance |  |
| `zscore(values, period=30)` | Rolling Z-score: (real - SMA(real,p)) / STDDEV(real,p). |  |

## trend

| Indicator | Description | Outputs |
|---|---|---|
| `adx_signal(high, low, close, period=14, signal_period=9)` | ADX with an EMA-smoothed signal line. | `adx`, `signal` |
| `csi(high, low, close, period=14, scalar=1)` | Commodity Selection Index (simplified): scalar \* ADXR(period) \* ATR(period). Use scalar to apply Wilder's V/√M / (150 + COMM) externally. |  |
| `decay(values, period=5)` | Linear decay: out[i] = max(real[i], out[i-1] - 1/length, 0). Useful for fading triggers. |  |
| `decreasing(values, period=1)` | Boolean (1/0) — close[i] &lt; close[i-length]. |  |
| `fractal(high, low)` | Bill Williams Fractals. Returns up and down (1.0 marks the centre bar i-2 of a 5-bar fractal pattern; 0 elsewhere). | `down`, `up` |
| `increasing(values, period=1)` | Boolean (1/0) — close[i] > close[i-length]. |  |
| `trend_score(values, period=14)` | Sum over the last `period` bars of sign(Δclose). Range [-period, +period]. |  |
| `ttm_trend(high, low, close, period=6)` | TTM Trend bar: +1 if close > SMA((H+L)/2, period), else -1. |  |
| `vhf(values, period=28)` | Vertical Horizontal Filter: (HHV(close,p) - LLV(close,p)) / SUM(\|Δclose\|, p). |  |

## volatility

| Indicator | Description | Outputs |
|---|---|---|
| `aberration(high, low, close, length=5, atr_length=15, atr_mult=1)` | Aberration: ATR bands around SMA(HLC3). Returns upper, middle, lower. | `lower`, `middle`, `upper` |
| `accbands(high, low, close, period=20)` | Acceleration Bands. Returns upper, middle, lower SMA over `period` bars. | `lower`, `middle`, `upper` |
| `atr(high, low, close, period=14)` | Average True Range |  |
| `atr_bands(high, low, close, period=14, multiplier=2)` | ATR Bands: SMA(close, p) ± mult \* ATR(h,l,c, p). Returns upper, middle, lower. | `lower`, `middle`, `upper` |
| `bb_squeeze(values, period=20, dev=2, lookback=120)` | Boolean (1/0): 1 when the current Bollinger Bandwidth is at the lowest in the last `lookback` bars. |  |
| `bbw(values, period=20, nbdevup=2, nbdevdn=2)` | Bollinger Bandwidth (%): 100 \* (upper - lower) / middle. |  |
| `chaikin_vol(high, low, ema_period=10, roc_period=10)` | Chaikin Volatility: 100 \* ROC(EMA(H-L, ema_period), roc_period). |  |
| `chop(high, low, close, period=14)` | Choppiness Index: 100 \* log10(SUM(TR,p) / (HHV(high,p) - LLV(low,p))) / log10(p). |  |
| `ema_envelope(values, period=20, percent=2.5)` | EMA-based Envelope: EMA(close, p) \* (1 ± pct/100). Returns upper, middle, lower. | `lower`, `middle`, `upper` |
| `envelope(values, period=20, percent=2.5)` | Moving Average Envelope: SMA(close, p) \* (1 ± pct/100). Returns upper, middle, lower. | `lower`, `middle`, `upper` |
| `garch(values, max_iter=200)` | GARCH(1,1) volatility model: fits ω, α, β to log-returns by maximum likelihood with variance targeting and returns the conditional variance/stddev series plus the one-step-ahead forecast. | `alpha`, `beta`, `iterations`, `log_likelihood`, `long_run_stddev`, `long_run_variance`, `mu`, `next_stddev`, `next_variance`, `omega`, `persistence`, `stddev`, `variance` |
| `hwc(values, na=0.2, nb=0.1, nc=0.1, channel_period=20, scalar=1)` | Holt-Winters Channel: HWMA mid ± scalar \* STDDEV(close - HWMA, channel_period). Returns upper, middle, lower. | `lower`, `middle`, `upper` |
| `kc(high, low, close, period=20, multiplier=2)` | Keltner Channels: EMA(close, p) ± mult \* ATR(h,l,c, p). Returns upper, middle, lower. | `lower`, `middle`, `upper` |
| `massi(high, low, period=25)` | Mass Index: rolling sum of EMA9(H-L)/EMA9(EMA9(H-L)) over `period` bars. |  |
| `natr(high, low, close, period=14)` | Normalized Average True Range |  |
| `pdist(open, high, low, close)` | Price Distance: 2\*(high - low) - \|close - open\| + \|open - close[-1]\|. |  |
| `range_atr_pct(high, low, close, period=14)` | TR / ATR(h,l,c, period). >1 means today's true range is larger than the recent average. |  |
| `range_pct(high, low, close)` | Bar range as a percentage of close: 100 \* (high - low) / close. |  |
| `thermo(high, low, period=20)` | Elder Thermometer: max(\|Δhigh\|, \|Δlow\|) and its EMA-smoothed value. | `smoothed`, `thermo` |
| `trange(high, low, close)` | True Range |  |
| `trange_smoothed(high, low, close, period=14)` | EMA-smoothed True Range over `period` bars. |  |
| `true_range_pct(high, low, close)` | True Range as a percentage of close: 100 \* TR / close. |  |
| `ulcer(values, period=14)` | Ulcer Index: sqrt(SUM(drawdown^2, p) / p) where drawdown = 100\*(close - max(close,p))/max(close,p). |  |
| `wma_envelope(values, period=20, percent=2.5)` | WMA-based envelope: WMA(close, p) \* (1 ± pct/100). Returns upper, middle, lower. | `lower`, `middle`, `upper` |

## volume

| Indicator | Description | Outputs |
|---|---|---|
| `ad(high, low, close, volume)` | Chaikin A/D Line |  |
| `ad_pct(high, low, close, volume, period=10)` | Period-over-period percent change of the AD line: 100 \* (AD - AD[-p]) / \|AD[-p]\|. |  |
| `ad_smoothed(high, low, close, volume, period=14)` | EMA-smoothed Accumulation/Distribution line. |  |
| `ad_zscore(high, low, close, volume, period=30)` | Rolling Z-score of the Accumulation/Distribution line. |  |
| `adosc(high, low, close, volume, fast_period=3, slow_period=10)` | Chaikin A/D Oscillator |  |
| `aobv(values, volume, fast_period=4, slow_period=12)` | Accumulation OBV: fast/slow EMAs over OBV for crossover signals. | `long`, `short` |
| `cmf(high, low, close, volume, period=20)` | Chaikin Money Flow: SUM(money_flow_volume, p) / SUM(volume, p), where money_flow_volume = ((c-l)-(h-c))/(h-l) \* volume. |  |
| `cmf_signal(high, low, close, volume, period=20, signal_period=9)` | Chaikin Money Flow with an EMA-smoothed signal line. | `cmf`, `signal` |
| `cvd(close, volume)` | Cumulative Volume Delta (close-tick approximation): cumulative sign(close - prev_close) \* volume. |  |
| `efi(close, volume, period=13)` | Elder's Force Index: EMA((c - c[-1]) \* volume, period). Default period 13. |  |
| `eom(high, low, volume, period=14, divisor=1e+08)` | Ease of Movement: SMA( ((h+l)/2 - prev(h+l)/2) / ((volume/divisor)/(h-l)), period ). |  |
| `fve(high, low, close, volume, period=22, factor=0.3)` | Finite Volume Element: directional volume index using a STDDEV-based intraday cutoff. |  |
| `kvo(high, low, close, volume, fast_period=34, slow_period=55, signal_period=13)` | Klinger Volume Oscillator: EMA(volume_force, fast) - EMA(volume_force, slow). Returns kvo and an EMA-smoothed signal. | `kvo`, `signal` |
| `kvo_pct(high, low, close, volume, fast_period=34, slow_period=55, signal_period=13)` | KVO normalised: 100 \* KVO / SMA(\|KVO\|, slow_period). Comparable across instruments. |  |
| `mfi_signal(high, low, close, volume, period=14, signal_period=9)` | Money Flow Index with an EMA-smoothed signal line. | `mfi`, `signal` |
| `mfi_smoothed(high, low, close, volume, mfi_period=14, smooth_period=5)` | EMA-smoothed Money Flow Index. |  |
| `mfv(high, low, close, volume)` | Per-bar Money Flow Volume: ((c-l) - (h-c)) / (h-l) \* volume. |  |
| `nvi(close, volume)` | Negative Volume Index. Starts at 1000; updates only on bars where volume falls vs the previous bar. |  |
| `obv(values, volume)` | On Balance Volume |  |
| `obv_signal(values, volume, signal_period=9)` | On-Balance Volume with an EMA-smoothed signal line. | `obv`, `signal` |
| `obv_smoothed(values, volume, period=21)` | EMA-smoothed On-Balance Volume. |  |
| `obv_zscore(values, volume, period=30)` | Rolling Z-score of On-Balance Volume. |  |
| `pvi(close, volume)` | Positive Volume Index. Starts at 1000; updates only on bars where volume rises vs the previous bar. |  |
| `pvr(close, volume)` | Price Volume Rank: 1 (close↑ vol↑), 2 (close↑ vol↓), 3 (close↓ vol↑), 4 (close↓ vol↓). |  |
| `pvt(close, volume)` | Price Volume Trend (cumulative): pvt[i] = pvt[i-1] + volume[i] \* (close[i] - close[i-1]) / close[i-1]. |  |
| `tmf(high, low, close, volume, period=21)` | Twiggs Money Flow: EMA(volume \* money_flow_multiplier with prior-close trueHigh/Low) / EMA(volume). |  |
| `tvi(close, volume, min_tick=0.5)` | Trade Volume Index: cumulative sign(Δclose vs ±min_tick) \* volume. |  |
| `vo(volume, fast_period=14, slow_period=28)` | Volume Oscillator: 100 \* (EMA(vol, fast) - EMA(vol, slow)) / EMA(vol, slow). |  |
| `vol_ratio(values, period=20)` | Volume Ratio: volume[i] / SMA(volume, period). >1 means above-average volume. |  |
| `vwap(high, low, close, volume)` | Cumulative Volume Weighted Average Price using HLC3 typical price. No session reset; pre-slice inputs per session if needed. |  |
| `vwap_anchored(high, low, close, volume, anchor_bars=390)` | Anchored VWAP that resets every `anchor_bars` bars (e.g. 390 for US equities daily session of 1m bars). |  |
| `vwap_pct(high, low, close, volume)` | Percentage deviation of close from the cumulative VWAP: 100 \* (close - VWAP) / VWAP. |  |
| `vwma(values, volume, period=20)` | Volume Weighted Moving Average: SUM(real\*volume, p) / SUM(volume, p). |  |
| `wad(high, low, close)` | Williams Accumulation/Distribution: cumulative sum of price action vs the prior close's true high/low. |  |
