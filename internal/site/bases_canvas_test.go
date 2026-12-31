package site

import (
	"math"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/yychi/quartz-go/internal/config"
	"github.com/yychi/quartz-go/internal/ofm"
)

// ---- test fixtures ----

func widgetsSite(t *testing.T) *Site {
	t.Helper()
	cfg := config.Default()
	on := true
	cfg.Features.Bases = &on
	cfg.Features.Canvas = &on
	return &Site{
		Cfg:              cfg,
		Engine:           ofm.NewEngine(ofm.Options{}),
		PubSet:           map[*ofm.Doc]bool{},
		ByPath:           map[string][]*ofm.Doc{},
		ByBase:           map[string][]*ofm.Doc{},
		ByAlias:          map[string][]*ofm.Doc{},
		Backlinks:        map[*ofm.Doc][]Backlink{},
		AssetByPath:      map[string]string{},
		AssetByBase:      map[string][]string{},
		extraByPath:      map[string]*ExtraPage{},
		extraByBase:      map[string][]*ExtraPage{},
		extraByNoExt:     map[string][]*ExtraPage{},
		ReferencedAssets: map[string]bool{},
		FileTimes:        map[string]time.Time{},
		FileSizes:        map[string]int64{},
		Stats:            &Stats{},
	}
}

func widgetsDoc(t *testing.T, s *Site, rel, slug, title, body string, fm map[string]any, tags []string, publish bool) *ofm.Doc {
	t.Helper()
	doc, _ := s.Engine.ParseDoc(rel, []byte(body))
	doc.Slug = slug
	doc.Title = title
	doc.FrontMatter = fm
	doc.Tags = tags
	if publish {
		s.PubSet[doc] = true
		s.Published = append(s.Published, doc)
	}
	noExt := strings.TrimSuffix(rel, ".md")
	s.ByPath[normalizeRel(noExt)] = append(s.ByPath[normalizeRel(noExt)], doc)
	base := normalizeName(strings.TrimSuffix(path.Base(rel), path.Ext(rel)))
	s.ByBase[base] = append(s.ByBase[base], doc)
	return doc
}

func widgetsEval(t *testing.T, expr string, ctx *baseCtx) string {
	t.Helper()
	v, err := evalBaseExpr(expr, ctx)
	if err != nil {
		t.Fatalf("eval %q: unexpected error: %v", expr, err)
	}
	return baseToString(v)
}

func widgetsTitles(rows []*ofm.Doc) string {
	names := make([]string, len(rows))
	for i, d := range rows {
		names[i] = d.Title
	}
	return strings.Join(names, ",")
}

// ---- expressions ----

func TestBaseExprFileNoteAndFormula(t *testing.T) {
	s := widgetsSite(t)
	doc := widgetsDoc(t, s, "notes/alpha.md", "notes/alpha", "Alpha", "body", map[string]any{
		"status": "done",
		"Score":  float64(3),
		"flags":  []any{"x", "y"},
	}, []string{"alpha/child", "ui"}, true)
	s.FileSizes[doc.RelPath] = 1234
	s.FileTimes[doc.RelPath] = time.Date(2024, 3, 5, 6, 7, 8, 0, time.UTC)
	ctx := &baseCtx{s: s, doc: doc, formulas: map[string]string{
		"size":   "file.size",
		"nested": "formula.size",
		"loop":   "formula.loop",
	}}

	cases := map[string]string{
		"file.name":                             "alpha",
		"file.basename":                         "alpha",
		"file.path":                             "notes/alpha.md",
		"file.folder":                           "notes",
		"file.ext":                              "md",
		"file":                                  "notes/alpha.md",
		"file.size":                             "1234",
		"file.mtime":                            "2024-03-05",
		"file.tags":                             "alpha/child, ui",
		"file.unknown":                          "",
		"file.link":                             "",
		"note.status":                           "done",
		"status":                                "done",
		"score":                                 "3",
		"flags":                                 "x, y",
		"formula.size":                          "1234",
		"formula.nested":                        "1234",
		"formula.loop":                          "",
		"formula.missing":                       "",
		`file.hasTag("alpha")`:                  "true",
		`file.hasTag("alpha/child")`:            "true",
		`file.hasTag("#ui")`:                    "true",
		`file.hasTag("ui/x")`:                   "false",
		`file.hasTag("")`:                       "false",
		`file.hasTag()`:                         "false",
		`file.inFolder("notes")`:                "true",
		`file.inFolder("/notes/")`:              "true",
		`file.inFolder("")`:                     "true",
		`file.inFolder("note")`:                 "false",
		`file.hasProperty("status")`:            "true",
		`file.hasProperty("missing")`:           "false",
		`file.hasProperty("file.name")`:         "true",
		`file.hasProperty("file.file.name")`:    "true",
		`file.hasProperty("file.file.missing")`: "false",
		`icon("check")`:                         "✓",
		`icon("X")`:                             "✕",
		`icon("nope")`:                          "",
		`if(true, "yes", "no")`:                 "yes",
		`if(false, "yes", "no")`:                "no",
		`if(false, "yes")`:                      "",
		`file.path.contains("ALPHA")`:           "true",
		`file.path.startsWith("notes/")`:        "true",
		`file.path.endsWith(".md")`:             "true",
		`status.contains("don")`:                "true",
		`1 == 1`:                                "true",
		`1 != 2`:                                "true",
		`1 < 2`:                                 "true",
		`2 <= 2`:                                "true",
		`3 > 4`:                                 "false",
		`4 >= 4`:                                "true",
		`"2" == 2`:                              "true",
		`true && false`:                         "false",
		`true || false`:                         "true",
		`!false`:                                "true",
		`!(1 == 2)`:                             "true",
		`missing`:                               "",
		`unknown(1, 2)`:                         "",
	}
	for expr, want := range cases {
		if got := widgetsEval(t, expr, ctx); got != want {
			t.Errorf("%s = %q, want %q", expr, got, want)
		}
	}
}

// Regression: a leading minus used to be dropped by the tokenizer, so "-1"
// evaluated as 1 and "score > -1" compared against +1.
func TestBaseExprNegativeNumberLiteral(t *testing.T) {
	s := widgetsSite(t)
	doc := widgetsDoc(t, s, "notes/a.md", "notes/a", "A", "", map[string]any{"score": float64(0)}, nil, true)
	ctx := &baseCtx{s: s, doc: doc}
	for _, expr := range []string{"score > -1", "score >= -1", "-1 < 0", "-2 == -2"} {
		v, err := evalBaseExpr(expr, ctx)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", expr, err)
		}
		if v != true {
			t.Errorf("%s = %v, want true", expr, v)
		}
	}
	if _, err := evalBaseExpr("-status", ctx); err == nil {
		t.Error("-status should fail because the operand is not numeric")
	}
	if !evalBaseFilters("score > -1", ctx) {
		t.Error(`filter "score > -1" should match a zero score`)
	}
}

// ---- filters, sorting, limiting ----

func TestBaseFilters(t *testing.T) {
	s := widgetsSite(t)
	doc := widgetsDoc(t, s, "notes/a.md", "notes/a", "A", "", map[string]any{"score": float64(0)}, []string{"alpha"}, true)
	ctx := &baseCtx{s: s, doc: doc}

	cases := []struct {
		name string
		in   any
		want bool
	}{
		{"nil", nil, true},
		{"empty string", "", true},
		{"blank string", "   ", true},
		{"bool true", true, true},
		{"bool false", false, false},
		{"matching expr", `file.hasTag("alpha")`, true},
		{"non-matching expr", `file.hasTag("beta")`, false},
		{"expr parses error", "(", false},
		{"negative literal expr", "score > -1", true},
		{"list all true", []any{true, `file.hasTag("alpha")`}, true},
		{"list one false", []any{true, false}, false},
		{"empty list", []any{}, true},
		{"and list", map[string]any{"and": []any{true, true}}, true},
		{"and scalar", map[string]any{"and": false}, false},
		{"and empty", map[string]any{"and": []any{}}, true},
		{"or list", map[string]any{"or": []any{false, true}}, true},
		{"or all false", map[string]any{"or": []any{false, false}}, false},
		{"or scalar", map[string]any{"or": true}, true},
		{"or empty", map[string]any{"or": []any{}}, false},
		{"not list none true", map[string]any{"not": []any{false, false}}, true},
		{"not list one true", map[string]any{"not": []any{false, true}}, false},
		{"not scalar", map[string]any{"not": false}, true},
		{"uppercase key", map[string]any{"AND": []any{true}}, true},
		{"unknown key", map[string]any{"where": true}, false},
		{"multiple keys all pass", map[string]any{"and": true, "not": false}, true},
		{"multiple keys one fails", map[string]any{"and": false, "or": true}, false},
		{"nested", map[string]any{"and": []any{map[string]any{"or": []any{false, true}}}}, true},
		{"unsupported number", 42, false},
		{"unsupported string slice", []string{"x"}, false},
	}
	for _, tc := range cases {
		if got := evalBaseFilters(tc.in, ctx); got != tc.want {
			t.Errorf("%s: evalBaseFilters = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestBaseRowsFilterSortLimit(t *testing.T) {
	s := widgetsSite(t)
	a := widgetsDoc(t, s, "n/a.md", "n/a", "a", "", map[string]any{"score": float64(2), "status": "done"}, []string{"alpha"}, true)
	b := widgetsDoc(t, s, "n/b.md", "n/b", "b", "", map[string]any{"score": float64(10), "status": "todo"}, []string{"beta"}, true)
	c := widgetsDoc(t, s, "n/c.md", "n/c", "c", "", map[string]any{"score": float64(5), "status": "done"}, []string{"alpha"}, true)
	d := widgetsDoc(t, s, "n/d.md", "n/d", "d", "", map[string]any{"status": "todo"}, nil, true)
	_ = a
	_ = b
	_ = c
	_ = d

	// Base-level filter (OR expression).
	bd := &baseDef{Filters: `file.hasTag("alpha") || file.hasTag("beta")`}
	if got := widgetsTitles(s.baseRows(s.Published, bd, baseView{})); got != "a,b,c" {
		t.Errorf("base filter rows = %s, want a,b,c", got)
	}

	// View-level filter on top of base filters.
	view := baseView{Filters: "score > 4"}
	if got := widgetsTitles(s.baseRows(s.Published, bd, view)); got != "b,c" {
		t.Errorf("view filter rows = %s, want b,c", got)
	}

	// Sort ascending/descending with a missing value (nil sorts first in ASC,
	// last in DESC under the existing comparator semantics).
	emptyDef := &baseDef{}
	asc := baseView{Sort: []baseSort{{Property: "score", Direction: "ASC"}}}
	if got := widgetsTitles(s.baseRows(s.Published, emptyDef, asc)); got != "d,a,c,b" {
		t.Errorf("sort ASC = %s, want d,a,c,b", got)
	}
	desc := baseView{Sort: []baseSort{{Property: "score", Direction: "DESC"}}}
	if got := widgetsTitles(s.baseRows(s.Published, emptyDef, desc)); got != "b,c,a,d" {
		t.Errorf("sort DESC = %s, want b,c,a,d", got)
	}

	// Multi-key sort: status ASC, score DESC.
	multi := baseView{Sort: []baseSort{
		{Property: "status", Direction: "ASC"},
		{Property: "score", Direction: "DESC"},
	}}
	if got := widgetsTitles(s.baseRows(s.Published, emptyDef, multi)); got != "c,a,b,d" {
		t.Errorf("multi-key sort = %s, want c,a,b,d", got)
	}

	// Equal keys keep input order (stable sort).
	stable := baseView{Sort: []baseSort{{Property: "status", Direction: "ASC"}}}
	if got := widgetsTitles(s.baseRows(s.Published, emptyDef, stable)); got != "a,c,b,d" {
		t.Errorf("stable sort = %s, want a,c,b,d", got)
	}

	// Limit, zero limit and negative limit.
	limited := baseView{Sort: asc.Sort, Limit: 2}
	if got := widgetsTitles(s.baseRows(s.Published, emptyDef, limited)); got != "d,a" {
		t.Errorf("limit 2 = %s, want d,a", got)
	}
	if got := len(s.baseRows(s.Published, emptyDef, baseView{})); got != 4 {
		t.Errorf("no limit rows = %d, want 4", got)
	}
	if got := len(s.baseRows(s.Published, emptyDef, baseView{Limit: -1})); got != 4 {
		t.Errorf("negative limit rows = %d, want 4", got)
	}

	// Filters can reference formulas.
	formulaDef := &baseDef{Formulas: map[string]string{"hasalpha": `file.hasTag("alpha")`}}
	if got := widgetsTitles(s.baseRows(s.Published, formulaDef, baseView{Filters: "formula.hasalpha"})); got != "a,c" {
		t.Errorf("formula filter rows = %s, want a,c", got)
	}
}

// ---- parsing ----

func TestBaseParsingAndViewSelection(t *testing.T) {
	bd := parseBaseDef(nil)
	if len(bd.Views) != 1 {
		t.Fatalf("default views = %d, want 1", len(bd.Views))
	}
	if v := bd.Views[0]; v.Type != "table" || v.Name != "Table" || !v.NameImplicit || len(v.Order) != 1 || v.Order[0] != "file.name" {
		t.Errorf("default view = %+v", v)
	}
	if bd.Formulas == nil || bd.Properties == nil {
		t.Error("formula/property maps must be initialized")
	}

	raw := `
filters: true
formulas:
  double: score * 2
properties:
  status:
    displayName: Status
  bad: plain
  blank:
    displayName: 3
views:
  - type: TABLE
    name: Main
    order: [file.name, status]
    sort:
      - property: score
        direction: desc
      - property: status
        direction: sideways
    limit: 3
  - {}
  - just-a-string
`
	bd, err := parseBaseYAML([]byte(raw))
	if err != nil {
		t.Fatalf("parseBaseYAML: %v", err)
	}
	if bd.Filters != true {
		t.Errorf("filters = %v, want true", bd.Filters)
	}
	if bd.Formulas["double"] != "score * 2" {
		t.Errorf("formula double = %q", bd.Formulas["double"])
	}
	if got := bd.Properties["status"]; got != "Status" {
		t.Errorf("displayName status = %q", got)
	}
	if _, ok := bd.Properties["bad"]; ok {
		t.Error("non-map property entry must be skipped")
	}
	if _, ok := bd.Properties["blank"]; ok {
		t.Error("non-string displayName must be skipped")
	}
	if len(bd.Views) != 2 {
		t.Fatalf("views = %d, want 2 (non-map entries skipped)", len(bd.Views))
	}
	main := bd.Views[0]
	if main.Type != "table" || main.Name != "Main" {
		t.Errorf("main view type/name = %q/%q", main.Type, main.Name)
	}
	if strings.Join(main.Order, ",") != "file.name,status" {
		t.Errorf("main order = %v", main.Order)
	}
	if len(main.Sort) != 2 || main.Sort[0].Direction != "DESC" || main.Sort[1].Direction != "ASC" {
		t.Errorf("main sort = %+v", main.Sort)
	}
	if main.Limit != 3 {
		t.Errorf("main limit = %d", main.Limit)
	}
	fallback := bd.Views[1]
	if fallback.Type != "table" || fallback.Name != "table" || !fallback.NameImplicit {
		t.Errorf("fallback view = %+v", fallback)
	}

	if _, err := parseBaseYAML([]byte("bad: [")); err == nil || !strings.HasPrefix(err.Error(), "parse base:") {
		t.Errorf("invalid YAML error = %v, want prefix 'parse base:'", err)
	}

	// Float limit and default view shape.
	floatDef := parseBaseDef(map[string]any{"views": []any{map[string]any{"limit": float64(2)}}})
	if len(floatDef.Views) != 1 || floatDef.Views[0].Limit != 2 {
		t.Errorf("float limit view = %+v", floatDef.Views)
	}

	// View selection: case/space-insensitive match, first view fallback, all views
	// when no name is given.
	two := &baseDef{Views: []baseView{{Type: "table", Name: "Main"}, {Type: "list", Name: "Other"}}}
	for _, tc := range []struct {
		name string
		want string
	}{
		{"", "table,list"},
		{"main", "table"},
		{"  MAIN  ", "table"},
		{"OTHER", "list"},
		{"missing", "table"},
	} {
		var got []string
		for _, v := range two.selectViews(tc.name) {
			got = append(got, v.Type)
		}
		if strings.Join(got, ",") != tc.want {
			t.Errorf("selectViews(%q) = %s, want %s", tc.name, strings.Join(got, ","), tc.want)
		}
	}
}

// ---- rendering ----

func widgetsBaseFixture(t *testing.T) (*Site, *ofm.Doc, *ofm.Doc, *ExtraPage) {
	t.Helper()
	s := widgetsSite(t)
	alpha := widgetsDoc(t, s, "notes/alpha.md", "notes/alpha", "Alpha", "Alpha body.", map[string]any{
		"status": "done",
		"score":  float64(2),
		"due":    time.Date(2024, 3, 5, 0, 0, 0, 0, time.UTC),
		"flags":  []any{"x", "y"},
	}, []string{"alpha", "ui"}, true)
	beta := widgetsDoc(t, s, "notes/beta.md", "notes/beta", "Beta", "Beta body.", map[string]any{
		"status": "todo",
		"score":  float64(10),
	}, []string{"beta"}, true)
	s.FileSizes[alpha.RelPath] = 1234
	s.FileSizes[beta.RelPath] = 99
	ep := &ExtraPage{RelPath: "notes/test.base", Slug: "host", Title: "Test"}
	return s, alpha, beta, ep
}

func TestBaseRenderViewsCellsAndHelpers(t *testing.T) {
	s, alpha, _, ep := widgetsBaseFixture(t)
	yaml := `
filters: 'file.hasTag("alpha") || file.hasTag("beta")'
formulas:
  sizecopy: file.size
properties:
  status:
    displayName: Status
  file.name:
    displayName: Name
views:
  - type: table
    name: All
    order: [file.name, status, formula.sizecopy]
    sort:
      - property: score
        direction: DESC
  - type: cards
    name: Cards
    order: [file.name, file.link, status, file.basename, file.tags]
  - type: list
    name: List
    filters: 'score > 1'
    order: [file.name, status]
`
	out, err := s.renderBaseHTML(ep, []byte(yaml))
	if err != nil {
		t.Fatalf("renderBaseHTML: %v", err)
	}
	for _, want := range []string{
		`class="bases-page"`,
		`data-view-type="table"`,
		`data-view-type="cards"`,
		`data-view-type="list"`,
		`<h2 class="bases-view-name">All</h2>`,
		`<th data-property-key="file.name">Name</th>`,
		`<th data-property-key="status">Status</th>`,
		`<th data-property-key="formula.sizecopy">formula.sizecopy</th>`,
		`<td data-property-key="formula.sizecopy">99</td>`,
		`<td data-property-key="formula.sizecopy">1234</td>`,
		`<a class="internal internal-link" href="./notes/beta">Beta</a>`,
		`<ul class="tags bases-tags"><li><a class="internal internal-link tag-link" href="./tags/alpha">alpha</a></li><li><a class="internal internal-link tag-link" href="./tags/ui">ui</a></li></ul>`,
		`<div class="bases-card"><div class="bases-card-body">`,
		`<span class="bases-card-label">file.basename</span>`,
		`<li class="bases-list-item">`,
		`<span class="bases-list-prop">done</span>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("base html missing %q", want)
		}
	}
	if n := strings.Count(out, `class="bases-view"`); n != 3 {
		t.Errorf("views rendered = %d, want 3", n)
	}
	if n := strings.Count(out, `<tr>`); n != 3 {
		t.Errorf("table rows = %d, want 3 (header + 2 docs)", n)
	}
	// Table is sorted by score DESC: Beta before Alpha.
	if i, j := strings.Index(out, `>Beta</a>`), strings.Index(out, `>Alpha</a>`); i < 0 || j < 0 || i > j {
		t.Errorf("table sort order wrong: beta index %d, alpha index %d", i, j)
	}
	// Cards skip file.name/file.link: 3 property rows per card.
	if n := strings.Count(out, `class="bases-card-row"`); n != 6 {
		t.Errorf("card rows = %d, want 6", n)
	}
	// List skips file.name: one property per item.
	if n := strings.Count(out, `class="bases-list-prop"`); n != 2 {
		t.Errorf("list props = %d, want 2", n)
	}
	if n := strings.Count(out, `class="bases-list-item"`); n != 2 {
		t.Errorf("list items = %d, want 2", n)
	}
	if strings.Contains(out, "bases-empty") {
		t.Error("non-empty views must not render the empty message")
	}

	// Empty result message renders once per view.
	emptyYAML := `
filters: 'file.hasTag("nope")'
views:
  - type: table
    name: T
    order: [file.name]
  - type: cards
    name: C
    order: [file.name]
  - type: list
    name: L
    order: [file.name]
`
	emptyOut, err := s.renderBaseHTML(ep, []byte(emptyYAML))
	if err != nil {
		t.Fatalf("renderBaseHTML empty: %v", err)
	}
	if n := strings.Count(emptyOut, `<div class="bases-empty">No results.</div>`); n != 3 {
		t.Errorf("empty messages = %d, want 3", n)
	}
	if !strings.Contains(emptyOut, `<table class="bases-table"><thead><tr><th data-property-key="file.name">file.name</th>`) {
		t.Error("empty table should still render its header row")
	}

	// Unknown view types fall back to the table renderer.
	unknownOut, err := s.renderBaseHTML(ep, []byte("views:\n  - type: mystery\n    name: M\n    order: [file.name]\n"))
	if err != nil {
		t.Fatalf("unknown view: %v", err)
	}
	for _, want := range []string{`data-view-type="mystery"`, `class="bases-table"`, `data-property-key="file.name"`} {
		if !strings.Contains(unknownOut, want) {
			t.Errorf("unknown view html missing %q", want)
		}
	}

	// Empty YAML renders the default table view.
	defaultOut, err := s.renderBaseHTML(ep, nil)
	if err != nil {
		t.Fatalf("default base: %v", err)
	}
	for _, want := range []string{`data-view-type="table"`, `<h2 class="bases-view-name">Table</h2>`, `data-property-key="file.name"`} {
		if !strings.Contains(defaultOut, want) {
			t.Errorf("default base html missing %q", want)
		}
	}

	// View selection by name.
	selected, err := s.renderBaseHTMLView(ep, []byte(yaml), "cards")
	if err != nil {
		t.Fatalf("select cards: %v", err)
	}
	if n := strings.Count(selected, `class="bases-view"`); n != 1 || !strings.Contains(selected, `data-view-type="cards"`) {
		t.Errorf("selected cards views = %d, html=%q", n, selected)
	}
	selected, _ = s.renderBaseHTMLView(ep, []byte(yaml), "  CARDS ")
	if n := strings.Count(selected, `class="bases-view"`); n != 1 || !strings.Contains(selected, `data-view-type="cards"`) {
		t.Errorf("case-insensitive view selection failed, html=%q", selected)
	}
	selected, _ = s.renderBaseHTMLView(ep, []byte(yaml), "nope")
	if n := strings.Count(selected, `class="bases-view"`); n != 1 || !strings.Contains(selected, `data-view-type="table"`) {
		t.Errorf("unknown view name should fall back to first view, html=%q", selected)
	}

	// Header names and cells.
	bd, err := parseBaseYAML([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ key, want string }{
		{"status", "Status"},
		{"file.name", "Name"},
		{"note.status", "status"},
		{"missing", "missing"},
	} {
		if got := baseHeaderName(tc.key, bd); got != tc.want {
			t.Errorf("baseHeaderName(%q) = %q, want %q", tc.key, got, tc.want)
		}
	}

	ctx := &baseCtx{s: s, pageSlug: ep.Slug, formulas: bd.Formulas, doc: alpha}
	cellCases := []struct{ key, want string }{
		{"file.name", `<a class="internal internal-link" href="./notes/alpha">Alpha</a>`},
		{"file.link", `<a class="internal internal-link" href="./notes/alpha">Alpha</a>`},
		{"file.tags", `<ul class="tags bases-tags"><li><a class="internal internal-link tag-link" href="./tags/alpha">alpha</a></li><li><a class="internal internal-link tag-link" href="./tags/ui">ui</a></li></ul>`},
		{"status", "done"},
		{"due", `<time datetime="2024-03-05T00:00:00Z">2024-03-05</time>`},
		{"flags", `<span class="bases-list-value">x, y</span>`},
		{"formula.sizecopy", "1234"},
		{"missing", ""},
	}
	for _, tc := range cellCases {
		if got := s.baseCell(tc.key, ctx); got != tc.want {
			t.Errorf("baseCell(%q) = %q, want %q", tc.key, got, tc.want)
		}
	}
	if got := ctx.columnValue("file.link"); got != "alpha" {
		t.Errorf("columnValue(file.link) = %v, want alpha", got)
	}
	if v, ok := baseProp(alpha, "STATUS"); !ok || v != "done" {
		t.Errorf("baseProp should match front matter keys case-insensitively, got %v/%v", v, ok)
	}
}

func TestBaseEmbeddedHelpersAndErrors(t *testing.T) {
	s, _, _, _ := widgetsBaseFixture(t)
	valid := "views:\n  - type: list\n    name: Items\n    order: [file.name]\n"

	out := s.renderEmbeddedBase("notes/host", valid)
	if !strings.HasPrefix(out, `<div class="bases-embed">`) || !strings.HasSuffix(out, `</div>`) {
		t.Errorf("embedded base wrapper wrong: %q", out)
	}
	for _, want := range []string{`class="bases-list"`, `data-view-type="list"`} {
		if !strings.Contains(out, want) {
			t.Errorf("embedded base missing %q", want)
		}
	}

	if _, err := s.renderBaseHTML(&ExtraPage{Slug: "host"}, []byte("bad: [")); err == nil {
		t.Error("invalid base YAML should return an error")
	}
	bad := s.renderEmbeddedBase("notes/host", "bad: [")
	if !strings.HasPrefix(bad, `<div class="bases-error">Invalid base: `) {
		t.Errorf("embedded base error html = %q", bad)
	}
	if len(s.Stats.Warnings) == 0 || !strings.Contains(s.Stats.Warnings[len(s.Stats.Warnings)-1], "embedded base on notes/host") {
		t.Errorf("expected embedded base warning, got %v", s.Stats.Warnings)
	}

	ep := &ExtraPage{RelPath: "notes/x.base", Slug: "notes/x", Title: "X", Raw: []byte("views:\n  - type: list\n    name: Items\n")}
	fileOut := s.renderEmbeddedBaseFile("notes/host", ep, "ITEMS")
	if !strings.Contains(fileOut, `class="bases-embed"`) || !strings.Contains(fileOut, `data-view-type="list"`) {
		t.Errorf("embedded base file output = %q", fileOut)
	}
	badFile := s.renderEmbeddedBaseFile("notes/host", &ExtraPage{RelPath: "notes/y.base", Raw: []byte("bad: [")}, "")
	if !strings.HasPrefix(badFile, `<div class="bases-error">Invalid base: `) {
		t.Errorf("bad embedded base file html = %q", badFile)
	}
	if last := s.Stats.Warnings[len(s.Stats.Warnings)-1]; !strings.Contains(last, "embedded base notes/y.base on notes/host") {
		t.Errorf("expected embedded base file warning, got %q", last)
	}
}

// ---- canvas geometry ----

func TestCanvasLayoutGeometryAndPaintOrder(t *testing.T) {
	cf := &canvasFile{Nodes: []canvasNode{
		{ID: "g", Type: "group", X: -100, Y: -50, Width: 300, Height: 200},
		{ID: "t", Type: "text", X: 0, Y: 0, Width: 200, Height: 100},
	}}
	l := layoutCanvas(cf)
	// min=(-100,-50), max=(200,150), padding 32 on each side.
	if l.width != 364 || l.height != 264 {
		t.Errorf("layout size = %vx%v, want 364x264", l.width, l.height)
	}
	if l.offsetX != 132 || l.offsetY != 82 {
		t.Errorf("layout offset = %v,%v, want 132,82", l.offsetX, l.offsetY)
	}
	if got := l.rects["g"]; got != (canvasRect{x: 32, y: 32, w: 300, h: 200}) {
		t.Errorf("group rect = %+v", got)
	}
	if got := l.rects["t"]; got != (canvasRect{x: 132, y: 82, w: 200, h: 100}) {
		t.Errorf("text rect = %+v", got)
	}
	empty := layoutCanvas(&canvasFile{})
	if empty.width != 864 || empty.height != 564 || empty.offsetX != 32 || empty.offsetY != 32 {
		t.Errorf("empty layout = %+v", empty)
	}
	if len(empty.rects) != 0 {
		t.Errorf("empty layout rects = %v", empty.rects)
	}

	rect := canvasRect{x: 10, y: 20, w: 30, h: 40}
	anchors := []struct {
		side         string
		x, y, dx, dy float64
	}{
		{"top", 25, 20, 0, -1},
		{"bottom", 25, 60, 0, 1},
		{"left", 10, 40, -1, 0},
		{"right", 40, 40, 1, 0},
		{"", 40, 40, 1, 0},
		{"weird", 40, 40, 1, 0},
	}
	for _, tc := range anchors {
		x, y, dx, dy := canvasAnchor(rect, tc.side)
		if x != tc.x || y != tc.y || dx != tc.dx || dy != tc.dy {
			t.Errorf("canvasAnchor(%q) = %v,%v,%v,%v, want %v,%v,%v,%v", tc.side, x, y, dx, dy, tc.x, tc.y, tc.dx, tc.dy)
		}
	}

	from := canvasRect{x: 0, y: 0, w: 100, h: 100}
	to := canvasRect{x: 200, y: 0, w: 100, h: 100}
	p := canvasEdgeGeometry(from, to, canvasEdge{FromSide: "right", ToSide: "left"})
	if p.startX != 100 || p.startY != 50 || p.endX != 200 || p.endY != 50 {
		t.Errorf("edge endpoints = %+v", p)
	}
	// dist=100 → handle=35; control points are (135,50) and (165,50).
	if p.c1x != 135 || p.c1y != 50 || p.c2x != 165 || p.c2y != 50 {
		t.Errorf("edge controls = %+v", p)
	}
	if p.labelX != 150 || p.labelY != 50 {
		t.Errorf("edge label midpoint = %v,%v, want 150,50", p.labelX, p.labelY)
	}
	// Short edges keep the minimum handle of 30.
	short := canvasEdgeGeometry(from, from, canvasEdge{})
	if short.c1x != 130 {
		t.Errorf("short edge control = %+v, want c1x=130", short)
	}

	ordered := canvasNodesInPaintOrder([]canvasNode{
		{ID: "t1", Type: "text"},
		{ID: "g1", Type: "group"},
		{ID: "t2", Type: "text"},
		{ID: "g2", Type: "group"},
	})
	var ids []string
	for _, n := range ordered {
		ids = append(ids, n.ID)
	}
	if strings.Join(ids, ",") != "g1,g2,t1,t2" {
		t.Errorf("paint order = %s, want g1,g2,t1,t2", strings.Join(ids, ","))
	}

	if got := fmtNum(math.NaN()); got != "0" {
		t.Errorf("fmtNum(NaN) = %q", got)
	}
	if got := fmtNum(math.Inf(1)); got != "0" {
		t.Errorf("fmtNum(Inf) = %q", got)
	}
	for _, tc := range []struct {
		f    float64
		want string
	}{{0, "0"}, {1, "1"}, {1.5, "1.5"}, {-2.25, "-2.2"}, {100.6, "100.6"}} {
		if got := fmtNum(tc.f); got != tc.want {
			t.Errorf("fmtNum(%v) = %q, want %q", tc.f, got, tc.want)
		}
	}
	if got := fmtDim(100.6); got != "101" {
		t.Errorf("fmtDim(100.6) = %q, want 101", got)
	}
}

func TestCanvasColorAndDecode(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		val   string
		color string
	}{
		{`"1"`, "1", "#fb464c"},
		{`1`, "1", "#fb464c"},
		{`"6"`, "6", "#a882ff"},
		{`"#abc"`, "#abc", "#abc"},
		{`"red"`, "red", ""},
		{`null`, "", ""},
		{`""`, "", ""},
		{`" 2 "`, " 2 ", "#e9973f"},
	} {
		var c canvasColorValue
		if err := c.UnmarshalJSON([]byte(tc.raw)); err != nil {
			t.Errorf("UnmarshalJSON(%s) error: %v", tc.raw, err)
		}
		if string(c) != tc.val || canvasColor(c) != tc.color {
			t.Errorf("color %s = %q/%q, want %q/%q", tc.raw, string(c), canvasColor(c), tc.val, tc.color)
		}
	}

	cf, err := decodeCanvas([]byte(`{"nodes":[{"id":"a","type":"text","x":1,"y":2,"width":3,"height":4,"color":2}],"edges":[{"id":"e","fromNode":"a","toNode":"a"}]}`))
	if err != nil {
		t.Fatalf("decodeCanvas: %v", err)
	}
	if len(cf.Nodes) != 1 || cf.Nodes[0].ID != "a" || cf.Nodes[0].Color != "2" || len(cf.Edges) != 1 {
		t.Errorf("decoded canvas = %+v", cf)
	}
	if _, err := decodeCanvas([]byte("{bad")); err == nil || !strings.HasPrefix(err.Error(), "parse canvas:") {
		t.Errorf("invalid canvas error = %v", err)
	}
}

// ---- canvas rendering ----

func TestCanvasRenderingNodesEdgesAndFiles(t *testing.T) {
	s := widgetsSite(t)
	alpha := widgetsDoc(t, s, "notes/alpha.md", "notes/alpha", "Alpha", "Alpha **body**.", map[string]any{"status": "done"}, []string{"alpha"}, true)
	beta := widgetsDoc(t, s, "notes/beta.md", "notes/beta", "Beta", "Beta **body**.", nil, nil, true)
	_ = alpha
	_ = beta
	widgetsDoc(t, s, "notes/private.md", "notes/private", "Private", "secret", nil, nil, false)

	extra := &ExtraPage{RelPath: "refs/data.base", Slug: "refs/data", Title: "Data", Raw: []byte("views: []")}
	s.ExtraPages = append(s.ExtraPages, extra)
	s.extraByPath[normalizeRel(extra.RelPath)] = extra
	s.extraByBase[normalizeName("data.base")] = []*ExtraPage{extra}
	s.extraByNoExt[normalizeName("data")] = []*ExtraPage{extra}
	for rel := range map[string]bool{
		"images/pic.png": true, "media/snd.mp3": true, "media/clip.mp4": true,
		"docs/file.pdf": true, "misc/raw.txt": true,
	} {
		s.AssetByPath[rel] = rel
		s.AssetByBase[normalizeName(path.Base(rel))] = []string{rel}
	}

	canvasRaw := `{
	  "nodes": [
	    {"id":"g","type":"group","label":"Group <&>","x":-100,"y":-50,"width":300,"height":200,"color":"4"},
	    {"id":"t","type":"text","text":"Hello **canvas** [[alpha]] #ui","x":0,"y":0,"width":200,"height":100,"color":"#ff0000"},
	    {"id":"f","type":"file","file":"notes/alpha.md","x":300,"y":0,"width":250,"height":150},
	    {"id":"f2","type":"file","file":"notes%2Fbeta.md","x":300,"y":200,"width":250,"height":150,"color":"1"},
	    {"id":"priv","type":"file","file":"private.md","x":0,"y":300,"width":100,"height":100,"color":"7"},
	    {"id":"b","type":"file","file":"data.base","x":600,"y":0,"width":100,"height":100,"color":"null"},
	    {"id":"img","type":"file","file":"pic.png","x":600,"y":100,"width":100,"height":100},
	    {"id":"snd","type":"file","file":"snd.mp3","x":600,"y":200,"width":100,"height":100},
	    {"id":"clip","type":"file","file":"clip.mp4","x":600,"y":300,"width":100,"height":100},
	    {"id":"pdf","type":"file","file":"file.pdf","x":600,"y":400,"width":100,"height":100},
	    {"id":"raw","type":"file","file":"raw.txt","x":600,"y":500,"width":100,"height":100},
	    {"id":"broken","type":"file","file":"missing.md","x":0,"y":600,"width":100,"height":100},
	    {"id":"emptyfile","type":"file","file":"  ","x":0,"y":700,"width":100,"height":100},
	    {"id":"link","type":"link","url":"https://example.com/?a=1&b=<2>","x":0,"y":800,"width":100,"height":100},
	    {"id":"weird","type":"mystery","x":0,"y":900,"width":100,"height":100},
	    {"id":"numcolor","type":"text","text":"colored","x":0,"y":1000,"width":100,"height":100,"color":2}
	  ],
	  "edges": [
	    {"id":"e1","fromNode":"t","toNode":"f","fromSide":"right","toSide":"left","fromEnd":"arrow","toEnd":"arrow","label":"edge <&>","color":"3"},
	    {"id":"e2","fromNode":"t","toNode":"f","fromSide":"top","toSide":"bottom","fromEnd":"none","toEnd":"none"},
	    {"id":"e5","fromNode":"nope","toNode":"f"},
	    {"id":"e6","fromNode":"t","toNode":"nope"},
	    {"id":"e7","fromNode":"t","toNode":"t","label":"self"}
	  ]
	}`
	ep := &ExtraPage{RelPath: "notes/board.canvas", Slug: "host", Title: "Board", Raw: []byte(canvasRaw)}
	out, err := s.renderCanvasPage(ep)
	if err != nil {
		t.Fatalf("renderCanvasPage: %v", err)
	}

	// Layout: min=(-100,-50), max=(700,1100) → 864x1214.
	for _, want := range []string{
		`<div class="canvas-page" data-quartz-plugin="canvas-page">`,
		`data-width="864" data-height="1214"`,
		`class="canvas-zoom-in"`, `class="canvas-zoom-out"`, `class="canvas-reset-view"`, `class="canvas-fullscreen-toggle"`,
		`class="canvas-edges"`, `marker id="canvas-arrow"`,
		`<div class="canvas-nodes">`,
		`style="left:132px;top:82px;width:200px;height:100px;--canvas-node-color:#ff0000;"`,
		`data-node-id="link"`,
		`href="https://example.com/?a=1&amp;b=&lt;2&gt;"`,
		`<div class="canvas-node-label">Group &lt;&amp;&gt;</div>`,
		`class="canvas-node canvas-node-mystery"`,
		`Hello <strong>canvas</strong>`,
		`href="./notes/alpha"`,
		`tags/ui`,
		`class="canvas-file-label"><a class="internal internal-link" href="./notes/alpha">Alpha</a>`,
		`<div class="canvas-embed-content">`,
		`<strong>body</strong>`,
		`class="canvas-file-label"><a class="internal internal-link" href="./notes/beta">Beta</a>`,
		`<span class="internal internal-link broken">Private</span>`,
		`class="canvas-file-label"><a class="internal internal-link" href="./refs/data">Data</a>`,
		`class="canvas-node-content canvas-node-image"><img src="./images/pic.png" alt="pic.png" loading="lazy"></div>`,
		`<audio controls src="./media/snd.mp3"></audio>`,
		`<video controls src="./media/clip.mp4"></video>`,
		`<iframe class="pdf" src="./docs/file.pdf" loading="lazy"></iframe>`,
		`<a class="internal internal-link" href="./misc/raw.txt">raw.txt</a>`,
		`<span class="internal internal-link broken">missing.md</span>`,
		`--canvas-node-color:#e9973f;`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("canvas html missing %q", want)
		}
	}
	// Unknown palette token ("7") produces no color customization.
	if strings.Contains(out, `--canvas-node-color:#;`) {
		t.Error("unexpected empty color customization")
	}

	// Edge count: e1, e2, e7 render; edges with missing endpoints are skipped.
	if n := strings.Count(out, `<path class="canvas-edge"`); n != 3 {
		t.Errorf("rendered edges = %d, want 3", n)
	}
	if n := strings.Count(out, `class="canvas-edge-label"`); n != 2 {
		t.Errorf("edge labels = %d, want 2", n)
	}
	if !strings.Contains(out, `edge &lt;&amp;&gt;`) {
		t.Error("edge label was not HTML-escaped")
	}
	// e1 has both arrow ends and a color; e2/e7 have neither end marker.
	if n := strings.Count(out, `marker-start="url(#canvas-arrow)"`); n != 1 {
		t.Errorf("marker-start count = %d, want 1", n)
	}
	if n := strings.Count(out, `marker-end="url(#canvas-arrow)"`); n != 1 {
		t.Errorf("marker-end count = %d, want 1", n)
	}
	if n := strings.Count(out, `style="stroke:#e0de71"`); n != 1 {
		t.Errorf("colored edge count = %d, want 1", n)
	}

	// Groups render before other nodes.
	if gi, ti := strings.Index(out, `data-node-id="g"`), strings.Index(out, `data-node-id="t"`); gi < 0 || ti < 0 || gi > ti {
		t.Errorf("group should render before text node: group index %d, text index %d", gi, ti)
	}

	// extraEdges and referenced assets collected by file nodes.
	edges := map[[2]string]bool{}
	for _, e := range s.extraEdges {
		edges[e] = true
	}
	for _, want := range [][2]string{{"host", "notes/alpha"}, {"host", "notes/beta"}, {"host", "refs/data"}} {
		if !edges[want] {
			t.Errorf("missing extra edge %v in %v", want, s.extraEdges)
		}
	}
	if edges[[2]string{"host", "notes/private"}] {
		t.Error("unpublished note must not add an extra edge")
	}
	for _, want := range []string{"images/pic.png", "media/snd.mp3", "media/clip.mp4", "docs/file.pdf", "misc/raw.txt"} {
		if !s.ReferencedAssets[want] {
			t.Errorf("asset %s was not marked referenced", want)
		}
	}

	if n := strings.Count(out, `data-node-id="`); n != 16 {
		t.Errorf("rendered nodes = %d, want 16", n)
	}
}

func TestCanvasRenderingEmptyAndNoEdges(t *testing.T) {
	s := widgetsSite(t)
	out, err := s.renderCanvasPage(&ExtraPage{RelPath: "x.canvas", Slug: "x", Raw: []byte("{}")})
	if err != nil {
		t.Fatalf("empty canvas: %v", err)
	}
	if !strings.Contains(out, `data-width="864" data-height="564"`) {
		t.Errorf("empty canvas dimensions wrong: %q", out)
	}
	if strings.Contains(out, `class="canvas-edges"`) {
		t.Error("canvas without edges must not render the edge SVG")
	}
	if !strings.Contains(out, `<div class="canvas-nodes"></div>`) {
		t.Errorf("empty canvas nodes container missing: %q", out)
	}

	if out, err := s.renderCanvasPage(&ExtraPage{RelPath: "x.canvas", Slug: "x", Raw: []byte("{bad")}); err == nil || out != "" {
		t.Errorf("invalid canvas should return an error and no HTML, got %q / %v", out, err)
	}
}
