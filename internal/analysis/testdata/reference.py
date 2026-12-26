#!/usr/bin/env python3
"""Writes reference.json: calls of the functions, and the results of the same
functions in massive-mcp (https://github.com/rangertaha/massive-mcp).

    python3 reference.py path/to/massive
"""
import json, math, random, subprocess, sys, tempfile

random.seed(7)
N = None
W = [round(100 + 8 * math.sin(i / 3) + random.gauss(0, 2), 4) for i in range(40)]
V = [round(50 + 0.6 * w + random.gauss(0, 3), 4) for w in W]
GAP = [3.0, N, 5.5, 5.5, -2.0, 0.0, 9.0, N, N, 12.0, 4.0]
SYM = [[4.0, 1.0, 0.5], [1.0, 3.0, -1.0], [0.5, -1.0, 2.0]]
GEN = [[0.0, -2.0, 1.0], [3.0, 1.0, 0.0], [1.0, 4.0, 2.0]]
TALL = [[1.0, 2.0], [3.0, 5.0], [6.0, -1.0], [0.5, 0.25]]
WIDE = [[1.0, 2.0, 3.0], [4.0, 7.0, 6.0]]
FLAT = [[1.0, 2.0], [2.0, 4.0]]
ROWS = [[a, b, round(a * b / 100 + random.gauss(0, 1), 4)] for a, b in zip(W[:15], V)] + [[1.0, N, 2.0]]
COV = [[0.04, 0.006, 0.01], [0.006, 0.09, -0.002], [0.01, -0.002, 0.0225]]
PTS = [[float(x), float(y), round(2 + x - 0.5 * y + 0.3 * x * y + random.gauss(0, 0.1), 4)] for x in range(3) for y in range(4)]
SURF = [1.0, 0.5, -0.25, 0.3, 0.1, -0.2]
YES = [1.0, 0.0, 1.0, 1.0, 0.0, 0.0, 1.0, N]
SCORE = [0.9, 0.4, 0.35, 0.8, 0.8, 0.1, 0.6, 0.3]
NEWS = "Shares didn't fall sharply. Profits rose 12.5% to $1,200 million, a very strong record; analysts aren\u2019t worried about slightly weaker sales!"
BAD = "The company collapsed after a fraud scandal. It lost everything?"

calls = []


def call(name, *args):
    calls.append((name, args))


for name in "vec_dot vec_add vec_sub vec_mul vec_cosine vec_angle vec_distance vec_project vec_outer".split():
    call(name, [1.0, 2.0, 3.0], [4.0, -5.0, 6.5])
    call(name, [1.0, 2.0], [0.0, 0.0])
call("vec_dot", [1.0], [1.0, 2.0])
call("vec_dot", [1.0, N], [1.0, 2.0])
call("vec_distance", [1.0, 2.0], [4.0, -2.0], 1.0)
call("vec_distance", [1.0, 2.0], [4.0, -2.0], 0.5)
for name in "vec_norm vec_unit vec_sum vec_mean vec_stddev vec_argmax softmax standardize min_max_scale poly_derivative poly_integral poly_roots mat_diag".split():
    call(name, [2.0, -3.0, 6.0])
call("vec_norm", [2.0, -3.0, 6.0], 1.0)
call("vec_unit", [0.0, 0.0])
call("vec_stddev", [1.0])
call("vec_argmax", [N, 3.0, 5.0, 5.0])
call("vec_scale", [1.0, -2.0], 2.5)
call("mat_mul", TALL, WIDE)
call("mat_mul", TALL, TALL)
call("mat_vec", GEN, [1.0, 2.0, 3.0])
call("mat_vec", GEN, [1.0, 2.0])
call("mat_add", SYM, GEN)
call("mat_add", SYM, WIDE)
call("mat_scale", WIDE, -0.5)
call("mat_identity", 3)
call("mat_identity", 0)
for name in "mat_transpose mat_diagonal mat_trace mat_det mat_rank mat_inverse mat_pinv mat_norm mat_condition mat_exp mat_cholesky eigenvalues eigenvalues_im eigenvectors eigenvector spectral_radius svd_values svd_u svd_vt qr_q qr_r".split():
    for m in (SYM, GEN, TALL, WIDE):
        call(name, m)
    if name not in ("mat_condition", "svd_u", "svd_vt", "qr_q"):
        call(name, FLAT)
call("eigenvector", SYM, 3)
call("eigenvector", SYM, 4)
call("eigenvalues", [[0.0, -1.0], [1.0, 0.0]])
call("eigenvalues", [[1.0, N], [1.0, 0.0]])
call("mat_solve", GEN, [1.0, 2.0, 3.0])
call("mat_solve", FLAT, [1.0, 2.0])
call("mat_lstsq", TALL, [1.0, 2.0, 3.0, 4.0])
call("mat_lstsq", FLAT, [1.0, 2.0])
for name in "col_means cov_matrix corr_matrix pca_variance pca_components pca_scores".split():
    call(name, ROWS)
    call(name, ROWS[:1])
call("pca_scores", ROWS, 1)
call("mahalanobis", [0.1, 0.2, 0.0], [0.0, 0.1, 0.05], COV)
call("portfolio_variance", [0.5, 0.3, 0.2], COV)
call("portfolio_variance", [0.5, 0.3], COV)
call("min_variance_weights", COV)
call("max_sharpe_weights", COV, [0.08, 0.12, 0.05])

A, B, C, D = [1.0, 2.0, 3.0], [-2.0, 0.5, 4.0], [0.0, 1.0, -1.0], [5.0, 5.0, 1.0]
call("cross_product", A, B)
call("cross_product", A, [1.0])
call("triple_product", A, B, C)
call("rotate_3d", A, B, 0.7)
call("rotate_3d", A, [0.0, 0.0, 0.0], 0.7)
for name in "to_spherical from_spherical to_cylindrical from_cylindrical".split():
    call(name, A)
    call(name, B)
call("to_spherical", [0.0, 0.0, 0.0])
call("triangle_area", A, B, C)
call("triangle_normal", A, B, C)
call("triangle_normal", A, A, C)
call("tetrahedron_volume", A, B, C, D)
call("centroid", PTS)
call("path_length", PTS)
call("plane_fit", PTS)
call("plane_fit", PTS[:2])
call("plane_distance", A, [0.0, 0.6, 0.8, 1.0])
call("line_distance", A, B, C)
call("surface_fit", PTS)
call("surface_fit", PTS[:5])
for name in "surface_z surface_gradient surface_curvature".split():
    call(name, SURF, 1.5, -0.5)
    call(name, [1.0], 1.5, -0.5)
call("interpolate_3d", PTS, 0.4, 1.3)
call("interpolate_3d", PTS, 1.0, 2.0)
call("interpolate_3d", PTS, 0.4, 1.3, 3.0)

for name in "sigmoid relu leaky_relu elu gelu swish softplus".split():
    for x in (-1.3, 0.0, 2.1):
        call(name, x)
call("leaky_relu", -2.0, 0.2)
call("elu", -2.0, 0.5)
call("dense_layer", WIDE, A, [0.5, -0.5])
call("dense_layer", WIDE, [1.0], [0.5, -0.5])
call("one_hot", 2, 4)
call("one_hot", 5, 4)
call("kmeans", ROWS, 3)
call("kmeans", ROWS, 40)
call("nearest_cluster", [1.0, 1.0], [[5.0, 5.0], [0.0, 1.5], [2.0, 9.0]])
call("holt_winters", W, 5)
call("holt_winters", W, 5, 6)
call("holt_winters", [1.0, 2.0], 5)
for name in "mse rmse mae r2_score huber_loss log_loss accuracy precision_score recall_score f1_score auc confusion_matrix".split():
    call(name, YES, SCORE)
call("huber_loss", W, V, 2.0)
call("auc", [1.0, 1.0], [0.2, 0.3])
call("mse", [1.0], [1.0, 2.0])

call("evaluate", "x^2 + sin(y) * z", [1.0, 2.0, 3.0])
call("evaluate", "-2^2 ** 0.5 + 1.5e-3 / (t - 4)", [1.0])
call("evaluate", "x + y", [1.0])
for i, g in enumerate("sin cos tan asin acos atan sinh cosh tanh exp ln log log10 sqrt abs".split()):
    call("deriv", f"{g}(0.3 + x^2 / 2)", 0.6)
    call("deriv", f"{g}(0.3 + x^2 / 2)", 0.6, 2)
    call("taylor", f"{g}(0.3 + x / 2)", 0.4, 6)
call("deriv", "x^x", 1.7)
call("deriv", "x^x", 1.7, 3)
call("deriv", "x^2.5 / (1 + x) - 3", 1.7, 4)
call("deriv", "abs(x)", 0.0)
call("deriv", "x", 1.0, 0)
call("deriv", "x*y", 1.0)
call("limit_of", "sin(x) / x", 0.0)
call("limit_of", "1 / x", 0.0)
call("limit_of", "abs(x) / x", 0.0, -1)
call("limit_of", "(1 + 1 / x)^x", "Infinity")
call("find_root", "x^3 - 2 * x - 5", 1.0, 3.0)
call("find_root", "x^2 + 1", 1.0, 3.0)
call("find_minimum", "x^2 - 3 * x + cos(5 * x)", -2.0, 4.0)
call("find_maximum", "x * exp(-x)", 0.0, 6.0)
call("find_minimum", "x", 2.0, 1.0)
call("integral_of", "exp(-x^2)", "-Infinity", "Infinity")
call("integral_of", "1 / sqrt(x)", 0.0, 1.0)
call("integral_of", "1 / x", 0.0, 1.0)
call("integral_of", "sin(x)", 3.0, 1.0)
call("integral_of", "1 / x^2", 1.0, "Infinity")
call("series_sum", "1 / x^2", 1.0, 1000.0)
call("series_sum", "x", 5.0, 1.0)
call("ode_solve", "x - y", 0.0, 1.0, 2.0)
call("ode_solve", "x - y", 0.0, 1.0, 2.0, 10)
P3 = [1.0, 0.5, 2.0]
for name in "gradient_at hessian_at laplacian".split():
    call(name, "x^2 * y + exp(y * z) - x / z", P3)
    call(name, "x^2", [])
call("directional_derivative", "x^2 * y", [1.0, 2.0], [3.0, 4.0])
FIELD = ["x*y", "y*z^2", "sin(x) + z"]
for name in "jacobian divergence curl".split():
    call(name, FIELD, P3)
    call(name, ["x*y", "x^2"], P3)
call("arc_length", ["cos(t)", "sin(t)", "t / 2"], 0.0, 3.0)
call("curvature_at", ["cos(t)", "sin(t)", "t / 2"], 1.0)
call("line_integral", FIELD, ["cos(t)", "sin(t)", "t / 2"], 0.0, 3.0)
call("double_integral", "x*y + 1", 0.0, 1.0, "0", "x")
call("triple_integral", "x*y*z", 0.0, 1.0, "0", "x", "0", "x + y")
XS, YS = [0.0, 1.0, 2.5, 4.0, 4.5], [1.0, 3.0, 2.0, 5.0, 4.0]
for name in "gradient trapezoid cumulative_trapezoid".split():
    call(name, YS, XS)
    call(name, XS, [1.0, 1.0, 2.0, 3.0, 4.0])
call("interp", 3.0, XS, YS)
call("interp", 4.5, XS, YS)
call("interp", 5.0, XS, YS)
call("polyfit", XS, YS, 2)
call("polyfit", XS, YS)
call("polyfit", XS, YS, 5)
call("polyval", [1.0, 2.0, 3.0], 1.5)
call("poly_roots", [-6.0, 11.0, -6.0, 1.0])
call("poly_roots", [1.0, 0.0, 1.0])

for x in (-0.7, 0.4, 2.2):
    for name, args in {
        "normal_pdf": [], "normal_cdf": [], "lognormal_pdf": [0.1, 0.5], "lognormal_cdf": [0.1, 0.5], "t_pdf": [4.0], "t_cdf": [4.0],
        "chi2_cdf": [3.0], "f_cdf": [3.0, 7.0], "exponential_pdf": [1.5], "exponential_cdf": [1.5], "gamma_cdf": [2.0, 1.5], "beta_cdf": [2.0, 3.0],
        "gamma_function": [], "ln_gamma": [], "erf": [],
    }.items():
        call(name, x, *args)
for q in (0.001, 0.5, 0.975, 1.0):
    call("normal_quantile", q, 1.0, 2.0)
    call("t_quantile", q, 5.0)
    call("chi2_quantile", q, 5.0)
call("normal_cdf", 1.0, 0.0, -1.0)
call("t_cdf", 1.0, 0.0)
for k in (-1.0, 0.0, 3.0, 2.5, 10.0, 12.0):
    call("binomial_cdf", k, 10, 0.3)
    call("binomial_pmf", k, 10, 0.3)
    call("poisson_pmf", k, 2.5)
    call("poisson_cdf", k, 2.5)
call("binomial_pmf", 0, 10, 0.0)
call("combinations", 50, 6)
call("combinations", 5, 6)
call("combinations", 5.5, 2)
call("permutations", 10, 3)
call("permutations", 2, 3)
call("beta_function", 2.0, 3.5)
call("bayes", 0.01, 0.95, 0.05)
call("bayes", 0.01, 1.95, 0.05)
call("mean_interval", W)
call("mean_interval", W, 0.99)
call("t_test", W, 100.0)
call("t_test", [1.0])
for name in "t_test_2 corr_test spearman kendall mann_whitney ks_test".split():
    call(name, W, V)
    call(name, [1.0, 2.0, 2.0, 5.0, N], [2.0, 2.0, 1.0, 7.0, 3.0])
    call(name, [1.0], [2.0])
call("chi2_test", [10.0, 20.0, 30.0], [15.0, 20.0, 25.0])
call("chi2_test", [10.0, 20.0], [15.0, 0.0])
call("independence_test", [[10.0, 20.0, 30.0], [6.0, 9.0, 17.0]])
call("anova", [W[:10], V[:10], W[10:20]])
call("anova", [[1.0], [2.0]])
for name in "autocorrelation ljung_box dickey_fuller".split():
    call(name, W)
    call(name, [1.0, 2.0])
call("autocorrelation", W, 3)
for kind in ("call", "put", "other"):
    call("bs_price", 100.0, 105.0, 0.5, 0.03, 0.2, kind)
    call("bs_greeks", 100.0, 105.0, 0.5, 0.03, 0.2, kind)
    call("implied_volatility", 6.5, 100.0, 105.0, 0.5, 0.03, kind)
call("implied_volatility", 200.0, 100.0, 105.0, 0.5, 0.03, "call")

for name in "tokens keywords stems ngrams word_count sentence_count lexical_diversity flesch_reading_ease flesch_kincaid_grade sentiment_score sentiment_label sentiment_words".split():
    call(name, NEWS)
    call(name, BAD)
    call(name, "")
call("ngrams", NEWS, 3)
for name in "jaccard_similarity text_cosine edit_similarity jaro_winkler".split():
    call(name, NEWS, BAD)
    call(name, "MARTHA", "MARHTA")
    call(name, "Microsoft Corp", "Microsoft Corporation")
    call(name, "abc", "xyz")
    call(name, "", "")

# functions of a column in SQL
DAY = 86400
TIMES = [1767225600 + 3600 * h for h in (0, 1, 2, 4, 5, 9, 10, 11, 20, 21, 30)]
AGG = {n: 0 for n in "describe skewness excess_kurtosis jarque_bera iqr median_abs_dev coef_variation std_error geometric_mean harmonic_mean gini zero_share missing_share is_constant mode spread".split()}
AGG |= {"trimmed_mean": 0.2, "winsorized_mean": 0.2, "histogram_entropy": 5, "outlier_count": 0.5}
TAGG = {"integral": 3600, "time_weighted_avg": 0, "selector_first": 0, "selector_last": 0, "selector_min": 0, "selector_max": 0}
WIN = {"difference": 0, "non_negative_difference": 0, "cumulative_sum": 0, "increase": 0, "moving_average": 3, "state_count": 0, "locf": 0}
TWIN = {"derivative": 3600, "non_negative_derivative": 3600, "state_duration": 60, "interpolate": 0}
PARAM = {"trimmed_mean": "share", "winsorized_mean": "share", "histogram_entropy": "bins", "outlier_count": "k", "moving_average": "n"}


def sql(v):
    if v is None:
        return "NULL"
    if isinstance(v, str):
        return "CAST('" + v + "' AS DOUBLE)" if "Infinity" in v else "'" + v.replace("'", "''") + "'"
    if isinstance(v, (list, tuple)):
        return "[" + ", ".join(map(sql, v)) + "]" if v else "CAST([] AS DOUBLE[])"
    return repr(float(v))


def query(massive, text):
    with tempfile.TemporaryDirectory() as lake:
        r = subprocess.run([massive, "--data-dir", lake, "query", "-f", "json", "-l", "0", text], capture_output=True, text=True, timeout=100)
    if r.returncode:
        raise RuntimeError(r.stderr[:600])
    return [json.loads(line) for line in r.stdout.splitlines() if line]


def scalars(massive, part):
    """Results of (number, name, args), without the calls that fail."""
    try:
        text = ", ".join(f"{n}({', '.join(map(sql, a))}) AS c{i}" for i, n, a in part)
        row = query(massive, "SELECT " + text)[0]
        return {i: row.get(f"c{i}") for i, _, _ in part}
    except RuntimeError as e:
        if len(part) == 1:
            print("failed:", part[0][1:], str(e)[:200])
            return {}
        half = len(part) // 2
        return scalars(massive, part[:half]) | scalars(massive, part[half:])


def main(massive):
    names = {}
    listing = subprocess.run([massive, "functions"], capture_output=True, text=True).stdout
    for line in listing.splitlines():
        if line.startswith("  ") and line[2] != " " and "(" in line:
            name, rest = line.strip().split("(", 1)
            names[name] = [p.split("=")[0].split("[")[0].split(" ")[0] for p in rest.split(")")[0].split(", ")]
    out = []
    results = scalars(massive, [(i, n, a) for i, (n, a) in enumerate(calls)])
    for i, (n, a) in enumerate(calls):
        if i in results:
            out.append({"name": n, "args": dict(zip(names[n], a)), "want": results[i]})
    for x in (GAP, W[:11], [2.0] * 11, [N] * 11):
        values = ", ".join(f"({i}, CAST({sql(v)} AS DOUBLE), to_timestamp({t}))" for i, (v, t) in enumerate(zip(x, TIMES)))
        src = f"FROM (VALUES {values}) s(i, x, t)"
        todo = [(n, p, "x" + (", t" if n in TAGG or n in TWIN else "") + (f", {p}" if p else "")) for d in (AGG, TAGG, WIN, TWIN) for n, p in d.items()]
        todo.append(("elapsed", 60, "t, 60"))
        one = [(n, p, s) for n, p, s in todo if n in AGG or n in TAGG]
        many = [(n, p, s) for n, p, s in todo if (n, p, s) not in one]
        r1 = query(massive, "SELECT " + ", ".join(f"{n}({s}) AS {n}" for n, _, s in one) + " " + src)[0]
        r2 = query(massive, "SELECT " + ", ".join(f"{n}({s}) OVER (ORDER BY i) AS {n}" for n, _, s in many) + " " + src + " ORDER BY i")
        for n, p, s in todo:
            args = {} if n == "elapsed" else {"x": x}
            if ", t" in s or n == "elapsed":
                args["time"] = TIMES
            if p:
                args[PARAM.get(n, "unit")] = p
            out.append({"name": n, "args": args, "want": r1.get(n) if n in AGG or n in TAGG else [r.get(n) for r in r2]})
    with open("reference.json", "w") as f:
        f.write("[\n" + ",\n".join(json.dumps(c) for c in out) + "\n]\n")
    print(len(out), "calls,", len({c["name"] for c in out}), "functions; missing:", sorted(set(names) - {c["name"] for c in out}))


main(sys.argv[1])
