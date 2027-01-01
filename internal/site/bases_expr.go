package site

// Bases expressions, part 1: evaluation context, identifier/formula lookup,
// built-in functions and string methods. Lexing lives in bases_expr_lex.go,
// recursive-descent parsing in bases_expr_parse.go and value coercion /
// comparison in bases_values.go.

import (
	"path"
	"strings"
	"time"

	"github.com/yychi/quartz-go/internal/ofm"
)

// baseFormulaMaxDepth caps nested formula evaluation so a recursive formula
// yields nil instead of recursing forever.
const baseFormulaMaxDepth = 8

// baseCtx is the evaluation context for one document. Formulas may reference
// other formulas; depth guards against cycles.
type baseCtx struct {
	s        *Site
	pageSlug string // slug of the page links should be relative to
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

// baseProp looks up a front-matter property by exact key first and falls back
// to a case-insensitive match.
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
		// Unknown file.* identifiers are empty, never front-matter lookups.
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
	if !ok || c.depth > baseFormulaMaxDepth {
		return nil, nil
	}
	nested := *c
	nested.depth++
	return evalBaseExpr(expr, &nested)
}

// baseCallFunc implements a built-in base function. Arguments were already
// evaluated by the parser.
type baseCallFunc func(c *baseCtx, args []any) (any, error)

// baseCallFuncs is the registry of built-in base functions. Names not listed
// here fall through to string-method dispatch and otherwise evaluate to nil.
var baseCallFuncs = map[string]baseCallFunc{
	"file.hasTag":      (*baseCtx).callHasTag,
	"file.inFolder":    (*baseCtx).callInFolder,
	"file.hasProperty": (*baseCtx).callHasProperty,
	"icon":             (*baseCtx).callIcon,
	"if":               (*baseCtx).callIf,
}

// baseCallArg returns the string form of argument i, or "" when the call
// omitted it.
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

// callHasTag matches a tag by name; a nested tag ("alpha/child") also matches
// its parent ("alpha"). Leading "#" and case are ignored on both sides.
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
	// Historical behavior strips the "file." prefix twice, so both
	// file.hasProperty("file.name") and file.hasProperty("file.file.name")
	// resolve to the built-in name property.
	key := strings.TrimSpace(baseCallArg(args, 0))
	key = strings.TrimPrefix(strings.TrimPrefix(key, "file."), "file.")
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

// baseIconGlyphs maps Obsidian icon names to the Unicode glyphs the static
// site can render without shipping an icon font.
var baseIconGlyphs = map[string]string{
	"arrow-right": "→",
	"arrow-left":  "←",
	"arrow-up":    "↑",
	"arrow-down":  "↓",
	"check":       "✓",
	"x":           "✕",
	"close":       "✕",
	"star":        "★",
	"heart":       "♥",
	"book":        "📖",
	"link":        "🔗",
}

func iconGlyph(name string) string {
	return baseIconGlyphs[strings.ToLower(name)]
}
