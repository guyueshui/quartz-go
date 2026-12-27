package site

import (
	"fmt"
	stdhtml "html"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
)

// ---- .base (Obsidian Bases) model ----

type baseSort struct {
	Property  string
	Direction string
}

type baseView struct {
	Type    string
	Name    string
	Filters any
	Order   []string
	Sort    []baseSort
	Limit   int
}

type baseDef struct {
	Filters    any
	Formulas   map[string]string
	Properties map[string]string
	Views      []baseView
}

func asMap(v any) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		return x
	case map[any]any:
		out := map[string]any{}
		for k, vv := range x {
			out[fmt.Sprint(k)] = vv
		}
		return out
	}
	return nil
}

func asStringSlice(v any) []string {
	var out []string
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			out = append(out, fmt.Sprint(e))
		}
	case []string:
		return append([]string(nil), x...)
	case string:
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

func parseBaseDef(raw map[string]any) *baseDef {
	bd := &baseDef{
		Formulas:   map[string]string{},
		Properties: map[string]string{},
	}
	bd.Filters = raw["filters"]
	if m := asMap(raw["formulas"]); m != nil {
		for k, v := range m {
			bd.Formulas[k] = fmt.Sprint(v)
		}
	}
	if m := asMap(raw["properties"]); m != nil {
		for k, v := range m {
			pm := asMap(v)
			if pm == nil {
				continue
			}
			if dn, ok := pm["displayName"].(string); ok {
				bd.Properties[k] = dn
			}
		}
	}
	if views, ok := raw["views"].([]any); ok {
		for _, vv := range views {
			vm := asMap(vv)
			if vm == nil {
				continue
			}
			v := baseView{
				Type:    strings.ToLower(fmt.Sprint(vm["type"])),
				Name:    fmt.Sprint(vm["name"]),
				Filters: vm["filters"],
				Order:   asStringSlice(vm["order"]),
			}
			if v.Type == "" || v.Type == "<nil>" {
				v.Type = "table"
			}
			if v.Name == "" || v.Name == "<nil>" {
				v.Name = v.Type
			}
			if list, ok := vm["sort"].([]any); ok {
				for _, sv := range list {
					sm := asMap(sv)
					if sm == nil {
						continue
					}
					dir := strings.ToUpper(fmt.Sprint(sm["direction"]))
					if dir != "DESC" {
						dir = "ASC"
					}
					v.Sort = append(v.Sort, baseSort{Property: fmt.Sprint(sm["property"]), Direction: dir})
				}
			}
			switch lim := vm["limit"].(type) {
			case int:
				v.Limit = lim
			case float64:
				v.Limit = int(lim)
			}
			bd.Views = append(bd.Views, v)
		}
	}
	if len(bd.Views) == 0 {
		bd.Views = []baseView{{Type: "table", Name: "Table", Order: []string{"file.name"}}}
	}
	return bd
}

// ---- context / values ----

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
	if strings.HasPrefix(name, "file.") {
		return nil, nil
	}
	if strings.HasPrefix(name, "formula.") {
		fname := strings.TrimPrefix(name, "formula.")
		expr, ok := c.formulas[fname]
		if !ok || c.depth > 8 {
			return nil, nil
		}
		ctx2 := *c
		ctx2.depth++
		return evalBaseExpr(expr, &ctx2)
	}
	if strings.HasPrefix(name, "note.") {
		name = strings.TrimPrefix(name, "note.")
	}
	if v, ok := baseProp(c.doc, name); ok {
		return v, nil
	}
	return nil, nil
}

func (c *baseCtx) evalCall(name string, args []any) (any, error) {
	arg := func(i int) string {
		if i < len(args) {
			return baseToString(args[i])
		}
		return ""
	}
	switch name {
	case "file.hasTag":
		if len(args) == 0 {
			return false, nil
		}
		want := strings.TrimPrefix(strings.TrimSpace(arg(0)), "#")
		if want == "" {
			return false, nil
		}
		for _, t := range c.doc.Tags {
			tt := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(t)), "#")
			ww := strings.ToLower(want)
			if tt == ww || strings.HasPrefix(tt, ww+"/") {
				return true, nil
			}
		}
		return false, nil
	case "file.inFolder":
		want := strings.Trim(strings.TrimSpace(arg(0)), "/")
		folder := baseFolder(c.doc)
		if want == "" {
			return true, nil
		}
		return folder == want || strings.HasPrefix(folder, want+"/"), nil
	case "file.hasProperty":
		key := strings.TrimPrefix(strings.TrimSpace(arg(0)), "file.")
		if strings.HasPrefix(key, "file.") {
			key = strings.TrimPrefix(key, "file.")
		}
		switch key {
		case "name", "path", "folder", "ext", "tags", "size", "mtime", "ctime", "basename":
			return true, nil
		}
		_, ok := baseProp(c.doc, key)
		return ok, nil
	case "icon":
		return iconGlyph(arg(0)), nil
	case "if":
		if len(args) >= 2 && baseTruthy(args[0]) {
			return args[1], nil
		}
		if len(args) >= 3 {
			return args[2], nil
		}
		return nil, nil
	}
	// String methods on an identifier: file.path.contains("x"), port.startsWith("80"), ...
	for _, suffix := range []string{".contains", ".startsWith", ".endsWith"} {
		if strings.HasSuffix(name, suffix) {
			base, err := c.evalIdent(strings.TrimSuffix(name, suffix))
			if err != nil {
				return nil, err
			}
			hay := strings.ToLower(baseToString(base))
			needle := strings.ToLower(arg(0))
			switch suffix {
			case ".contains":
				return strings.Contains(hay, needle), nil
			case ".startsWith":
				return strings.HasPrefix(hay, needle), nil
			case ".endsWith":
				return strings.HasSuffix(hay, needle), nil
			}
		}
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
			quote := r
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
			toks = append(toks, baseTok{kind: "str", val: b.String()})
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
		if strings.ContainsRune("()!,<>", r) {
			toks = append(toks, baseTok{kind: "op", val: string(r)})
		}
		i++
	}
	return toks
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
	l, err := p.parsePrimary()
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
		r, err := p.parsePrimary()
		if err != nil {
			return nil, err
		}
		return baseCompare(l, r, t.val), nil
	}
	return l, nil
}

func (p *baseParser) parsePrimary() (any, error) {
	t, ok := p.peek()
	if !ok {
		return nil, fmt.Errorf("unexpected end of expression")
	}
	if t.kind == "op" && t.val == "(" {
		p.next()
		v, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if n, ok := p.peek(); ok && n.val == ")" {
			p.next()
		}
		return v, nil
	}
	if t.kind == "str" {
		p.next()
		return t.val, nil
	}
	if t.kind == "num" {
		p.next()
		f, _ := strconv.ParseFloat(t.val, 64)
		return f, nil
	}
	if t.kind == "id" {
		p.next()
		if n, ok := p.peek(); ok && n.kind == "op" && n.val == "(" {
			p.next()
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
	return nil, fmt.Errorf("unexpected token %q", t.val)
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

// ---- filters ----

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
		for _, e := range x {
			if !evalBaseFilters(e, ctx) {
				return false
			}
		}
		return true
	case map[string]any:
		for k, v := range x {
			switch strings.ToLower(k) {
			case "and":
				if list, ok := v.([]any); ok {
					for _, e := range list {
						if !evalBaseFilters(e, ctx) {
							return false
						}
					}
				} else if !evalBaseFilters(v, ctx) {
					return false
				}
			case "or":
				list, ok := v.([]any)
				if !ok {
					list = []any{v}
				}
				anyOK := false
				for _, e := range list {
					if evalBaseFilters(e, ctx) {
						anyOK = true
						break
					}
				}
				if !anyOK {
					return false
				}
			case "not":
				if list, ok := v.([]any); ok {
					for _, e := range list {
						if evalBaseFilters(e, ctx) {
							return false
						}
					}
				} else if evalBaseFilters(v, ctx) {
					return false
				}
			default:
				// unknown key: fail closed
				return false
			}
		}
		return true
	}
	return false
}

// ---- rendering ----

var baseBuiltinCols = map[string]bool{
	"file.name": true, "file.link": true, "file.path": true, "file.folder": true,
	"file.ext": true, "file.size": true, "file.mtime": true, "file.ctime": true,
	"file.tags": true, "file.basename": true,
}

func (c *baseCtx) columnValue(key string) any {
	switch key {
	case "file.name", "file.link", "file.basename":
		return baseNameNoExt(c.doc)
	case "file.path":
		return c.doc.RelPath
	case "file.folder":
		return baseFolder(c.doc)
	case "file.ext":
		return strings.TrimPrefix(path.Ext(c.doc.RelPath), ".")
	case "file.size":
		return c.s.FileSizes[c.doc.RelPath]
	case "file.mtime", "file.ctime":
		return c.s.FileTimes[c.doc.RelPath]
	case "file.tags":
		return c.doc.Tags
	}
	v, _ := c.evalIdent(key)
	return v
}

func (s *Site) baseCell(key string, doc *ofm.Doc, ctx *baseCtx) string {
	switch key {
	case "file.name", "file.link":
		href := slug.PageHref(ctx.ep.Slug, doc.Slug)
		return `<a class="internal internal-link" href="` + stdhtml.EscapeString(href) + `">` + stdhtml.EscapeString(doc.Title) + `</a>`
	case "file.tags":
		var b strings.Builder
		b.WriteString(`<ul class="tags bases-tags">`)
		for _, t := range doc.Tags {
			b.WriteString(`<li><a class="internal internal-link tag-link" href="`)
			b.WriteString(stdhtml.EscapeString(slug.PageHref(ctx.ep.Slug, "tags/"+slug.TagSlug(t))))
			b.WriteString(`">`)
			b.WriteString(stdhtml.EscapeString(t))
			b.WriteString(`</a></li>`)
		}
		b.WriteString(`</ul>`)
		return b.String()
	}
	v := ctx.columnValue(key)
	switch x := v.(type) {
	case nil:
		return ""
	case []string:
		return `<span class="bases-list-value">` + stdhtml.EscapeString(strings.Join(x, ", ")) + `</span>`
	case []any:
		return `<span class="bases-list-value">` + stdhtml.EscapeString(baseToString(x)) + `</span>`
	case time.Time:
		if x.IsZero() {
			return ""
		}
		return `<time datetime="` + x.UTC().Format(time.RFC3339) + `">` + x.Format("2006-01-02") + `</time>`
	}
	return stdhtml.EscapeString(baseToString(v))
}

func baseHeaderName(key string, bd *baseDef) string {
	if dn, ok := bd.Properties[key]; ok && dn != "" {
		return dn
	}
	return strings.TrimPrefix(key, "note.")
}

func (s *Site) baseRows(rows []*ofm.Doc, bd *baseDef, view baseView) []*ofm.Doc {
	ctxC := func(d *ofm.Doc) *baseCtx {
		return &baseCtx{s: s, ep: nil, formulas: bd.Formulas, doc: d}
	}
	var out []*ofm.Doc
	for _, d := range rows {
		c := ctxC(d)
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
			for _, sk := range view.Sort {
				ci := &baseCtx{s: s, formulas: bd.Formulas, doc: out[i]}
				cj := &baseCtx{s: s, formulas: bd.Formulas, doc: out[j]}
				vi := ci.columnValue(sk.Property)
				vj := cj.columnValue(sk.Property)
				c := baseSortCompare(vi, vj)
				if c == 0 {
					continue
				}
				if sk.Direction == "DESC" {
					return c > 0
				}
				return c < 0
			}
			return false
		})
	}
	if view.Limit > 0 && len(out) > view.Limit {
		out = out[:view.Limit]
	}
	return out
}

func (s *Site) renderBasePage(ep *ExtraPage) (string, error) {
	return s.renderBaseHTML(ep, ep.Raw)
}

// renderEmbeddedBase renders a ```base code block embedded in a note. The code
// block's content is the same YAML as a .base file; links are resolved relative
// to pageSlug, the page the block appears on.
func (s *Site) renderEmbeddedBase(pageSlug, code string) string {
	out, err := s.renderBaseHTML(&ExtraPage{Slug: pageSlug}, []byte(code))
	if err != nil {
		s.warnf("embedded base on %s: %v", pageSlug, err)
		return `<div class="bases-error">Invalid base: ` + stdhtml.EscapeString(err.Error()) + `</div>`
	}
	return `<div class="bases-embed">` + out + `</div>`
}

// renderEmbeddedBaseFile renders ![[File.base]] / ![[File.base#View]].
func (s *Site) renderEmbeddedBaseFile(pageSlug string, ep *ExtraPage, viewName string) string {
	out, err := s.renderBaseHTMLView(&ExtraPage{Slug: pageSlug}, ep.Raw, viewName)
	if err != nil {
		s.warnf("embedded base %s on %s: %v", ep.RelPath, pageSlug, err)
		return `<div class="bases-error">Invalid base: ` + stdhtml.EscapeString(err.Error()) + `</div>`
	}
	return `<div class="bases-embed">` + out + `</div>`
}

// renderBaseHTML renders a parsed base definition into HTML. For embedded
// ```base blocks ep only carries the page slug used for relative links.
func (s *Site) renderBaseHTML(ep *ExtraPage, raw []byte) (string, error) {
	return s.renderBaseHTMLView(ep, raw, "")
}

// renderBaseHTMLView renders a base definition. When viewName is non-empty only
// the matching view is rendered (the first view when nothing matches), which is
// how ![[File.base#View]] selects a view in Obsidian.
func (s *Site) renderBaseHTMLView(ep *ExtraPage, raw []byte, viewName string) (string, error) {
	var def map[string]any
	if err := yaml.Unmarshal(raw, &def); err != nil {
		return "", fmt.Errorf("parse base: %w", err)
	}
	bd := parseBaseDef(def)
	views := bd.Views
	if vn := strings.TrimSpace(viewName); vn != "" {
		var matched []baseView
		for _, v := range views {
			if strings.EqualFold(strings.TrimSpace(v.Name), vn) {
				matched = append(matched, v)
			}
		}
		if len(matched) > 0 {
			views = matched
		} else {
			views = views[:1]
		}
	}
	// Keep empty views list rendering something useful.
	var b strings.Builder
	b.WriteString(`<div class="bases-page">`)
	b.WriteString(`<div class="bases-view-container">`)
	for _, view := range views {
		ctxBase := &baseCtx{s: s, ep: ep, formulas: bd.Formulas}
		rows := s.baseRows(s.Published, bd, view)
		order := view.Order
		if len(order) == 0 {
			order = []string{"file.name"}
		}
		b.WriteString(`<section class="bases-view" data-view-type="` + stdhtml.EscapeString(view.Type) + `">`)
		if view.Name != "" {
			b.WriteString(`<h2 class="bases-view-name">` + stdhtml.EscapeString(view.Name) + `</h2>`)
		}
		switch view.Type {
		case "cards":
			b.WriteString(`<div class="bases-cards">`)
			for _, d := range rows {
				ctx := &baseCtx{s: s, ep: ep, formulas: bd.Formulas, doc: d}
				b.WriteString(`<div class="bases-card"><div class="bases-card-body">`)
				b.WriteString(`<a class="bases-card-link internal internal-link" href="` + stdhtml.EscapeString(slug.PageHref(ep.Slug, d.Slug)) + `"><div class="bases-card-title">` + stdhtml.EscapeString(d.Title) + `</div></a>`)
				for _, key := range order {
					if key == "file.name" || key == "file.link" {
						continue
					}
					b.WriteString(`<div class="bases-card-row"><span class="bases-card-label">` + stdhtml.EscapeString(baseHeaderName(key, bd)) + `</span><div class="bases-card-value">` + s.baseCell(key, d, ctx) + `</div></div>`)
				}
				b.WriteString(`</div></div>`)
			}
			b.WriteString(`</div>`)
			if len(rows) == 0 {
				b.WriteString(`<div class="bases-empty">No results.</div>`)
			}
		case "list":
			b.WriteString(`<ul class="bases-list">`)
			for _, d := range rows {
				ctx := &baseCtx{s: s, ep: ep, formulas: bd.Formulas, doc: d}
				b.WriteString(`<li class="bases-list-item"><a class="internal internal-link" href="` + stdhtml.EscapeString(slug.PageHref(ep.Slug, d.Slug)) + `">` + stdhtml.EscapeString(d.Title) + `</a>`)
				for _, key := range order {
					if key == "file.name" || key == "file.link" {
						continue
					}
					b.WriteString(`<span class="bases-list-prop">` + s.baseCell(key, d, ctx) + `</span>`)
				}
				b.WriteString(`</li>`)
			}
			b.WriteString(`</ul>`)
			if len(rows) == 0 {
				b.WriteString(`<div class="bases-empty">No results.</div>`)
			}
		default: // table
			b.WriteString(`<div class="bases-table-container"><table class="bases-table"><thead><tr>`)
			for _, key := range order {
				b.WriteString(`<th data-property-key="` + stdhtml.EscapeString(key) + `">` + stdhtml.EscapeString(baseHeaderName(key, bd)) + `</th>`)
			}
			b.WriteString(`</tr></thead><tbody>`)
			for _, d := range rows {
				ctx := &baseCtx{s: s, ep: ep, formulas: bd.Formulas, doc: d}
				b.WriteString(`<tr>`)
				for _, key := range order {
					b.WriteString(`<td data-property-key="` + stdhtml.EscapeString(key) + `">` + s.baseCell(key, d, ctx) + `</td>`)
				}
				b.WriteString(`</tr>`)
			}
			b.WriteString(`</tbody></table></div>`)
			if len(rows) == 0 {
				b.WriteString(`<div class="bases-empty">No results.</div>`)
			}
		}
		b.WriteString(`</section>`)
		_ = ctxBase
	}
	b.WriteString(`</div></div>`)
	return b.String(), nil
}
