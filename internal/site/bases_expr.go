package site

// Bases expression evaluation: tokenizer, recursive-descent parser, context
// (file/note/formula property lookup) and value coercion helpers.

import (
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/yychi/quartz-go/internal/ofm"
)

// ---- context / values ----

// baseCtx is the evaluation context for one document. Formulas may reference
// other formulas; depth guards against cycles.
type baseCtx struct {
	s        *Site
	ep       *ExtraPage
	formulas map[string]string
	doc      *ofm.Doc
	depth    int
}

func baseNameNoExt(doc *ofm.Doc) string {
	base := path.Base(doc.RelPath)
	return strings.TrimSuffix(base, path.Ext(base))
}

func baseFolder(doc *ofm.Doc) string {
	dir := path.Dir(doc.RelPath)
	if dir == "." || dir == "/" {
		return ""
	}
	return strings.TrimPrefix(dir, "/")
}

func baseProp(doc *ofm.Doc, key string) (any, bool) {
	if doc.FrontMatter == nil {
		return nil, false
	}
	if v, ok := doc.FrontMatter[key]; ok {
		return v, true
	}
	for k, v := range doc.FrontMatter {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	return nil, false
}

func (c *baseCtx) evalIdent(name string) (any, error) {
	switch name {
	case "file.name", "file.basename":
		return baseNameNoExt(c.doc), nil
	case "file.path":
		return c.doc.RelPath, nil
	case "file.folder":
		return baseFolder(c.doc), nil
	case "file.ext":
		return strings.TrimPrefix(path.Ext(c.doc.RelPath), "."), nil
	case "file.size":
		return c.s.FileSizes[c.doc.RelPath], nil
	case "file.mtime", "file.ctime", "file.ctime.day", "file.mtime.day":
		if t, ok := c.s.FileTimes[c.doc.RelPath]; ok {
			return t, nil
		}
		return time.Time{}, nil
	case "file.tags":
		return c.doc.Tags, nil
	case "file":
		return c.doc.RelPath, nil
	}
	switch {
	case strings.HasPrefix(name, "file."):
		return nil, nil
	case strings.HasPrefix(name, "formula."):
		return c.evalFormula(strings.TrimPrefix(name, "formula."))
	case strings.HasPrefix(name, "note."):
		name = strings.TrimPrefix(name, "note.")
	}
	if v, ok := baseProp(c.doc, name); ok {
		return v, nil
	}
	return nil, nil
}

func (c *baseCtx) evalFormula(name string) (any, error) {
	expr, ok := c.formulas[name]
	if !ok || c.depth > 8 {
		return nil, nil
	}
	nested := *c
	nested.depth++
	return evalBaseExpr(expr, &nested)
}

// baseCallFunc implements a built-in base function. Arguments were already
// evaluated by the parser.
type baseCallFunc func(c *baseCtx, args []any) (any, error)

// baseCallFuncs is the registry of built-in base functions. Add new functions
// here; unknown names evaluate to nil.
var baseCallFuncs = map[string]baseCallFunc{
	"file.hasTag":      (*baseCtx).callHasTag,
	"file.inFolder":    (*baseCtx).callInFolder,
	"file.hasProperty": (*baseCtx).callHasProperty,
	"icon":             (*baseCtx).callIcon,
	"if":               (*baseCtx).callIf,
}

func baseCallArg(args []any, i int) string {
	if i < len(args) {
		return baseToString(args[i])
	}
	return ""
}

func (c *baseCtx) evalCall(name string, args []any) (any, error) {
	if fn, ok := baseCallFuncs[name]; ok {
		return fn(c, args)
	}
	return c.evalStringMethod(name, args)
}

func (c *baseCtx) callHasTag(args []any) (any, error) {
	if len(args) == 0 {
		return false, nil
	}
	want := strings.TrimPrefix(strings.TrimSpace(baseCallArg(args, 0)), "#")
	if want == "" {
		return false, nil
	}
	ww := strings.ToLower(want)
	for _, t := range c.doc.Tags {
		tt := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(t)), "#")
		if tt == ww || strings.HasPrefix(tt, ww+"/") {
			return true, nil
		}
	}
	return false, nil
}

func (c *baseCtx) callInFolder(args []any) (any, error) {
	want := strings.Trim(strings.TrimSpace(baseCallArg(args, 0)), "/")
	folder := baseFolder(c.doc)
	if want == "" {
		return true, nil
	}
	return folder == want || strings.HasPrefix(folder, want+"/"), nil
}

func (c *baseCtx) callHasProperty(args []any) (any, error) {
	key := strings.TrimPrefix(strings.TrimSpace(baseCallArg(args, 0)), "file.")
	if strings.HasPrefix(key, "file.") {
		key = strings.TrimPrefix(key, "file.")
	}
	switch key {
	case "name", "path", "folder", "ext", "tags", "size", "mtime", "ctime", "basename":
		return true, nil
	}
	_, ok := baseProp(c.doc, key)
	return ok, nil
}

func (c *baseCtx) callIcon(args []any) (any, error) {
	return iconGlyph(baseCallArg(args, 0)), nil
}

func (c *baseCtx) callIf(args []any) (any, error) {
	if len(args) >= 2 && baseTruthy(args[0]) {
		return args[1], nil
	}
	if len(args) >= 3 {
		return args[2], nil
	}
	return nil, nil
}

// baseStringMethod is a case-insensitive string method callable on any
// identifier, e.g. file.path.contains("x").
type baseStringMethod struct {
	suffix string
	test   func(haystack, needle string) bool
}

var baseStringMethods = []baseStringMethod{
	{".contains", strings.Contains},
	{".startsWith", strings.HasPrefix},
	{".endsWith", strings.HasSuffix},
}

func (c *baseCtx) evalStringMethod(name string, args []any) (any, error) {
	for _, method := range baseStringMethods {
		if !strings.HasSuffix(name, method.suffix) {
			continue
		}
		base, err := c.evalIdent(strings.TrimSuffix(name, method.suffix))
		if err != nil {
			return nil, err
		}
		hay := strings.ToLower(baseToString(base))
		needle := strings.ToLower(baseCallArg(args, 0))
		return method.test(hay, needle), nil
	}
	return nil, nil
}

func iconGlyph(name string) string {
	switch strings.ToLower(name) {
	case "arrow-right":
		return "→"
	case "arrow-left":
		return "←"
	case "arrow-up":
		return "↑"
	case "arrow-down":
		return "↓"
	case "check":
		return "✓"
	case "x", "close":
		return "✕"
	case "star":
		return "★"
	case "heart":
		return "♥"
	case "book":
		return "📖"
	case "link":
		return "🔗"
	}
	return ""
}

// ---- expression tokenizer/parser ----

type baseTok struct {
	kind string // id, str, num, op
	val  string
}

func tokenizeBaseExpr(s string) []baseTok {
	var toks []baseTok
	rs := []rune(s)
	for i := 0; i < len(rs); {
		r := rs[i]
		if unicode.IsSpace(r) {
			i++
			continue
		}
		if r == '"' || r == '\'' {
			tok, next := scanBaseString(rs, i)
			toks = append(toks, tok)
			i = next
			continue
		}
		if unicode.IsDigit(r) {
			start := i
			for i < len(rs) && (unicode.IsDigit(rs[i]) || rs[i] == '.') {
				i++
			}
			toks = append(toks, baseTok{kind: "num", val: string(rs[start:i])})
			continue
		}
		if unicode.IsLetter(r) || r == '_' || r == '$' {
			start := i
			for i < len(rs) && (unicode.IsLetter(rs[i]) || unicode.IsDigit(rs[i]) || rs[i] == '_' || rs[i] == '.' || rs[i] == '$') {
				i++
			}
			toks = append(toks, baseTok{kind: "id", val: string(rs[start:i])})
			continue
		}
		// operators
		if i+1 < len(rs) {
			two := string(rs[i : i+2])
			if two == "==" || two == "!=" || two == "<=" || two == ">=" || two == "&&" || two == "||" {
				toks = append(toks, baseTok{kind: "op", val: two})
				i += 2
				continue
			}
		}
		if strings.ContainsRune("()!,<>-", r) {
			toks = append(toks, baseTok{kind: "op", val: string(r)})
		}
		i++
	}
	return toks
}

// scanBaseString scans a single- or double-quoted string starting at i (which
// must point at the opening quote) and returns the token plus the next index.
func scanBaseString(rs []rune, i int) (baseTok, int) {
	quote := rs[i]
	i++
	var b strings.Builder
	for i < len(rs) && rs[i] != quote {
		if rs[i] == '\\' && i+1 < len(rs) {
			i++
			switch rs[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteRune(rs[i])
			}
			i++
			continue
		}
		b.WriteRune(rs[i])
		i++
	}
	if i < len(rs) {
		i++
	}
	return baseTok{kind: "str", val: b.String()}, i
}

type baseParser struct {
	toks []baseTok
	pos  int
	ctx  *baseCtx
}

func (p *baseParser) peek() (baseTok, bool) {
	if p.pos >= len(p.toks) {
		return baseTok{}, false
	}
	return p.toks[p.pos], true
}

func (p *baseParser) next() baseTok {
	t := p.toks[p.pos]
	p.pos++
	return t
}

func evalBaseExpr(src string, ctx *baseCtx) (any, error) {
	p := &baseParser{toks: tokenizeBaseExpr(src), ctx: ctx}
	if len(p.toks) == 0 {
		return nil, nil
	}
	v, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (p *baseParser) parseOr() (any, error) {
	v, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for {
		t, ok := p.peek()
		if !ok || t.val != "||" {
			return v, nil
		}
		p.next()
		r, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		v = baseTruthy(v) || baseTruthy(r)
	}
}

func (p *baseParser) parseAnd() (any, error) {
	v, err := p.parseNot()
	if err != nil {
		return nil, err
	}
	for {
		t, ok := p.peek()
		if !ok || t.val != "&&" {
			return v, nil
		}
		p.next()
		r, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		v = baseTruthy(v) && baseTruthy(r)
	}
}

func (p *baseParser) parseNot() (any, error) {
	if t, ok := p.peek(); ok && t.kind == "op" && t.val == "!" {
		p.next()
		v, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		return !baseTruthy(v), nil
	}
	return p.parseCmp()
}

func (p *baseParser) parseCmp() (any, error) {
	l, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	t, ok := p.peek()
	if !ok || t.kind != "op" {
		return l, nil
	}
	switch t.val {
	case "==", "!=", "<", ">", "<=", ">=":
		p.next()
		r, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return baseCompare(l, r, t.val), nil
	}
	return l, nil
}

// parseUnary handles a leading minus sign on a numeric operand.
func (p *baseParser) parseUnary() (any, error) {
	if t, ok := p.peek(); ok && t.kind == "op" && t.val == "-" {
		p.next()
		v, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		f, ok := baseToFloat(v)
		if !ok {
			return nil, fmt.Errorf("unary - requires a number")
		}
		return -f, nil
	}
	return p.parsePrimary()
}

func (p *baseParser) parsePrimary() (any, error) {
	t, ok := p.peek()
	if !ok {
		return nil, fmt.Errorf("unexpected end of expression")
	}
	switch {
	case t.kind == "op" && t.val == "(":
		p.next()
		v, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if n, ok := p.peek(); ok && n.val == ")" {
			p.next()
		}
		return v, nil
	case t.kind == "str":
		p.next()
		return t.val, nil
	case t.kind == "num":
		p.next()
		f, _ := strconv.ParseFloat(t.val, 64)
		return f, nil
	case t.kind == "id":
		return p.parseIdent()
	}
	return nil, fmt.Errorf("unexpected token %q", t.val)
}

func (p *baseParser) parseIdent() (any, error) {
	t := p.next()
	if n, ok := p.peek(); ok && n.kind == "op" && n.val == "(" {
		p.next()
		args, err := p.parseCallArgs()
		if err != nil {
			return nil, err
		}
		return p.ctx.evalCall(t.val, args)
	}
	switch t.val {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "null", "none":
		return nil, nil
	}
	return p.ctx.evalIdent(t.val)
}

func (p *baseParser) parseCallArgs() ([]any, error) {
	var args []any
	for {
		if c, ok := p.peek(); !ok || (c.kind == "op" && c.val == ")") {
			break
		}
		v, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		args = append(args, v)
		if c, ok := p.peek(); ok && c.kind == "op" && c.val == "," {
			p.next()
			continue
		}
		break
	}
	if c, ok := p.peek(); ok && c.val == ")" {
		p.next()
	}
	return args, nil
}

// ---- value helpers ----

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

func baseCmpOrder(a, b any, op string) bool {
	switch x := a.(type) {
	case float64:
		y := b.(float64)
		switch op {
		case "<":
			return x < y
		case ">":
			return x > y
		case "<=":
			return x <= y
		case ">=":
			return x >= y
		}
	case string:
		y := b.(string)
		switch op {
		case "<":
			return x < y
		case ">":
			return x > y
		case "<=":
			return x <= y
		case ">=":
			return x >= y
		}
	}
	return false
}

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
