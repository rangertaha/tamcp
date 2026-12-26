package lake

import (
	"cmp"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/duckdb/duckdb-go/v2"
	"github.com/rangertaha/tamcp/internal/tools/indicators/talib"
)

// Indicators in SQL look like window functions:
//
//	rsi(close, 14) OVER (PARTITION BY ticker ORDER BY date)
//
// DuckDB can't add window functions, and calling a function for every row of
// a window would be slow. So a SELECT with indicators is rewritten:
//
//	WITH b AS (the same SELECT, with the arguments and a row number),
//	     w AS (the indicator of whole arrays, one call per partition)
//	SELECT the original expressions FROM b JOIN w USING (the row number)
//
// The query is changed as the JSON tree of DuckDB, not as text.

// indicatorUDF runs an indicator on arrays, the name is not for users.
const indicatorUDF = "tamcp_indicator"

type udf struct{ calls sync.Map }

func (u *udf) Config() duckdb.ScalarFuncConfig {
	text, _ := duckdb.NewTypeInfo(duckdb.TYPE_VARCHAR)
	number, _ := duckdb.NewTypeInfo(duckdb.TYPE_DOUBLE)
	array, _ := duckdb.NewListInfo(number)
	arrays, _ := duckdb.NewListInfo(array)
	return duckdb.ScalarFuncConfig{InputTypeInfos: []duckdb.TypeInfo{text, arrays}, ResultTypeInfo: arrays}
}

func (u *udf) Executor() duckdb.ScalarFuncExecutor {
	return duckdb.ScalarFuncExecutor{RowExecutor: u.run}
}

func inputName(i int) string { return fmt.Sprintf("tamcp_a%d", i) }

func (u *udf) run(v []driver.Value) (any, error) {
	spec, _ := v[0].(string)
	in, _ := v[1].([]any)
	cols, names := map[string][]float64{}, make([]string, len(in))
	for i, a := range in {
		list, _ := a.([]any)
		x := make([]float64, len(list))
		for k, y := range list {
			f, ok := y.(float64)
			if !ok {
				f = math.NaN()
			}
			x[k] = f
		}
		names[i] = inputName(i)
		cols[names[i]] = x
	}
	known, ok := u.calls.Load(spec)
	if !ok {
		c, err := parseCall(spec, names)
		if err != nil {
			return nil, err
		}
		known, _ = u.calls.LoadOrStore(spec, c)
	}
	s, err := known.(*call).run(func(name string) []float64 { return cols[name] })
	if err != nil {
		// too few rows is an error for some indicators, here it is no value
		return []any{}, nil
	}
	out := make([]any, len(s))
	for i := range s {
		list := make([]any, len(s[i].values))
		for k, x := range s[i].values {
			if !math.IsNaN(x) && !math.IsInf(x, 0) {
				list[k] = x
			}
		}
		out[i] = list
	}
	return out, nil
}

// addIndicators registers the function, and returns the functions DuckDB has
// with their type.
func addIndicators(ctx context.Context, db *sql.DB) (map[string]string, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	rows, err := conn.QueryContext(ctx, "SELECT DISTINCT lower(function_name), function_type FROM duckdb_functions() ORDER BY ALL DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[string]string{}
	for rows.Next() {
		var name, kind string
		if err := rows.Scan(&name, &kind); err != nil {
			return nil, err
		}
		known[name] = kind // aggregate is the last one
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return known, duckdb.RegisterScalarUDF(conn, indicatorUDF, &udf{})
}

type tree = map[string]any

func parseTree(ctx context.Context, db *sql.DB, q string) (tree, error) {
	var s string
	if err := db.QueryRowContext(ctx, "SELECT json_serialize_sql("+quote(q)+")::VARCHAR").Scan(&s); err != nil {
		return nil, err
	}
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	var t tree
	return t, d.Decode(&t)
}

func treeText(ctx context.Context, db *sql.DB, t tree) (string, error) {
	b, err := json.Marshal(t)
	if err != nil {
		return "", err
	}
	var s string
	err = db.QueryRowContext(ctx, "SELECT json_deserialize_sql("+quote(string(b))+"::JSON)").Scan(&s)
	return strings.TrimRight(s, "; \n"), err
}

func copyTree[T any](v T) T {
	var c func(any) any
	c = func(v any) any {
		switch x := v.(type) {
		case tree:
			out := make(tree, len(x))
			for k, y := range x {
				out[k] = c(y)
			}
			return out
		case []any:
			out := make([]any, len(x))
			for i, y := range x {
				out[i] = c(y)
			}
			return out
		}
		return v
	}
	return c(v).(T)
}

func str(t tree, key string) string { s, _ := t[key].(string); return s }
func list(t tree, key string) []any { l, _ := t[key].([]any); return l }

func isClass(v any, class string) bool {
	t, ok := v.(tree)
	return ok && str(t, "class") == class
}

// children calls f for the values in a tree, in the same order every time.
func children(v any, f func(any)) {
	switch x := v.(type) {
	case tree:
		for _, k := range sortedKeys(x) {
			f(x[k])
		}
	case []any:
		for _, y := range x {
			f(y)
		}
	}
}

// has looks for an expression, but not in subqueries.
func has(v any, f func(tree) bool) bool {
	if t, ok := v.(tree); ok {
		if isClass(t, "SUBQUERY") {
			return false
		}
		if f(t) {
			return true
		}
	}
	found := false
	children(v, func(c any) { found = found || has(c, f) })
	return found
}

func ref(names ...string) tree {
	path := make([]any, len(names))
	for i, n := range names {
		path[i] = n
	}
	return tree{"class": "COLUMN_REF", "type": "COLUMN_REF", "alias": "", "column_names": path}
}

// refName is the name of a column without a table, in lower case.
func refName(v any) string {
	if t, ok := v.(tree); ok && isClass(t, "COLUMN_REF") {
		if n := list(t, "column_names"); len(n) == 1 {
			s, _ := n[0].(string)
			return strings.ToLower(s)
		}
	}
	return ""
}

// rewriter changes one query.
type rewriter struct {
	ctx   context.Context
	db    *sql.DB
	known map[string]string // functions of DuckDB
	n     int               // for unique names
}

// indicator is the name of the indicator an expression calls. Functions of
// DuckDB come first, ta_stddev is always the indicator.
func (r *rewriter) indicator(t tree) string {
	if c := str(t, "class"); c != "WINDOW" && c != "FUNCTION" || c == "WINDOW" && str(t, "type") != "WINDOW_AGGREGATE" {
		return ""
	}
	name := strings.ToLower(str(t, "function_name"))
	if r.known[name] != "" {
		return ""
	}
	if n, ok := strings.CutPrefix(name, "ta_"); ok && talib.Lookup(n) != nil {
		return n
	}
	if talib.Lookup(name) != nil {
		return name
	}
	return ""
}

func (r *rewriter) isIndicator(t tree) bool { return r.indicator(t) != "" }

// text is the SQL of an expression.
func (r *rewriter) text(v tree) (string, error) {
	t, err := parseTree(r.ctx, r.db, "SELECT 1")
	if err != nil {
		return "", err
	}
	v = copyTree(v)
	v["alias"] = ""
	node(t)["select_list"] = []any{v}
	s, err := treeText(r.ctx, r.db, t)
	return strings.TrimPrefix(s, "SELECT "), err
}

// node is the first query of a statement.
func node(t tree) tree {
	return list(t, "statements")[0].(tree)["node"].(tree)
}

// rewrite returns a query without indicators.
func (r *rewriter) rewrite(q string) (string, error) {
	t, err := parseTree(r.ctx, r.db, q)
	if err != nil {
		return "", clean(err)
	}
	found := false
	var look func(any)
	look = func(v any) {
		if x, ok := v.(tree); ok && r.isIndicator(x) {
			found = true
		}
		children(v, look)
	}
	if look(t); !found {
		return q, nil
	}
	if err := r.all(node(t), nil, true); err != nil {
		return "", err
	}
	return treeText(r.ctx, r.db, t)
}

// all rewrites the queries in a tree, the inner ones first. Scope has the
// common table expressions that can be used there.
func (r *rewriter) all(v any, scope []any, top bool) error {
	t, isTree := v.(tree)
	if isTree {
		if m, ok := t["cte_map"].(tree); ok {
			scope = slices.Clone(scope)
			for _, e := range list(m, "map") {
				if err := r.all(e, scope, false); err != nil {
					return err
				}
				scope = append(scope, e)
			}
		}
	}
	var err error
	switch x := v.(type) {
	case tree:
		for _, k := range sortedKeys(x) {
			if k != "cte_map" && err == nil {
				err = r.all(x[k], scope, false)
			}
		}
	case []any:
		for _, y := range x {
			if err == nil {
				err = r.all(y, scope, false)
			}
		}
	}
	if err != nil || !isTree || str(t, "type") != "SELECT_NODE" {
		return err
	}
	return r.query(t, scope, top)
}

// window is one PARTITION BY and ORDER BY with its indicators.
type window struct {
	name       string
	partitions []string // hidden columns
	orders     []string
	calls      []string // SQL of the arrays, one per indicator
	columns    []string // of the result
}

// selection is a SELECT that is rewritten.
type selection struct {
	*rewriter
	base    string
	source  map[string]bool // columns of FROM, nil when they are unknown
	aliases map[string]tree
	hidden  []any             // expressions of the inner query
	names   map[string]string // SQL -> hidden column
	windows map[string]*window
	order   []*window
	done    map[string]tree // SQL of an indicator -> its value
}

func (r *rewriter) unique(s string) string {
	r.n++
	return fmt.Sprintf("tamcp_%s%d", s, r.n)
}

func (r *rewriter) query(n tree, scope []any, top bool) error {
	for _, k := range []string{"where_clause", "having", "group_expressions", "from_table"} {
		if has(n[k], func(t tree) bool { return str(t, "type") != "SELECT_NODE" && r.isIndicator(t) }) && k != "from_table" {
			return errors.New("an indicator can't be in WHERE, GROUP BY or HAVING. Use QUALIFY rsi(close, 14) OVER (...) < 30, or a subquery")
		}
	}
	items := list(n, "select_list")
	if !has(items, r.isIndicator) && !has(n["qualify"], r.isIndicator) && !has(n["modifiers"], r.isIndicator) {
		return nil
	}
	s := &selection{rewriter: r, base: r.unique("b"), aliases: map[string]tree{}, names: map[string]string{}, windows: map[string]*window{}, done: map[string]tree{}}
	s.source = r.columns(n, scope)
	for _, i := range items {
		if a := strings.ToLower(str(i.(tree), "alias")); a != "" && !s.source[a] && s.aliases[a] == nil {
			s.aliases[a] = i.(tree)
		}
	}

	// the select list
	isStar := func(v any) bool { return has(v, func(t tree) bool { return str(t, "class") == "STAR" }) }
	var stars, outer []any
	outputs, byText := map[string]bool{}, map[string]string{}
	last := -1
	for i, v := range items {
		item := v.(tree)
		if isStar(item) {
			if last >= 0 && last != i-1 {
				return errors.New("with an indicator, the columns with * have to be next to each other")
			}
			if has(item, r.isIndicator) {
				return errors.New("an indicator can't be used together with * or COLUMNS in one expression")
			}
			if last < 0 {
				outer = append(outer, nil)
			}
			last = i
			stars = append(stars, item)
			continue
		}
		name := str(item, "alias")
		e := s.inline(item, nil).(tree)
		text, err := r.text(e)
		if err != nil {
			return err
		}
		if path := list(item, "column_names"); name == "" && len(path) > 0 {
			name, _ = path[len(path)-1].(string)
		}
		if name == "" {
			if name = text; r.isIndicator(e) {
				name, _, _ = strings.Cut(strings.ReplaceAll(text, `"`, ""), " OVER (")
			}
		}
		x, err := s.outer(e)
		if err != nil {
			return err
		}
		x["alias"] = name
		outer = append(outer, x)
		outputs[strings.ToLower(name)] = true
		byText[text] = name
	}
	var qualify any
	if q, ok := n["qualify"].(tree); ok {
		x, err := s.outer(s.inline(q, nil).(tree))
		if err != nil {
			return err
		}
		qualify = x
	}
	sorted := false
	modifiers := copyTree(list(n, "modifiers"))
	for _, m := range modifiers {
		m := m.(tree)
		change := func(at tree, key string) error {
			e, ok := at[key].(tree)
			if !ok || isClass(e, "CONSTANT") || outputs[refName(e)] || isStar(e) {
				return nil
			}
			e = s.inline(e, nil).(tree)
			text, err := r.text(e)
			if err != nil {
				return err
			}
			if name, ok := byText[text]; ok {
				at[key] = ref(name)
				return nil
			}
			at[key], err = s.outer(e)
			return err
		}
		switch str(m, "type") {
		case "ORDER_MODIFIER":
			sorted = true
			for _, o := range list(m, "orders") {
				if err := change(o.(tree), "expression"); err != nil {
					return err
				}
			}
		case "DISTINCT_MODIFIER":
			sorted = true // there is no order to keep
			on := list(m, "distinct_on_targets")
			for i := range on {
				at := tree{"e": on[i]}
				if err := change(at, "e"); err != nil {
					return err
				}
				on[i] = at["e"]
			}
		}
	}

	// the inner query
	inner := copyTree(n)
	for _, k := range []string{"where_clause", "having", "group_expressions"} {
		if k == "group_expressions" {
			for i, g := range list(inner, k) {
				var at int
				if isClass(g, "CONSTANT") {
					lit, _ := g.(tree)["literal"].(tree)
					if _, err := fmt.Sscan(str(lit, "text"), &at); err == nil && at >= 1 && at <= len(items) && !isStar(items[at-1]) {
						x := copyTree(items[at-1].(tree))
						x["alias"] = ""
						list(inner, k)[i] = x
					}
				}
			}
		}
		inner[k] = s.inline(inner[k], nil)
	}
	id := r.unique("row")
	inner["qualify"], inner["modifiers"] = nil, []any{}
	inner["select_list"] = append(slices.Clone(stars), s.hidden...)
	if len(inner["select_list"].([]any)) == 0 {
		one, err := parseTree(r.ctx, r.db, "SELECT 1 AS "+r.unique("one"))
		if err != nil {
			return err
		}
		inner["select_list"] = node(one)["select_list"]
	}
	wrap, err := parseTree(r.ctx, r.db, "SELECT 1")
	if err != nil {
		return err
	}
	list(wrap, "statements")[0].(tree)["node"] = inner
	body, err := treeText(r.ctx, r.db, wrap)
	if err != nil {
		return err
	}

	q := fmt.Sprintf("WITH %s AS MATERIALIZED (SELECT *, row_number() OVER () AS %s FROM (%s))", s.base, id, body)
	from := s.base
	for _, w := range s.order {
		by := strings.Join(append(slices.Clone(w.orders), id), ", ")
		sel, arrays := []string{"unnest(ids) AS " + id}, []string{fmt.Sprintf("list(%s ORDER BY %s) AS ids", id, by)}
		for i, c := range w.calls {
			arrays = append(arrays, fmt.Sprintf("%s AS c%d", strings.ReplaceAll(c, "\x00", " ORDER BY "+by), i))
		}
		sel = append(sel, w.columns...)
		group := ""
		if len(w.partitions) > 0 {
			group = " GROUP BY " + strings.Join(w.partitions, ", ")
		}
		q += fmt.Sprintf(", %s AS (SELECT %s FROM (SELECT %s FROM %s%s))", w.name, strings.Join(sel, ", "), strings.Join(arrays, ", "), s.base, group)
		from += fmt.Sprintf(" JOIN %s USING (%s)", w.name, id)
	}
	star := s.base + ".*"
	exclude := []string{id}
	for _, h := range s.hidden {
		exclude = append(exclude, str(h.(tree), "alias"))
	}
	star += " EXCLUDE (" + strings.Join(exclude, ", ") + ")"
	if len(stars) == 0 {
		star = "1"
	}
	q += " SELECT " + star + " FROM " + from
	if top && !sorted && len(s.order) > 0 {
		// like a window function of DuckDB
		w := s.order[0]
		q += " ORDER BY " + strings.Join(append(append(slices.Clone(w.partitions), w.orders...), id), ", ")
	}
	t, err := parseTree(r.ctx, r.db, q)
	if err != nil {
		return err
	}
	if msg := str(t, "error_message"); msg != "" {
		return errors.New(msg)
	}
	out := node(t)
	for i := range outer {
		if outer[i] == nil {
			outer[i] = list(out, "select_list")[0]
		}
	}
	out["select_list"], out["where_clause"] = outer, qualify
	out["modifiers"] = append(list(out, "modifiers"), modifiers...)
	clear(n)
	for k, v := range out {
		n[k] = v
	}
	return nil
}

// columns lists what FROM has, or nil when that isn't known.
func (r *rewriter) columns(n tree, scope []any) map[string]bool {
	t, err := parseTree(r.ctx, r.db, "SELECT * FROM x")
	if err != nil {
		return nil
	}
	node(t)["from_table"] = n["from_table"]
	node(t)["cte_map"] = tree{"map": scope}
	q, err := treeText(r.ctx, r.db, copyTree(t))
	if err != nil {
		return nil
	}
	cols, err := describe(r.ctx, r.db, q)
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for _, c := range cols {
		out[strings.ToLower(c.Name)] = true
	}
	return out
}

// inline replaces the names given with AS by their expression. The inner query
// doesn't have these names.
func (s *selection) inline(v any, active []string) any {
	switch x := v.(type) {
	case tree:
		if isClass(x, "SUBQUERY") || isClass(x, "LAMBDA") {
			return copyTree(x)
		}
		if name := refName(x); name != "" && s.aliases[name] != nil && !slices.Contains(active, name) {
			e := s.inline(s.aliases[name], append(slices.Clone(active), name)).(tree)
			e["alias"] = str(x, "alias")
			return e
		}
		out := make(tree, len(x))
		for k, y := range x {
			out[k] = s.inline(y, active)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, y := range x {
			out[i] = s.inline(y, active)
		}
		return out
	}
	return v
}

// hide adds an expression to the inner query and returns its column.
func (s *selection) hide(e tree) (string, error) {
	text, err := s.text(e)
	if err != nil {
		return "", err
	}
	if s.names[text] == "" {
		e = copyTree(e)
		s.names[text] = s.unique("c")
		e["alias"] = s.names[text]
		s.hidden = append(s.hidden, e)
	}
	return s.names[text], nil
}

// outer changes an expression so that it uses the columns of the inner query.
func (s *selection) outer(e tree) (tree, error) {
	v, err := s.change(e)
	if err != nil {
		return nil, err
	}
	return copyTree(v.(tree)), nil
}

func (s *selection) change(v any) (any, error) {
	switch x := v.(type) {
	case tree:
		if x["class"] != nil {
			if s.isIndicator(x) {
				return s.call(x)
			}
			if !has(x, s.isIndicator) {
				if isClass(x, "CONSTANT") {
					return x, nil
				}
				name, err := s.hide(x)
				return ref(s.base, name), err
			}
			if isClass(x, "WINDOW") || isClass(x, "FUNCTION") && s.known[strings.ToLower(str(x, "function_name"))] == "aggregate" {
				return nil, fmt.Errorf("%s can't read an indicator directly, compute the indicator in a subquery first", str(x, "function_name"))
			}
		}
		out := make(tree, len(x))
		for k, y := range x {
			var err error
			if out[k], err = s.change(y); err != nil {
				return nil, err
			}
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, y := range x {
			var err error
			if out[i], err = s.change(y); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return v, nil
}

// constant is the text of a number or a word, and false for anything else.
func constant(v tree) (string, bool) {
	switch str(v, "class") {
	case "CONSTANT":
		l, _ := v["literal"].(tree)
		return str(l, "text"), l != nil && str(l, "text") != ""
	case "FUNCTION":
		if args := list(v, "arguments"); str(v, "function_name") == "-" && len(args) == 1 {
			if a, ok := args[0].(tree)["expression"].(tree); ok {
				s, ok := constant(a)
				return "-" + s, ok
			}
		}
	}
	return "", false
}

// call plans an indicator and returns the expression of its value.
func (s *selection) call(x tree) (tree, error) {
	name := s.indicator(x)
	entry := talib.Lookup(name)
	shown := strings.ToLower(str(x, "function_name"))
	over := " OVER (PARTITION BY ticker ORDER BY date)"
	if !isClass(x, "WINDOW") {
		return nil, fmt.Errorf("%s is an indicator, it needs OVER like %s(close)%s", shown, shown, over)
	}
	if len(list(x, "orders")) == 0 {
		return nil, fmt.Errorf("%s needs an ORDER BY, like%s", shown, over)
	}
	if start, end := str(x, "start"), str(x, "end"); start != "UNBOUNDED_PRECEDING" || !strings.HasPrefix(end, "CURRENT_ROW") || str(x, "exclude_clause") != "NO_OTHER" {
		return nil, fmt.Errorf("%s reads all rows up to the current one, leave out ROWS and RANGE", shown)
	}
	if x["filter_expr"] != nil || x["distinct"] == true || x["ignore_nulls"] == true || len(list(x, "arg_orders")) > 0 {
		return nil, fmt.Errorf("%s doesn't take FILTER, DISTINCT, ORDER BY or IGNORE NULLS in its arguments", shown)
	}
	if has(tree{"a": x["arguments"], "p": x["partitions"], "o": x["orders"]}, s.isIndicator) {
		return nil, fmt.Errorf("%s can't read another indicator directly, compute the inner one in a subquery first", shown)
	}

	// the arguments, with a made up name for each array
	var names, args []string
	input := map[string]tree{}
	for _, a := range list(x, "arguments") {
		a := a.(tree)
		e, key := a["expression"].(tree), str(a, "name")
		if str(e, "type") == "COMPARE_EQUAL" && key == "" {
			if left := refName(e["left"]); left != "" && entry.Param(left) != nil {
				key, e = left, e["right"].(tree)
			}
		}
		text, isConst := constant(e)
		if p := entry.Param(key); key != "" && p == nil || p != nil && p.Type != "number[]" && !isConst {
			return nil, fmt.Errorf("%s has no argument %q that takes this, see %s in the tool indicator", shown, key, `{"name": "help:`+name+`"}`)
		}
		if isConst {
			if strings.ContainsAny(text, "(),=") {
				return nil, fmt.Errorf("%s doesn't take %q", shown, text)
			}
		} else {
			text = inputName(len(names))
			names, input[text] = append(names, text), e
		}
		if key != "" {
			text = key + "=" + text
		}
		args = append(args, text)
	}
	columns := slices.Clone(names)
	for _, c := range []string{"open", "high", "low", "close", "volume"} {
		if s.source == nil || s.source[c] {
			columns = append(columns, c)
		}
	}
	c, err := parseCall(name+"("+strings.Join(args, ", ")+")", columns)
	if err != nil {
		msg := err.Error()
		for i := len(names) - 1; i >= 0; i-- {
			text, _ := s.text(input[names[i]])
			msg = strings.ReplaceAll(msg, names[i], text)
		}
		return nil, errors.New(msg)
	}

	// the same window is only made once
	w := &window{}
	for _, p := range list(x, "partitions") {
		h, err := s.hide(p.(tree))
		if err != nil {
			return nil, err
		}
		w.partitions = append(w.partitions, h)
	}
	for _, o := range list(x, "orders") {
		o := o.(tree)
		if str(o, "type") == "DESCENDING" {
			return nil, fmt.Errorf("%s needs its rows from old to new, use ORDER BY without DESC", shown)
		}
		h, err := s.hide(o["expression"].(tree))
		if err != nil {
			return nil, err
		}
		w.orders = append(w.orders, h)
	}
	key := strings.Join(w.partitions, ",") + "|" + strings.Join(w.orders, ",")
	if s.windows[key] == nil {
		w.name = s.unique("w")
		s.windows[key], s.order = w, append(s.order, w)
	}
	w = s.windows[key]

	// the call for the arrays: every array has its name, then the numbers
	var spec, arrays []string
	for i, p := range sortedKeys(c.inputs) {
		e := input[c.inputs[p]]
		if e == nil {
			e = ref(c.inputs[p])
		}
		h, err := s.hide(e)
		if err != nil {
			return nil, err
		}
		spec = append(spec, p+"="+inputName(i))
		arrays = append(arrays, "list("+h+"::DOUBLE\x00)")
	}
	for _, a := range args {
		key, val, named := strings.Cut(a, "=")
		if input[cmp.Or(val, key)] == nil || !named && input[key] == nil {
			spec = append(spec, a)
		}
	}
	array := fmt.Sprintf("%s(%s, [%s])", indicatorUDF, quote(name+"("+strings.Join(spec, ", ")+")"), strings.Join(arrays, ", "))
	if done := s.done[key+array]; done != nil {
		return done, nil
	}
	outputs, err := c.run(func(string) []float64 { return probe })
	if err != nil {
		return nil, err
	}
	at := len(w.calls)
	w.calls = append(w.calls, array)
	var fields []string
	for i, o := range outputs {
		col := s.unique("v")
		w.columns = append(w.columns, fmt.Sprintf("unnest(c%d[%d]) AS %s", at, i+1, col))
		if len(outputs) == 1 {
			s.done[key+array] = ref(w.name, col)
			return s.done[key+array], nil
		}
		fields = append(fields, fmt.Sprintf("%s := %s.%s", ident(o.name[strings.LastIndex(o.name, ".")+1:]), w.name, col))
	}
	t, err := parseTree(s.ctx, s.db, "SELECT struct_pack("+strings.Join(fields, ", ")+")")
	if err != nil {
		return nil, err
	}
	s.done[key+array] = list(node(t), "select_list")[0].(tree)
	return s.done[key+array], nil
}
