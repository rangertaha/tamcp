"""Writes the values of TA-Lib that the tests expect. Run it from the root of the repo.

    pip install TA-Lib
    python3 e2e/testdata/known_values.py

talib.json has values of every function on the example prices. candles.json has
made-up candles in which every candlestick pattern shows up, and all signals.
"""

import csv
import json
import math

import numpy as np
import talib
from talib import abstract

SYMBOL, BARS = "ABJ", 300
AT = [59, 120, 200, 299]  # bars that are written, with the first one that has a value

# tamcp's name of each output, when TA-Lib has more than one.
OUTPUTS = {
    "aroondown": "down", "aroonup": "up", "leadsine": "lead_sine", "inphase": "in_phase",
    "upperband": "upper", "middleband": "middle", "lowerband": "lower",
    "macdsignal": "signal", "macdhist": "histogram", "minidx": "min_idx", "maxidx": "max_idx",
    "slowk": "k", "slowd": "d", "fastk": "k", "fastd": "d",
}
# tamcp's name of each argument.
ARGS = {
    "timeperiod": "period", "fastperiod": "fast_period", "slowperiod": "slow_period",
    "signalperiod": "signal_period", "fastk_period": "fast_k_period", "fastd_period": "fast_d_period",
    "slowk_period": "slow_k_period", "slowd_period": "slow_d_period", "vfactor": "v_factor",
    "fastlimit": "fast_limit", "slowlimit": "slow_limit", "minperiod": "min_period",
    "maxperiod": "max_period", "timeperiod1": "period1", "timeperiod2": "period2",
    "timeperiod3": "period3", "startvalue": "start_value", "offsetonreverse": "offset_on_reverse",
    "accelerationinitlong": "acceleration_init_long", "accelerationlong": "acceleration_long",
    "accelerationmaxlong": "acceleration_max_long", "accelerationinitshort": "acceleration_init_short",
    "accelerationshort": "acceleration_short", "accelerationmaxshort": "acceleration_max_short",
}


# TA-Lib functions that tamcp doesn't have, or that follow another definition.
SKIP = """SWAK_2PHP SWAK_BP SWAK_HP CUMSUM SUM AC AO ASI CG CHOPTR CMOU COPPOCK CRSI DOSC ERI FISHER FOSC FRACTAL GATOR
    IBS IMI KDJ KST KSTEXT MACDV PSO PSY QSTICK SI SMI SQZMOM STC TSI VORTEX WAVETREND ALLIGATOR ALMA CE CKSP
    CPR FRAMA ICHIMOKU KC MAENV MCGD RMA SSF SUPERTREND SWAK_BUTTER SWAK_GAUSS VIDYA ZIGZAG ZLEMA AVGDEV HA
    KURTOSIS PERCENTILE PERCENTRANK SHARPE SKEW SORTINO ADR CVI MASSI PERCENTB ROGERSSATCHELL RVI RVIR ULCER
    ULCER_ROLL EMV KVO MARKETFI PVO RVOL""".split()

# Too rare for a random walk: open, high, low and close of a mat hold, after bars to compare it with.
MAT_HOLD = [(1000 + i % 2 * 10, 1015, 995, 1010 - i % 2 * 10) for i in range(15)] + [
    (1000, 1031, 999, 1030), (1034, 1035, 1031, 1032), (1031, 1032, 1027, 1028), (1029, 1030, 1026, 1027),
    (1028, 1041, 1027, 1040)]

PRICES = "examples/prices.csv"
VALUES = "e2e/testdata/talib.json"
CANDLES = "internal/tools/indicators/all/testdata/candles.json"


def values():
    rows = []
    with open(PRICES) as f:
        for row in csv.DictReader(f):
            if row["sym"] == SYMBOL:
                rows.append(row)
                if len(rows) == BARS:
                    break
    price = {k: np.array([float(r[c]) for r in rows]) for k, c in
             [("open", "open"), ("high", "high"), ("low", "low"), ("close", "close"), ("volume", "vol")]}
    price["periods"] = np.array([5.0 + i % 10 for i in range(BARS)])

    out = {}
    for name in talib.get_functions():
        if name in SKIP:
            continue
        fn = abstract.Function(name)
        data = dict(price)
        if name in ("ACOS", "ASIN"):  # only defined up to 1
            data["close"] = price["close"] / 1000
        result = fn(data)
        if len(fn.output_names) == 1:
            result = [result]
        # Moving average types are left at their default, and candlestick
        # patterns have no arguments in tamcp.
        args = {} if name.startswith("CDL") else {
            ARGS.get(k, k): v for k, v in fn.parameters.items() if "matype" not in k}
        if name in ("APO", "PPO"):
            args["matype"] = "EMA"
        if name == "VAR":
            args = {"period": args["period"]}
        series = {}
        for key, s in zip(fn.output_names, result):
            s = [float(v) for v in s]
            if name == "SAREXT":  # tamcp has no sign for short positions
                s = [abs(v) for v in s]
            key = "values" if len(fn.output_names) == 1 else OUTPUTS.get(key, key)
            first = max(fn.lookback, next(i for i, v in enumerate(s) if not math.isnan(v)))
            series[key] = {"first": first, "at": {i: s[i] for i in [first, *AT] if i >= first}}
        out[name.lower()] = {"args": args, "series": series}
    with open(VALUES, "w") as f:
        json.dump({"talib": VERSION, "symbol": SYMBOL, "bars": BARS, "indicators": out}, f, indent=1)
        f.write("\n")


def candles():
    """Keeps the bars around the first signals of each kind in a long random walk."""
    rng = np.random.default_rng(7)
    n = 2_000_000
    open_ = 5000 + np.cumsum(rng.integers(-9, 10, n) // rng.integers(1, 5, n // 1000).repeat(1000))
    open_ -= open_.min() - 100
    close = open_ + rng.integers(-4, 5, n) * rng.integers(0, 3, n)
    calm = rng.random(n) < 0.4  # candles without shadows are part of many patterns
    high = np.maximum(open_, close) + np.where(calm, 0, rng.integers(0, 10, n))
    low = np.minimum(open_, close) - np.where(calm, 0, rng.integers(0, 10, n))
    bars = [x.astype(float) for x in (open_, high, low, close)]
    patterns = talib.get_function_groups()["Pattern Recognition"]
    keep = []
    for name in patterns:
        signals = getattr(talib, name)(*bars)
        for value in sorted(set(signals.tolist()) - {0}):
            for i in np.flatnonzero(signals[20:] == value)[:3] + 20:
                keep.extend(range(i - 20, i + 1))  # 14 bars is the longest lookback
    bars = [np.append(x[keep], y) for x, y in zip(bars, zip(*MAT_HOLD))]
    out = {"talib": VERSION}
    for key, x in zip(["open", "high", "low", "close"], bars):
        out[key] = [int(v) for v in x]
    out["signals"] = {}
    for name in patterns:
        signals = getattr(talib, name)(*bars)
        if not signals.any():
            raise SystemExit(f"{name} never shows up")
        out["signals"][name.lower()] = {int(i): int(signals[i]) for i in np.flatnonzero(signals)}
    with open(CANDLES, "w") as f:
        f.write("{\n" + ",\n".join(f"{json.dumps(k)}: {json.dumps(v, separators=(',', ':'))}" for k, v in out.items()) + "\n}\n")


VERSION = talib.__ta_version__.decode().split()[0]
values()
candles()
