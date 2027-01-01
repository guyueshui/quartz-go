package site

// Bases HTML rendering: page/embed entry points, per-document cells and the
// table/cards/list view renderers. New view types can be added to
// baseViewRenderers without touching the page shell.

import (
	stdhtml "html"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
)

// baseInstanceSeq gives every rendered base (page or embed) a unique id
// prefix so tab/panel ARIA relationships stay unambiguous when several bases
// appear on one page.
var baseInstanceSeq atomic.Uint64

const (
	basePageOpen   = `<div class="bases-page">`
	baseViewsOpen  = `<div class="bases-view-container">`
	baseViewsClose = `</div></div>`
)

// baseEmptyHTML is the placeholder shown when a Base view matches no notes.
func baseEmptyHTML(ui UIText) string {
	return `<div class="bases-empty">` + stdhtml.EscapeString(ui.NoResults) + `</div>`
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
		return s.baseErrorHTML(err)
	}
	return `<div class="bases-embed">` + out + `</div>`
}

// renderEmbeddedBaseFile renders ![[File.base]] / ![[File.base#View]].
func (s *Site) renderEmbeddedBaseFile(pageSlug string, ep *ExtraPage, viewName string) string {
	out, err := s.renderBaseHTMLView(&ExtraPage{Slug: pageSlug}, ep.Raw, viewName)
	if err != nil {
		s.warnf("embedded base %s on %s: %v", ep.RelPath, pageSlug, err)
		return s.baseErrorHTML(err)
	}
	return `<div class="bases-embed">` + out + `</div>`
}

func (s *Site) baseErrorHTML(err error) string {
	return `<div class="bases-error">` + stdhtml.EscapeString(s.ui().InvalidBase) +
		stdhtml.EscapeString(err.Error()) + `</div>`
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
	bd, err := parseBaseYAML(raw)
	if err != nil {
		return "", err
	}
	r := &basePageRenderer{site: s, page: ep, def: bd}
	views := bd.selectViews(viewName)
	inst := baseInstanceSeq.Add(1)
	// Multiple views get a tab bar; only the first panel is visible until the
	// front-end switches tabs. A single view (or a #View-selected embed) keeps
	// the plain shell without tabs or hidden panels.
	multi := len(views) > 1
	var b strings.Builder
	b.WriteString(basePageOpen)
	if multi {
		r.writeBaseTabs(&b, views, inst)
	}
	b.WriteString(baseViewsOpen)
	// Panels only carry ARIA ids when a tab bar exists to reference them.
	panelInst := uint64(0)
	if multi {
		panelInst = inst
	}
	for i, view := range views {
		r.renderView(&b, view, i, multi && i > 0, panelInst)
	}
	b.WriteString(baseViewsClose)
	return b.String(), nil
}

// basePanelID builds the shared "<instance>-<index>" suffix that ties a tab
// button to its panel ("bases-tab-<id>" / "bases-panel-<id>").
func basePanelID(inst uint64, idx int) string {
	return strconv.FormatUint(inst, 10) + "-" + strconv.Itoa(idx)
}

// writeBaseTabs renders the tab bar of a multi-view base. The first tab is
// active and is the only one in the tab order; the front-end updates the
// selected tab and panel visibility on click.
func (r *basePageRenderer) writeBaseTabs(b *strings.Builder, views []baseView, inst uint64) {
	ui := r.site.ui()
	b.WriteString(`<div class="bases-tabs" role="tablist" aria-orientation="horizontal" aria-label="` + stdhtml.EscapeString(ui.Views) + `">`)
	for i, view := range views {
		id := basePanelID(inst, i)
		active := i == 0
		selected, tabindex := "false", "-1"
		if active {
			selected, tabindex = "true", "0"
		}
		activeClass := ""
		if active {
			activeClass = ` is-active`
		}
		label := baseViewTabLabel(ui, view, i)
		b.WriteString(`<button type="button" class="bases-tab` + activeClass +
			`" id="bases-tab-` + id + `" role="tab" aria-controls="bases-panel-` + id +
			`" aria-selected="` + selected + `" tabindex="` + tabindex + `" data-bases-tab="` + strconv.Itoa(i) + `">` +
			stdhtml.EscapeString(label) + `</button>`)
	}
	b.WriteString(`</div>`)
}

// baseViewTabLabel returns the tab caption for a view: its name, falling back
// to "View N" (1-based) when unnamed.
func baseViewTabLabel(ui UIText, view baseView, idx int) string {
	if strings.TrimSpace(view.Name) != "" {
		if view.NameImplicit {
			if label := ui.ViewTypeName(view.Type); label != "" {
				return label
			}
		}
		return view.Name
	}
	return ui.ViewName(idx + 1)
}

// baseViewTitle is the heading shown inside a view panel, matching the tab
// caption (an explicit name, a localized implicit name, or "View N").
func (r *basePageRenderer) baseViewTitle(view baseView, idx int) string {
	return baseViewTabLabel(r.site.ui(), view, idx)
}

// basePageRenderer holds the state shared by all views of one rendered base.
type basePageRenderer struct {
	site *Site
	page *ExtraPage
	def  *baseDef
}

// viewRenderer renders the body of one view (without the section wrapper).
type viewRenderer func(r *basePageRenderer, b *strings.Builder, view baseView, rows []*ofm.Doc)

var baseViewRenderers = map[string]viewRenderer{
	"table": renderBaseTableView,
	"cards": renderBaseCardsView,
	"list":  renderBaseListView,
}

func (r *basePageRenderer) renderView(b *strings.Builder, view baseView, panel int, hidden bool, inst uint64) {
	rows := r.site.baseRows(r.site.Published, r.def, view)
	b.WriteString(`<section class="bases-view" data-bases-panel="` + strconv.Itoa(panel) +
		`" data-view-type="` + stdhtml.EscapeString(view.Type) + `"`)
	if inst != 0 {
		// Only multi-view bases have a tab bar; a single-view base has no tab
		// to label its panel, so it stays a plain section.
		n := basePanelID(inst, panel)
		b.WriteString(` id="bases-panel-` + n + `" aria-labelledby="bases-tab-` + n + `" role="tabpanel"`)
	}
	if hidden {
		b.WriteString(` hidden`)
	}
	b.WriteString(`>`)
	if label := r.baseViewTitle(view, panel); label != "" {
		b.WriteString(`<h2 class="bases-view-name">` + stdhtml.EscapeString(label) + `</h2>`)
	}
	render := baseViewRenderers[view.Type]
	if render == nil {
		render = renderBaseTableView
	}
	render(r, b, view, rows)
	b.WriteString(`</section>`)
}

// docCtx returns the evaluation context for one row of this base.
func (r *basePageRenderer) docCtx(doc *ofm.Doc) *baseCtx {
	return &baseCtx{s: r.site, pageSlug: r.page.Slug, formulas: r.def.Formulas, doc: doc}
}

func (r *basePageRenderer) header(key string) string {
	return baseHeaderName(key, r.def)
}

// baseViewOrder returns the configured view order, defaulting to the file name.
func baseViewOrder(view baseView) []string {
	if len(view.Order) == 0 {
		return []string{"file.name"}
	}
	return view.Order
}

// isBaseSummaryColumn reports whether a column is shown as a property in the
// cards/list views; file links are already represented by the item title.
func isBaseSummaryColumn(key string) bool {
	return key != "file.name" && key != "file.link"
}

func writeBaseEmpty(r *basePageRenderer, b *strings.Builder, rows []*ofm.Doc) {
	if len(rows) == 0 {
		b.WriteString(baseEmptyHTML(r.site.ui()))
	}
}

func renderBaseTableView(r *basePageRenderer, b *strings.Builder, view baseView, rows []*ofm.Doc) {
	order := baseViewOrder(view)
	b.WriteString(`<div class="bases-table-container"><table class="bases-table"><thead><tr>`)
	for _, key := range order {
		b.WriteString(`<th data-property-key="` + stdhtml.EscapeString(key) + `">` + stdhtml.EscapeString(r.header(key)) + `</th>`)
	}
	b.WriteString(`</tr></thead><tbody>`)
	for _, d := range rows {
		ctx := r.docCtx(d)
		b.WriteString(`<tr>`)
		for _, key := range order {
			b.WriteString(`<td data-property-key="` + stdhtml.EscapeString(key) + `">` + r.site.baseCell(key, ctx) + `</td>`)
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</tbody></table></div>`)
	writeBaseEmpty(r, b, rows)
}

func renderBaseCardsView(r *basePageRenderer, b *strings.Builder, view baseView, rows []*ofm.Doc) {
	order := baseViewOrder(view)
	b.WriteString(`<div class="bases-cards">`)
	for _, d := range rows {
		b.WriteString(`<div class="bases-card"><div class="bases-card-body">`)
		b.WriteString(`<a class="bases-card-link internal internal-link" href="` + stdhtml.EscapeString(slug.PageHref(r.page.Slug, d.Slug)) + `"><div class="bases-card-title">` + stdhtml.EscapeString(d.Title) + `</div></a>`)
		for _, c := range r.baseSummaryCells(d, order) {
			b.WriteString(`<div class="bases-card-row"><span class="bases-card-label">` + stdhtml.EscapeString(c.header) + `</span><div class="bases-card-value">` + c.html + `</div></div>`)
		}
		b.WriteString(`</div></div>`)
	}
	b.WriteString(`</div>`)
	writeBaseEmpty(r, b, rows)
}

func renderBaseListView(r *basePageRenderer, b *strings.Builder, view baseView, rows []*ofm.Doc) {
	order := baseViewOrder(view)
	b.WriteString(`<ul class="bases-list">`)
	for _, d := range rows {
		b.WriteString(`<li class="bases-list-item"><a class="internal internal-link" href="` + stdhtml.EscapeString(slug.PageHref(r.page.Slug, d.Slug)) + `">` + stdhtml.EscapeString(d.Title) + `</a>`)
		for _, c := range r.baseSummaryCells(d, order) {
			b.WriteString(`<span class="bases-list-prop">` + c.html + `</span>`)
		}
		b.WriteString(`</li>`)
	}
	b.WriteString(`</ul>`)
	writeBaseEmpty(r, b, rows)
}

// baseSummaryCell is one property row rendered by the cards and list views.
type baseSummaryCell struct {
	header string
	html   string
}

// baseSummaryCells renders the per-row property values shared by the cards
// and list views, skipping the file columns already shown as the item title.
func (r *basePageRenderer) baseSummaryCells(d *ofm.Doc, order []string) []baseSummaryCell {
	var cells []baseSummaryCell
	ctx := r.docCtx(d)
	for _, key := range order {
		if !isBaseSummaryColumn(key) {
			continue
		}
		cells = append(cells, baseSummaryCell{header: r.header(key), html: r.site.baseCell(key, ctx)})
	}
	return cells
}

// baseCell renders one value of a row. file.name/file.link render a page link
// and file.tags a tag list; everything else falls back to columnValue.
func (s *Site) baseCell(key string, ctx *baseCtx) string {
	doc := ctx.doc
	switch key {
	case "file.name", "file.link":
		href := slug.PageHref(ctx.pageSlug, doc.Slug)
		return `<a class="internal internal-link" href="` + stdhtml.EscapeString(href) + `">` + stdhtml.EscapeString(doc.Title) + `</a>`
	case "file.tags":
		return baseTagsCell(ctx.pageSlug, doc.Tags)
	}
	return baseValueHTML(ctx.columnValue(key))
}

// baseValueHTML renders a plain (non-link) cell value: array values in a
// list-value span, non-zero timestamps as <time>, everything else as escaped
// text.
func baseValueHTML(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case []string:
		return baseListValueHTML(strings.Join(x, ", "))
	case []any:
		return baseListValueHTML(baseToString(x))
	case time.Time:
		if x.IsZero() {
			return ""
		}
		return `<time datetime="` + x.UTC().Format(time.RFC3339) + `">` + x.Format("2006-01-02") + `</time>`
	}
	return stdhtml.EscapeString(baseToString(v))
}

func baseListValueHTML(text string) string {
	return `<span class="bases-list-value">` + stdhtml.EscapeString(text) + `</span>`
}

func baseTagsCell(pageSlug string, tags []string) string {
	var b strings.Builder
	b.WriteString(`<ul class="tags bases-tags">`)
	for _, t := range tags {
		b.WriteString(`<li><a class="internal internal-link tag-link" href="`)
		b.WriteString(stdhtml.EscapeString(slug.PageHref(pageSlug, "tags/"+slug.TagSlug(t))))
		b.WriteString(`">`)
		b.WriteString(stdhtml.EscapeString(t))
		b.WriteString(`</a></li>`)
	}
	b.WriteString(`</ul>`)
	return b.String()
}

func baseHeaderName(key string, bd *baseDef) string {
	if dn, ok := bd.Properties[key]; ok && dn != "" {
		return dn
	}
	return strings.TrimPrefix(key, "note.")
}
