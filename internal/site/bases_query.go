package site

// Bases querying: filter evaluation, property values, sorting and limiting.

import (
	"sort"
	"strings"
	"time"

	"github.com/yychi/quartz-go/internal/ofm"
)

// ---- filters ----

// evalBaseFilters evaluates a YAML filter value: a boolean expression string,
// a bool, a list (implicit AND) or a map with and/or/not keys. Unknown map keys
// and unsupported value types fail closed.
func evalBaseFilters(f any, ctx *baseCtx) bool {
	switch x := f.(type) {
	case nil:
		return true
	case string:
		if strings.TrimSpace(x) == "" {
			return true
		}
		v, err := evalBaseExpr(x, ctx)
		if err != nil {
			return false
		}
		return baseTruthy(v)
	case bool:
		return x
	case []any:
		return baseFilterAll(x, ctx)
	case map[string]any:
		return baseFilterMap(x, ctx)
	}
	return false
}

func baseFilterAll(list []any, ctx *baseCtx) bool {
	for _, e := range list {
		if !evalBaseFilters(e, ctx) {
			return false
		}
	}
	return true
}

func baseFilterAny(list []any, ctx *baseCtx) bool {
	for _, e := range list {
		if evalBaseFilters(e, ctx) {
			return true
		}
	}
	return false
}

// baseFilterListOrSingle applies list to a list value and evaluates any other
// value as a single filter.
func baseFilterListOrSingle(v any, ctx *baseCtx, list func([]any, *baseCtx) bool) bool {
	if items, isList := v.([]any); isList {
		return list(items, ctx)
	}
	return evalBaseFilters(v, ctx)
}

// baseFilterMap combines every key with implicit AND. "not" on a list means
// "none of the items match", not "the AND of the items is false".
func baseFilterMap(m map[string]any, ctx *baseCtx) bool {
	for k, v := range m {
		var ok bool
		switch strings.ToLower(k) {
		case "and":
			ok = baseFilterListOrSingle(v, ctx, baseFilterAll)
		case "or":
			ok = baseFilterListOrSingle(v, ctx, baseFilterAny)
		case "not":
			ok = !baseFilterListOrSingle(v, ctx, baseFilterAny)
		default:
			// unknown key: fail closed
			return false
		}
		if !ok {
			return false
		}
	}
	return true
}

// ---- columns and rows ----

// columnValue returns the raw value shown/evaluated for a column key. It
// mirrors evalIdent except that the built-in file.link column resolves to the
// file's base name even though expressions do not treat file.link as an
// identifier.
func (c *baseCtx) columnValue(key string) any {
	if key == "file.link" {
		return baseNameNoExt(c.doc)
	}
	v, _ := c.evalIdent(key)
	return v
}

// baseRows filters Published rows by the base and view filters, sorts them by
// the view's sort keys (stable), and applies the view limit.
func (s *Site) baseRows(rows []*ofm.Doc, bd *baseDef, view baseView) []*ofm.Doc {
	ctxFor := func(d *ofm.Doc) *baseCtx {
		return &baseCtx{s: s, formulas: bd.Formulas, doc: d}
	}
	var out []*ofm.Doc
	for _, d := range rows {
		c := ctxFor(d)
		if !evalBaseFilters(bd.Filters, c) {
			continue
		}
		if !evalBaseFilters(view.Filters, c) {
			continue
		}
		out = append(out, d)
	}
	if len(view.Sort) > 0 {
		sort.SliceStable(out, func(i, j int) bool {
			return baseRowLess(ctxFor(out[i]), ctxFor(out[j]), view.Sort)
		})
	}
	if view.Limit > 0 && len(out) > view.Limit {
		out = out[:view.Limit]
	}
	return out
}

// baseRowLess reports whether a sorts before b using the view's sort keys.
func baseRowLess(a, b *baseCtx, keys []baseSort) bool {
	for _, sk := range keys {
		c := baseSortCompare(a.columnValue(sk.Property), b.columnValue(sk.Property))
		if c == 0 {
			continue
		}
		if sk.Direction == "DESC" {
			return c > 0
		}
		return c < 0
	}
	return false
}

// baseSortCompare orders two column values: nil first, numbers numerically,
// times chronologically, everything else case-insensitively as text.
func baseSortCompare(a, b any) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}
	if fa, okA := baseToFloat(a); okA {
		if fb, okB := baseToFloat(b); okB {
			return cmpFloat(fa, fb)
		}
	}
	if ta, okA := a.(time.Time); okA {
		if tb, okB := b.(time.Time); okB {
			return cmpFloat(float64(ta.UnixNano()), float64(tb.UnixNano()))
		}
	}
	return strings.Compare(strings.ToLower(baseToString(a)), strings.ToLower(baseToString(b)))
}

func cmpFloat(a, b float64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}
