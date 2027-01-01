package site

// Bases expressions, part 4: value coercion, truthiness and comparison. These
// helpers also serve filter evaluation and sorting, so they live outside the
// parser.

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// baseToString renders a value the way Bases displays it: numbers without a
// trailing ".0", dates as YYYY-MM-DD (zero time as empty), and string/array
// values joined with ", ".
func baseToString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case []string:
		return strings.Join(x, ", ")
	case []any:
		parts := make([]string, 0, len(x))
		for _, e := range x {
			parts = append(parts, baseToString(e))
		}
		return strings.Join(parts, ", ")
	case time.Time:
		if x.IsZero() {
			return ""
		}
		return x.Format("2006-01-02")
	case float64:
		if x == math.Trunc(x) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func baseToFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

func baseTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	case int:
		return x != 0
	case int64:
		return x != 0
	case []string:
		return len(x) > 0
	case []any:
		return len(x) > 0
	case time.Time:
		return !x.IsZero()
	}
	return true
}

func baseCompare(a, b any, op string) bool {
	if op == "==" || op == "!=" {
		eq := baseEqual(a, b)
		if op == "==" {
			return eq
		}
		return !eq
	}
	if fa, okA := baseToFloat(a); okA {
		if fb, okB := baseToFloat(b); okB {
			return baseCmpOrder(fa, fb, op)
		}
	}
	if ta, okA := a.(time.Time); okA {
		if tb, okB := b.(time.Time); okB {
			return baseCmpOrder(float64(ta.UnixNano()), float64(tb.UnixNano()), op)
		}
	}
	return baseCmpOrder(baseToString(a), baseToString(b), op)
}

func baseEqual(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if fa, okA := baseToFloat(a); okA {
		if fb, okB := baseToFloat(b); okB {
			return fa == fb
		}
	}
	return baseToString(a) == baseToString(b)
}

// baseCmpOrder applies a strict ordering operator to two values that are
// already known to share the same comparable type; any other combination (or
// operator) is false.
func baseCmpOrder(a, b any, op string) bool {
	switch x := a.(type) {
	case float64:
		return baseOrderedCompare(x, b.(float64), op)
	case string:
		return baseOrderedCompare(x, b.(string), op)
	}
	return false
}

func baseOrderedCompare[T float64 | string](a, b T, op string) bool {
	switch op {
	case "<":
		return a < b
	case ">":
		return a > b
	case "<=":
		return a <= b
	case ">=":
		return a >= b
	}
	return false
}
