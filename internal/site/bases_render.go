package site

// Bases HTML rendering: page/embed entry points, per-document cells and the
// table/cards/list view renderers. New view types can be added to
// baseViewRenderers without touching the page shell.

import (
	stdhtml "html"
	"strconv"
	"strings"
	"time"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
)

const (
	basePageOpen   = `<div class="bases-page">`
	baseViewsOpen  = `<div class="bases-view-container">`
	baseViewsClose = `</div></div>`
	baseEmptyHTML  = `<div class="bases-empty">No results.</div>`
)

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
		return baseErrorHTML(err)
	}
	return `<div class="bases-embed">` + out + `</div>`
}

// renderEmbeddedBaseFile renders ![[File.base]] / ![[File.base#View]].
func (s *Site) renderEmbeddedBaseFile(pageSlug string, ep *ExtraPage, viewName string) string {
	out, err := s.renderBaseHTMLView(&ExtraPage{Slug: pageSlug}, ep.Raw, viewName)
	if err != nil {
		s.warnf("embedded base %s on %s: %v", ep.RelPath, pageSlug, err)
		return baseErrorHTML(err)
	}
	return `<div class="bases-embed">` + out + `</div>`
}

func baseErrorHTML(err error) string {
	return `<div class="bases-error">Invalid base: ` + stdhtml.EscapeString(err.Error()) + `</div>`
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
	var b strings.Builder
	b.WriteString(basePageOpen)
	// Multiple views get a tab bar; only the first panel is visible until the
	// front-end switches tabs. A single view (or a #View-selected embed) keeps
	// the plain shell without tabs or hidden panels.
	if len(views) > 1 {
		b.WriteString(`<div class="bases-tabs" role="tablist" aria-label="Views">`)
		for i, view := range views {
			label := baseViewTabLabel(view, i)
			if i == 0 {
				b.WriteString(`<button type="button" class="bases-tab is-active" role="tab" aria-selected="true" data-bases-tab="` + strconv.Itoa(i) + `">` + stdhtml.EscapeString(label) + `</button>`)
				continue
			}
			b.WriteString(`<button type="button" class="bases-tab" role="tab" aria-selected="false" data-bases-tab="` + strconv.Itoa(i) + `">` + stdhtml.EscapeString(label) + `</button>`)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(baseViewsOpen)
	multi := len(views) > 1
	for i, view := range views {
		r.renderView(&b, view, i, multi && i > 0)
	}
	b.WriteString(baseViewsClose)
	return b.String(), nil
}

// baseViewTabLabel returns the tab caption for a view: its name, falling back
// to "View N" (1-based) when unnamed.
func baseViewTabLabel(view baseView, idx int) string {
	if strings.TrimSpace(view.Name) != "" {
		return view.Name
	}
	return "View " + strconv.Itoa(idx+1)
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

func (r *basePageRenderer) renderView(b *strings.Builder, view baseView, panel int, hidden bool) {
	rows := r.site.baseRows(r.site.Published, r.def, view)
	b.WriteString(`<section class="bases-view" data-bases-panel="` + strconv.Itoa(panel) + `" data-view-type="` + stdhtml.EscapeString(view.Type) + `" role="tabpanel"`)
	if hidden {
		b.WriteString(` hidden`)
	}
	b.WriteString(`>`)
	if view.Name != "" {
		b.WriteString(`<h2 class="bases-view-name">` + stdhtml.EscapeString(view.Name) + `</h2>`)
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
	return &baseCtx{s: r.site, ep: r.page, formulas: r.def.Formulas, doc: doc}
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

func writeBaseEmpty(b *strings.Builder, rows []*ofm.Doc) {
	if len(rows) == 0 {
		b.WriteString(baseEmptyHTML)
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
			b.WriteString(`<td data-property-key="` + stdhtml.EscapeString(key) + `">` + r.site.baseCell(key, d, ctx) + `</td>`)
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</tbody></table></div>`)
	writeBaseEmpty(b, rows)
}

func renderBaseCardsView(r *basePageRenderer, b *strings.Builder, view baseView, rows []*ofm.Doc) {
	order := baseViewOrder(view)
	b.WriteString(`<div class="bases-cards">`)
	for _, d := range rows {
		ctx := r.docCtx(d)
		b.WriteString(`<div class="bases-card"><div class="bases-card-body">`)
		b.WriteString(`<a class="bases-card-link internal internal-link" href="` + stdhtml.EscapeString(slug.PageHref(r.page.Slug, d.Slug)) + `"><div class="bases-card-title">` + stdhtml.EscapeString(d.Title) + `</div></a>`)
		for _, key := range order {
			if !isBaseSummaryColumn(key) {
				continue
			}
			b.WriteString(`<div class="bases-card-row"><span class="bases-card-label">` + stdhtml.EscapeString(r.header(key)) + `</span><div class="bases-card-value">` + r.site.baseCell(key, d, ctx) + `</div></div>`)
		}
		b.WriteString(`</div></div>`)
	}
	b.WriteString(`</div>`)
	writeBaseEmpty(b, rows)
}

func renderBaseListView(r *basePageRenderer, b *strings.Builder, view baseView, rows []*ofm.Doc) {
	order := baseViewOrder(view)
	b.WriteString(`<ul class="bases-list">`)
	for _, d := range rows {
		ctx := r.docCtx(d)
		b.WriteString(`<li class="bases-list-item"><a class="internal internal-link" href="` + stdhtml.EscapeString(slug.PageHref(r.page.Slug, d.Slug)) + `">` + stdhtml.EscapeString(d.Title) + `</a>`)
		for _, key := range order {
			if !isBaseSummaryColumn(key) {
				continue
			}
			b.WriteString(`<span class="bases-list-prop">` + r.site.baseCell(key, d, ctx) + `</span>`)
		}
		b.WriteString(`</li>`)
	}
	b.WriteString(`</ul>`)
	writeBaseEmpty(b, rows)
}

// baseCell renders one value of a row. file.name/file.link render a page link
// and file.tags a tag list; everything else falls back to columnValue.
func (s *Site) baseCell(key string, doc *ofm.Doc, ctx *baseCtx) string {
	switch key {
	case "file.name", "file.link":
		href := slug.PageHref(ctx.ep.Slug, doc.Slug)
		return `<a class="internal internal-link" href="` + stdhtml.EscapeString(href) + `">` + stdhtml.EscapeString(doc.Title) + `</a>`
	case "file.tags":
		return baseTagsCell(ctx.ep.Slug, doc.Tags)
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
