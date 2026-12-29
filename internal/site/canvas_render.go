package site

// Canvas HTML rendering: page shell (controls/viewport), edge SVG, nodes and
// file-node resolution.

import (
	stdhtml "html"
	"net/url"
	"path"
	"strings"

	"github.com/yuin/goldmark/ast"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
)

const canvasZoomInSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"></circle><line x1="21" y1="21" x2="16.65" y2="16.65"></line><line x1="11" y1="8" x2="11" y2="14"></line><line x1="8" y1="11" x2="14" y2="11"></line></svg>`
const canvasZoomOutSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"></circle><line x1="21" y1="21" x2="16.65" y2="16.65"></line><line x1="8" y1="11" x2="14" y2="11"></line></svg>`
const canvasResetSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"></path><path d="M3 3v5h5"></path></svg>`
const canvasFullscreenSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 3H5a2 2 0 0 0-2 2v3"></path><path d="M21 8V5a2 2 0 0 0-2-2h-3"></path><path d="M3 16v3a2 2 0 0 0 2 2h3"></path><path d="M16 21h3a2 2 0 0 0 2-2v-3"></path></svg>`

const canvasEdgeMarkerDefs = `<defs><marker id="canvas-arrow" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 0 L10 5 L0 10 z" fill="context-stroke"></path></marker></defs>`

const canvasControlsHTML = `<div class="canvas-controls"><div class="canvas-zoom-group">` +
	`<button class="canvas-zoom-in" type="button" aria-label="Zoom in">` + canvasZoomInSVG + `</button>` +
	`<button class="canvas-zoom-out" type="button" aria-label="Zoom out">` + canvasZoomOutSVG + `</button></div>` +
	`<button class="canvas-reset-view" type="button" aria-label="Reset view">` + canvasResetSVG + `</button>` +
	`<button class="canvas-fullscreen-toggle" type="button" aria-label="Toggle fullscreen">` + canvasFullscreenSVG + `</button>` +
	`</div><div class="canvas-viewport">`

const emptyCanvasNodeContent = `<div class="canvas-node-content"></div>`

// renderCanvasPage renders a .canvas file into the same static page shell
// used for notes. Coordinates are normalised so the content starts at a small
// padding; the client script fits the viewport to the container.
func (s *Site) renderCanvasPage(ep *ExtraPage) (string, error) {
	cf, err := decodeCanvas(ep.Raw)
	if err != nil {
		return "", err
	}
	layout := layoutCanvas(cf)
	var b strings.Builder
	b.WriteString(`<div class="canvas-page" data-quartz-plugin="canvas-page"><div class="canvas-container" data-enable-interaction="true" data-min-zoom="0.1" data-max-zoom="5" data-width="`)
	b.WriteString(fmtDim(layout.width) + `" data-height="` + fmtDim(layout.height) + `">`)
	b.WriteString(canvasControlsHTML)
	// Edges first (behind nodes inside the viewport).
	if len(cf.Edges) > 0 {
		writeCanvasEdges(&b, cf.Edges, layout)
	}
	b.WriteString(`<div class="canvas-nodes">`)
	for _, n := range canvasNodesInPaintOrder(cf.Nodes) {
		s.writeCanvasNode(&b, ep, n, layout)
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

func (s *Site) writeCanvasNode(b *strings.Builder, ep *ExtraPage, n canvasNode, layout canvasLayout) {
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
		b.WriteString(s.renderCanvasMarkdown(ep, n.Text))
		b.WriteString(`</div>`)
	case "file":
		b.WriteString(s.canvasFileNodeHTML(ep, n))
	case "link":
		b.WriteString(`<div class="canvas-node-content canvas-node-link"><a class="external external-link" href="` + stdhtml.EscapeString(n.URL) + `">` + stdhtml.EscapeString(n.URL) + `</a></div>`)
	default:
		b.WriteString(emptyCanvasNodeContent)
	}
	b.WriteString(`</div>`)
}

// renderCanvasMarkdown renders the markdown inside a text node, resolving
// wikilinks/tags against the vault just like a note.
func (s *Site) renderCanvasMarkdown(ep *ExtraPage, text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	doc, _ := s.Engine.ParseDoc(ep.RelPath, []byte(text))
	doc.RelPath = ep.RelPath
	doc.Slug = ep.Slug
	ast.Walk(doc.AST, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch x := n.(type) {
		case *ofm.WikiLink:
			s.resolveWiki(doc, x)
		case *ofm.Tag:
			s.resolveTag(doc, x)
		case *ast.Link:
			s.resolveMarkdownLink(doc, x)
		case *ast.Image:
			s.resolveImage(doc, x)
		}
		return ast.WalkContinue, nil
	})
	out, err := s.renderDocContent(doc, ep.Slug)
	if err != nil {
		return stdhtml.EscapeString(text)
	}
	return string(out)
}

// canvasFileNodeHTML renders an Obsidian canvas file node: image/audio/video
// embeds for media, embedded note content for markdown, or a link otherwise.
func (s *Site) canvasFileNodeHTML(ep *ExtraPage, n canvasNode) string {
	file := canvasNodeFile(n.File)
	if file == "" {
		return emptyCanvasNodeContent
	}
	source := &ofm.Doc{RelPath: ep.RelPath, Slug: ep.Slug}
	if html, ok := s.canvasMarkdownEmbed(ep, source, file); ok {
		return html
	}
	if html, ok := s.canvasExtraPageLink(ep, source, file); ok {
		return html
	}
	if html, ok := s.canvasAttachmentHTML(ep, source, file); ok {
		return html
	}
	return `<div class="canvas-node-content"><span class="internal internal-link broken">` + stdhtml.EscapeString(file) + `</span></div>`
}

// canvasNodeFile trims and percent-decodes the file path of a file node.
func canvasNodeFile(raw string) string {
	file := strings.TrimSpace(raw)
	if dec, err := url.PathUnescape(file); err == nil {
		file = dec
	}
	return file
}

// canvasMarkdownEmbed renders a file node that points at a markdown note. It
// reports false when no note matches the path/name.
func (s *Site) canvasMarkdownEmbed(ep *ExtraPage, source *ofm.Doc, file string) (string, bool) {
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
		return `<div class="canvas-node-content"><span class="internal internal-link broken">` + stdhtml.EscapeString(d.Title) + `</span></div>`, true
	}
	href := slug.PageHref(ep.Slug, d.Slug)
	s.extraEdges = append(s.extraEdges, [2]string{ep.Slug, d.Slug})
	var b strings.Builder
	b.WriteString(`<div class="canvas-file-label"><a class="internal internal-link" href="` + stdhtml.EscapeString(href) + `">` + stdhtml.EscapeString(d.Title) + `</a></div>`)
	b.WriteString(`<div class="canvas-node-content markdown-preview-view markdown-rendered">`)
	if content, err := s.renderDocContent(d, ep.Slug); err == nil {
		b.WriteString(`<div class="canvas-embed-content">`)
		b.Write(content)
		b.WriteString(`</div>`)
	}
	b.WriteString(`</div>`)
	return b.String(), true
}

// canvasExtraPageLink renders a file node that points at a canvas/base page.
func (s *Site) canvasExtraPageLink(ep *ExtraPage, source *ofm.Doc, file string) (string, bool) {
	target := s.findExtraTarget(source, file)
	if target == nil {
		return "", false
	}
	href := slug.PageHref(ep.Slug, target.Slug)
	s.extraEdges = append(s.extraEdges, [2]string{ep.Slug, target.Slug})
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
