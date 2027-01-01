package site

// Canvas HTML rendering: page shell (controls/viewport), edge SVG, nodes and
// file-node resolution.

import (
	"bytes"
	stdhtml "html"
	"net/url"
	"path"
	"strings"

	"github.com/yuin/goldmark/ast"
	ghtml "github.com/yuin/goldmark/renderer/html"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
)

const canvasZoomInSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"></circle><line x1="21" y1="21" x2="16.65" y2="16.65"></line><line x1="11" y1="8" x2="11" y2="14"></line><line x1="8" y1="11" x2="14" y2="11"></line></svg>`
const canvasZoomOutSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"></circle><line x1="21" y1="21" x2="16.65" y2="16.65"></line><line x1="8" y1="11" x2="14" y2="11"></line></svg>`
const canvasResetSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"></path><path d="M3 3v5h5"></path></svg>`
const canvasFullscreenSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 3H5a2 2 0 0 0-2 2v3"></path><path d="M21 8V5a2 2 0 0 0-2-2h-3"></path><path d="M3 16v3a2 2 0 0 0 2 2h3"></path><path d="M16 21h3a2 2 0 0 0 2-2v-3"></path></svg>`

const canvasEdgeMarkerDefs = `<defs><marker id="canvas-arrow" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 0 L10 5 L0 10 z" fill="context-stroke"></path></marker></defs>`

// canvasControlsHTML builds the zoom/reset/fullscreen control bar using
// localized accessible names.
func canvasControlsHTML(ui UIText) string {
	return `<div class="canvas-controls"><div class="canvas-zoom-group">` +
		`<button class="canvas-zoom-in" type="button" aria-label="` + stdhtml.EscapeString(ui.ZoomIn) + `">` + canvasZoomInSVG + `</button>` +
		`<button class="canvas-zoom-out" type="button" aria-label="` + stdhtml.EscapeString(ui.ZoomOut) + `">` + canvasZoomOutSVG + `</button></div>` +
		`<button class="canvas-reset-view" type="button" aria-label="` + stdhtml.EscapeString(ui.ResetView) + `">` + canvasResetSVG + `</button>` +
		`<button class="canvas-fullscreen-toggle" type="button" aria-label="` + stdhtml.EscapeString(ui.ToggleFullscreen) + `">` + canvasFullscreenSVG + `</button>` +
		`</div><div class="canvas-viewport">`
}

const emptyCanvasNodeContent = `<div class="canvas-node-content"></div>`

// Classes for the anchor a canvas link node renders. Broken and unpublished
// targets render as non-clickable spans, matching markdown link resolution.
const (
	canvasLinkInternal    = "internal internal-link"
	canvasLinkExternal    = "external external-link"
	canvasLinkAsset       = "internal internal-link asset"
	canvasLinkBroken      = "internal internal-link broken"
	canvasLinkUnpublished = "internal internal-link unpublished"
)

// renderCanvasPage renders a .canvas file into the same static page shell
// used for notes. Coordinates are normalised so the content starts at a small
// padding; the client script fits the viewport to the container.
func (s *Site) renderCanvasPage(ep *ExtraPage) (string, error) {
	cf, err := decodeCanvas(ep.Raw)
	if err != nil {
		return "", err
	}
	layout := layoutCanvas(cf)
	ordered := canvasNodesInPaintOrder(cf.Nodes)
	sess := ofm.NewRenderSession()
	// Render the markdown-bearing nodes first, in the same order they appear in
	// the final DOM, so their heading ids (de-duplicated across the whole
	// canvas page by the shared session) are known before same-page link nodes
	// resolve against them.
	rendered := make([]string, len(ordered))
	var headings []ofm.Heading
	for i, n := range ordered {
		switch strings.ToLower(n.Type) {
		case "text":
			rendered[i] = s.renderCanvasMarkdown(ep, n.Text, sess)
		case "file":
			rendered[i] = s.canvasFileNodeHTML(ep, n, sess)
		default:
			continue
		}
		headings = append(headings, ofm.HeadingElements(rendered[i])...)
	}
	anchorDoc := &ofm.Doc{RelPath: ep.RelPath, Slug: ep.Slug, Headings: headings}
	var b strings.Builder
	b.WriteString(`<div class="canvas-page" data-quartz-plugin="canvas-page"><div class="canvas-container" role="region" aria-label="` + stdhtml.EscapeString(s.ui().Canvas) + `" tabindex="0" data-enable-interaction="true" data-min-zoom="0.1" data-max-zoom="5" data-width="`)
	b.WriteString(fmtDim(layout.width) + `" data-height="` + fmtDim(layout.height) + `">`)
	b.WriteString(canvasControlsHTML(s.ui()))
	// Edges first (behind nodes inside the viewport).
	if len(cf.Edges) > 0 {
		writeCanvasEdges(&b, cf.Edges, layout)
	}
	b.WriteString(`<div class="canvas-nodes">`)
	for i, n := range ordered {
		s.writeCanvasNode(&b, ep, n, layout, anchorDoc, rendered[i])
	}
	b.WriteString(`</div></div></div></div>`)
	return b.String(), nil
}

// writeCanvasEdges writes the edge SVG layer. Edges referencing missing nodes
// are skipped.
func writeCanvasEdges(b *strings.Builder, edges []canvasEdge, layout canvasLayout) {
	w, h := fmtDim(layout.width), fmtDim(layout.height)
	b.WriteString(`<svg class="canvas-edges" width="` + w + `" height="` + h + `" viewBox="0 0 ` + w + ` ` + h + `">` + canvasEdgeMarkerDefs)
	for _, e := range edges {
		fr, okA := layout.rects[e.FromNode]
		to, okB := layout.rects[e.ToNode]
		if !okA || !okB {
			continue
		}
		p := canvasEdgeGeometry(fr, to, e)
		b.WriteString(`<path class="canvas-edge" d="M `)
		b.WriteString(fmtNum(p.startX) + " " + fmtNum(p.startY) + " C " + fmtNum(p.c1x) + " " + fmtNum(p.c1y) + ", " + fmtNum(p.c2x) + " " + fmtNum(p.c2y) + ", " + fmtNum(p.endX) + " " + fmtNum(p.endY))
		b.WriteString(`"`)
		if e.FromEnd != "" && e.FromEnd != "none" {
			b.WriteString(` marker-start="url(#canvas-arrow)"`)
		}
		if e.ToEnd != "" && e.ToEnd != "none" {
			b.WriteString(` marker-end="url(#canvas-arrow)"`)
		}
		if c := canvasColor(e.Color); c != "" {
			b.WriteString(` style="stroke:` + c + `"`)
		}
		b.WriteString(`></path>`)
		if e.Label != "" {
			b.WriteString(`<text class="canvas-edge-label" x="` + fmtNum(p.labelX) + `" y="` + fmtNum(p.labelY) + `">` + stdhtml.EscapeString(e.Label) + `</text>`)
		}
	}
	b.WriteString(`</svg>`)
}

func (s *Site) writeCanvasNode(b *strings.Builder, ep *ExtraPage, n canvasNode, layout canvasLayout, anchorDoc *ofm.Doc, rendered string) {
	class := "canvas-node canvas-node-" + strings.ToLower(n.Type)
	if n.Type == "group" {
		class += " canvas-node-group"
	}
	style := "left:" + fmtNum(n.X+layout.offsetX) + "px;top:" + fmtNum(n.Y+layout.offsetY) + "px;width:" + fmtNum(n.Width) + "px;height:" + fmtNum(n.Height) + "px;"
	if c := canvasColor(n.Color); c != "" {
		style += "--canvas-node-color:" + c + ";"
	}
	b.WriteString(`<div class="` + class + `" style="` + style + `" data-node-id="` + stdhtml.EscapeString(n.ID) + `">`)
	switch strings.ToLower(n.Type) {
	case "group":
		if n.Label != "" {
			b.WriteString(`<div class="canvas-node-label">` + stdhtml.EscapeString(n.Label) + `</div>`)
		}
	case "text":
		b.WriteString(`<div class="canvas-node-content markdown-preview-view markdown-rendered">`)
		b.WriteString(rendered)
		b.WriteString(`</div>`)
	case "file":
		b.WriteString(rendered)
	case "link":
		b.WriteString(s.canvasLinkNodeHTML(ep, n.URL, anchorDoc))
	default:
		b.WriteString(emptyCanvasNodeContent)
	}
	b.WriteString(`</div>`)
}

// renderCanvasMarkdown renders the markdown inside a text node, resolving
// wikilinks/tags against the vault just like a note.
func (s *Site) renderCanvasMarkdown(ep *ExtraPage, text string, sess *ofm.RenderSession) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	doc, _ := s.Engine.ParseDoc(ep.RelPath, []byte(text))
	doc.RelPath = ep.RelPath
	doc.Slug = ep.Slug
	s.resolveDocAST(doc)
	out, err := s.renderDocContentInSession(doc, ep.Slug, sess)
	if err != nil {
		return stdhtml.EscapeString(text)
	}
	return string(out)
}

// canvasFileNodeHTML renders an Obsidian canvas file node: image/audio/video
// embeds for media, embedded note content for markdown (restricted to Subpath
// when present), or a link otherwise.
func (s *Site) canvasFileNodeHTML(ep *ExtraPage, n canvasNode, sess *ofm.RenderSession) string {
	file := canvasNodeFile(n.File)
	if file == "" {
		return emptyCanvasNodeContent
	}
	source := &ofm.Doc{RelPath: ep.RelPath, Slug: ep.Slug}
	if html, ok := s.canvasMarkdownEmbed(ep, source, file, n.Subpath, sess); ok {
		return html
	}
	if html, ok := s.canvasExtraPageLink(ep, source, file); ok {
		return html
	}
	if html, ok := s.canvasAttachmentHTML(ep, source, file); ok {
		return html
	}
	return canvasBrokenNodeHTML(file)
}

// canvasBrokenNodeHTML is the placeholder for a file node whose target does
// not resolve to any note, extra page or attachment.
func canvasBrokenNodeHTML(label string) string {
	return `<div class="canvas-node-content"><span class="internal internal-link broken">` + stdhtml.EscapeString(label) + `</span></div>`
}

// canvasNodeFile trims and percent-decodes the file path of a file node.
func canvasNodeFile(raw string) string {
	file := strings.TrimSpace(raw)
	if dec, err := url.PathUnescape(file); err == nil {
		file = dec
	}
	return file
}

// canvasMarkdownEmbed renders a file node that points at a markdown note,
// embedding only the section named by subpath ("#Heading" or "#^block") when
// one is given. It reports false when no note matches the path/name.
func (s *Site) canvasMarkdownEmbed(ep *ExtraPage, source *ofm.Doc, file, subpath string, sess *ofm.RenderSession) (string, bool) {
	mdKey := normalizeRel(strings.TrimSuffix(file, ".md"))
	docs := s.ByPath[mdKey]
	if len(docs) == 0 {
		docs = s.ByBase[normalizeName(path.Base(strings.TrimSuffix(file, ".md")))]
	}
	if len(docs) == 0 {
		return "", false
	}
	d := s.chooseDoc(source, docs)
	if !s.PubSet[d] {
		return canvasBrokenNodeHTML(d.Title), true
	}
	href := slug.PageHref(ep.Slug, d.Slug)
	content := s.canvasSubpathContent(ep, d, subpath, sess)
	if content.fragment != "" {
		href += "#" + content.fragment
	}
	s.recordExtraEdge(ep.Slug, d.Slug)
	var b strings.Builder
	b.WriteString(`<div class="canvas-file-label"><a class="internal internal-link" href="` + stdhtml.EscapeString(href) + `">` + stdhtml.EscapeString(d.Title) + `</a></div>`)
	b.WriteString(`<div class="canvas-node-content markdown-preview-view markdown-rendered">`)
	if content.html != "" {
		b.WriteString(`<div class="canvas-embed-content">`)
		b.WriteString(content.html)
		b.WriteString(`</div>`)
	}
	b.WriteString(`</div>`)
	return b.String(), true
}

// canvasSubpathResult is the rendered body of a file-node subpath plus the
// fragment appended to its heading link.
type canvasSubpathResult struct {
	html     string
	fragment string
}

// canvasSubpathContent renders the requested section of a markdown note. An
// empty subpath embeds the whole note. A subpath that names a missing heading
// or block keeps a deterministic anchor in the link and falls back to the
// whole-note embed, mirroring how unresolved markdown anchors degrade.
func (s *Site) canvasSubpathContent(ep *ExtraPage, d *ofm.Doc, subpath string, sess *ofm.RenderSession) canvasSubpathResult {
	frag := strings.TrimPrefix(strings.TrimSpace(subpath), "#")
	if dec, err := url.PathUnescape(frag); err == nil {
		frag = dec
	}
	frag = strings.TrimSpace(frag)
	if frag == "" {
		out, err := s.renderDocContentInSession(d, ep.Slug, sess)
		if err != nil {
			return canvasSubpathResult{}
		}
		return canvasSubpathResult{html: string(out)}
	}
	nodes, resolved, ok := canvasSubpathNodes(d, frag)
	if !ok {
		s.warnf("broken canvas subpath: %s#%s", d.RelPath, frag)
		out, err := s.renderDocContentInSession(d, ep.Slug, sess)
		if err != nil {
			return canvasSubpathResult{fragment: resolved}
		}
		return canvasSubpathResult{html: string(out), fragment: resolved}
	}
	out, err := s.renderCanvasNoteNodes(d, ep.Slug, nodes, sess)
	if err != nil {
		return canvasSubpathResult{fragment: resolved}
	}
	return canvasSubpathResult{html: string(out), fragment: resolved}
}

// canvasSubpathNodes resolves a bare fragment (without the leading "#") to the
// AST nodes of a note section. resolved is the anchor that should appear after
// "#" in a link, even when ok is false.
func canvasSubpathNodes(d *ofm.Doc, frag string) (nodes []ast.Node, resolved string, ok bool) {
	if strings.HasPrefix(frag, "^") {
		id := strings.TrimPrefix(frag, "^")
		if n := d.Blocks[id]; n != nil {
			return []ast.Node{n}, "^" + id, true
		}
		return nil, "^" + id, false
	}
	id, found := findHeading(d, frag)
	if !found {
		return nil, id, false
	}
	section := ofm.HeadingSection(d, id)
	if len(section) == 0 {
		return nil, id, false
	}
	return section, id, true
}

// renderCanvasNoteNodes renders a subset of a note's top-level AST nodes in the
// context of the page holding the canvas (pageSlug). Embedded ```base blocks
// keep working when the bases feature is enabled.
func (s *Site) renderCanvasNoteNodes(doc *ofm.Doc, pageSlug string, nodes []ast.Node, sess *ofm.RenderSession) ([]byte, error) {
	var b bytes.Buffer
	for _, n := range nodes {
		var (
			out []byte
			err error
		)
		if s.Cfg.Features.BasesOn() {
			out, err = s.Engine.RenderToBytesWithBaseHookInSessionOnPage(sess, pageSlug, doc.Source, n, func(source string) string {
				return s.renderEmbeddedBase(pageSlug, source)
			})
		} else {
			out, err = s.Engine.RenderToBytesInSessionOnPage(sess, pageSlug, doc.Source, n)
		}
		if err != nil {
			return nil, err
		}
		b.Write(out)
	}
	return b.Bytes(), nil
}

// canvasLinkNodeHTML renders a link node from the anchor resolved by
// canvasLinkNodeAnchor.
func (s *Site) canvasLinkNodeHTML(ep *ExtraPage, raw string, anchorDoc *ofm.Doc) string {
	dest := strings.TrimSpace(raw)
	href, class := s.canvasLinkNodeAnchor(ep, dest, anchorDoc)
	return `<div class="canvas-node-content canvas-node-link">` + canvasLinkAnchor(href, class, dest) + `</div>`
}

// canvasLinkNodeAnchor resolves a link node's destination to a href and CSS
// class. Empty and unresolvable destinations are broken; absolute URLs keep
// their scheme unless it is dangerous (then "#"); vault-relative paths follow
// markdown link lookup rules.
func (s *Site) canvasLinkNodeAnchor(ep *ExtraPage, dest string, anchorDoc *ofm.Doc) (href, class string) {
	if dest == "" {
		return "#", canvasLinkBroken
	}
	if schemeRe.MatchString(dest) || strings.HasPrefix(dest, "//") {
		href = dest
		if ghtml.IsDangerousURL([]byte(dest)) {
			href = "#"
		}
		return href, canvasLinkExternal
	}
	source := &ofm.Doc{RelPath: ep.RelPath, Slug: ep.Slug}
	if strings.HasPrefix(dest, "#") {
		return s.canvasSamePageAnchor(ep, dest, anchorDoc), canvasLinkInternal
	}
	rel, frag, ok := localDestPath(source, dest)
	if !ok {
		return "#", canvasLinkBroken
	}
	if escapesVault(rel) {
		s.brokenLink(source, dest, "path escapes vault")
		return "#", canvasLinkBroken
	}
	href, class, ok = s.canvasInternalHref(ep, source, dest, rel, frag)
	if !ok {
		s.brokenLink(source, dest, "not found")
		return "#", canvasLinkBroken
	}
	return href, class
}

// canvasSamePageAnchor rewrites a `#Heading` link node to the heading id the
// canvas page renders (for example `#Details` -> `#details`). It mirrors
// resolveSamePageAnchor for markdown links: empty and block (`#^id`) fragments
// stay untouched; a heading that does not exist keeps the authored fragment
// and records a `broken heading reference` warning and audit entry. The
// target id is found in anchorDoc, the synthetic document built from the
// headings the canvas renders.
func (s *Site) canvasSamePageAnchor(ep *ExtraPage, dest string, anchorDoc *ofm.Doc) string {
	frag := strings.TrimPrefix(dest, "#")
	if frag == "" || strings.HasPrefix(frag, "^") {
		return dest
	}
	if dec, err := url.PathUnescape(frag); err == nil {
		frag = dec
	}
	if anchorDoc == nil {
		anchorDoc = &ofm.Doc{RelPath: ep.RelPath, Slug: ep.Slug}
	}
	if hasHeadingID(anchorDoc, frag) {
		return "#" + frag
	}
	id, ok := findHeading(anchorDoc, frag)
	if !ok || id == "" {
		// A heading without an id (raw HTML, markdown-embed-title) cannot be
		// an anchor target; keep the authored fragment and report it like any
		// other unresolved heading.
		s.warnf("broken heading reference: %s#%s", ep.RelPath, frag)
		s.brokenHeadingAnchor(anchorDoc, anchorDoc, frag)
		return dest
	}
	return "#" + id
}

// canvasInternalHref resolves a vault-relative file link in the same order as
// resolveMarkdownLink: exact note path, extra page, exact asset path, then
// basename fallbacks for notes and assets.
func (s *Site) canvasInternalHref(ep *ExtraPage, source *ofm.Doc, dest, rel, frag string) (href, class string, ok bool) {
	key := normalizeRel(strings.TrimSuffix(rel, ".md"))
	if docs := s.ByPath[key]; len(docs) > 0 {
		return s.canvasDocHref(ep, source, dest, docs, frag)
	}
	if target := s.findExtraTarget(source, rel); target != nil {
		href := slug.PageHref(ep.Slug, target.Slug)
		if frag != "" {
			href += "#" + frag
		}
		s.recordExtraEdge(ep.Slug, target.Slug)
		return href, canvasLinkInternal, true
	}
	if assetRel, hit := s.AssetByPath[normalizeRel(rel)]; hit {
		return s.canvasAssetHref(ep, assetRel, frag), canvasLinkAsset, true
	}
	if docs := s.ByBase[normalizeName(path.Base(strings.TrimSuffix(rel, ".md")))]; len(docs) > 0 {
		return s.canvasDocHref(ep, source, dest, docs, frag)
	}
	if rels := s.AssetByBase[normalizeName(path.Base(rel))]; len(rels) > 0 {
		return s.canvasAssetHref(ep, s.chooseAsset(source, rels), frag), canvasLinkAsset, true
	}
	return "", "", false
}

func (s *Site) canvasDocHref(ep *ExtraPage, source *ofm.Doc, dest string, docs []*ofm.Doc, frag string) (string, string, bool) {
	d := s.chooseDoc(source, docs)
	if len(docs) > 1 {
		s.noteAmbiguous(source, dest)
	}
	if !s.PubSet[d] {
		s.noteUnpublished(source, dest)
		return "#", canvasLinkUnpublished, true
	}
	href := slug.PageHref(ep.Slug, d.Slug)
	if frag != "" {
		f, _ := s.markdownFragment(source, d, frag)
		href += f
	}
	s.recordExtraEdge(ep.Slug, d.Slug)
	return href, canvasLinkInternal, true
}

func (s *Site) canvasAssetHref(ep *ExtraPage, assetRel, frag string) string {
	s.ReferencedAssets[assetRel] = true
	href := slug.AssetHref(ep.Slug, assetRel)
	if frag != "" {
		href += "#" + frag
	}
	return href
}

// canvasLinkAnchor renders a link node's single anchor. Broken and unpublished
// targets become non-clickable spans.
func canvasLinkAnchor(href, class, label string) string {
	if class == canvasLinkBroken || class == canvasLinkUnpublished {
		return `<span class="` + class + `">` + stdhtml.EscapeString(label) + `</span>`
	}
	return `<a class="` + class + `" href="` + stdhtml.EscapeString(href) + `">` + stdhtml.EscapeString(label) + `</a>`
}

// canvasExtraPageLink renders a file node that points at a canvas/base page.
func (s *Site) canvasExtraPageLink(ep *ExtraPage, source *ofm.Doc, file string) (string, bool) {
	target := s.findExtraTarget(source, file)
	if target == nil {
		return "", false
	}
	href := slug.PageHref(ep.Slug, target.Slug)
	s.recordExtraEdge(ep.Slug, target.Slug)
	return `<div class="canvas-file-label"><a class="internal internal-link" href="` + stdhtml.EscapeString(href) + `">` + stdhtml.EscapeString(target.Title) + `</a></div>`, true
}

// canvasAttachmentHTML renders a file node that points at a media or generic
// attachment.
func (s *Site) canvasAttachmentHTML(ep *ExtraPage, source *ofm.Doc, file string) (string, bool) {
	assetRel := s.canvasAssetRel(source, file)
	if assetRel == "" {
		return "", false
	}
	s.ReferencedAssets[assetRel] = true
	href := slug.AssetHref(ep.Slug, assetRel)
	return canvasAssetHTML(href, assetRel), true
}

func (s *Site) canvasAssetRel(source *ofm.Doc, file string) string {
	if r, ok := s.AssetByPath[normalizeRel(file)]; ok {
		return r
	}
	if rels := s.AssetByBase[normalizeName(path.Base(file))]; len(rels) > 0 {
		return s.chooseAsset(source, rels)
	}
	return ""
}

func canvasAssetHTML(href, assetRel string) string {
	ext := strings.ToLower(path.Ext(assetRel))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".avif", ".bmp", ".ico":
		return `<div class="canvas-node-content canvas-node-image"><img src="` + stdhtml.EscapeString(href) + `" alt="` + stdhtml.EscapeString(path.Base(assetRel)) + `" loading="lazy"></div>`
	case ".mp3", ".wav", ".ogg", ".m4a", ".aac", ".flac":
		return `<div class="canvas-node-content"><audio controls src="` + stdhtml.EscapeString(href) + `"></audio></div>`
	case ".mp4", ".webm", ".mov", ".mkv":
		return `<div class="canvas-node-content"><video controls src="` + stdhtml.EscapeString(href) + `"></video></div>`
	case ".pdf":
		return `<div class="canvas-node-content"><iframe class="pdf" src="` + stdhtml.EscapeString(href) + `" loading="lazy"></iframe></div>`
	default:
		return `<div class="canvas-node-content"><a class="internal internal-link" href="` + stdhtml.EscapeString(href) + `">` + stdhtml.EscapeString(path.Base(assetRel)) + `</a></div>`
	}
}
