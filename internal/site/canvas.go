package site

import (
	"encoding/json"
	"fmt"
	stdhtml "html"
	"math"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
)

// ---- Obsidian .canvas JSON model ----

type canvasColorValue string

func (c *canvasColorValue) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" {
		*c = ""
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var v string
		if err := json.Unmarshal(b, &v); err == nil {
			*c = canvasColorValue(v)
			return nil
		}
	}
	*c = canvasColorValue(strings.Trim(s, `"`))
	return nil
}

type canvasNode struct {
	ID      string           `json:"id"`
	Type    string           `json:"type"`
	Text    string           `json:"text"`
	File    string           `json:"file"`
	Subpath string           `json:"subpath"`
	URL     string           `json:"url"`
	Label   string           `json:"label"`
	Color   canvasColorValue `json:"color"`
	X       float64          `json:"x"`
	Y       float64          `json:"y"`
	Width   float64          `json:"width"`
	Height  float64          `json:"height"`
}

type canvasEdge struct {
	ID       string           `json:"id"`
	FromNode string           `json:"fromNode"`
	ToNode   string           `json:"toNode"`
	FromSide string           `json:"fromSide"`
	ToSide   string           `json:"toSide"`
	FromEnd  string           `json:"fromEnd"`
	ToEnd    string           `json:"toEnd"`
	Label    string           `json:"label"`
	Color    canvasColorValue `json:"color"`
}

type canvasFile struct {
	Nodes []canvasNode `json:"nodes"`
	Edges []canvasEdge `json:"edges"`
}

// canvasColor maps Obsidian's numeric color tokens to its preset palette.
func canvasColor(c canvasColorValue) string {
	s := strings.TrimSpace(string(c))
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "#") {
		return s
	}
	switch s {
	case "1":
		return "#fb464c"
	case "2":
		return "#e9973f"
	case "3":
		return "#e0de71"
	case "4":
		return "#44cf6e"
	case "5":
		return "#53dfdd"
	case "6":
		return "#a882ff"
	}
	return ""
}

const canvasZoomInSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"></circle><line x1="21" y1="21" x2="16.65" y2="16.65"></line><line x1="11" y1="8" x2="11" y2="14"></line><line x1="8" y1="11" x2="14" y2="11"></line></svg>`
const canvasZoomOutSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"></circle><line x1="21" y1="21" x2="16.65" y2="16.65"></line><line x1="8" y1="11" x2="14" y2="11"></line></svg>`
const canvasResetSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"></path><path d="M3 3v5h5"></path></svg>`
const canvasFullscreenSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 3H5a2 2 0 0 0-2 2v3"></path><path d="M21 8V5a2 2 0 0 0-2-2h-3"></path><path d="M3 16v3a2 2 0 0 0 2 2h3"></path><path d="M16 21h3a2 2 0 0 0 2-2v-3"></path></svg>`

type canvasRect struct {
	x, y, w, h float64
}

// renderCanvasPage renders a .canvas file into the same static page shell
// used for notes. Coordinates are normalised so the content starts at a small
// padding; the client script fits the viewport to the container.
func (s *Site) renderCanvasPage(ep *ExtraPage) (string, error) {
	var cf canvasFile
	if err := json.Unmarshal(ep.Raw, &cf); err != nil {
		return "", fmt.Errorf("parse canvas: %w", err)
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, n := range cf.Nodes {
		if n.X < minX {
			minX = n.X
		}
		if n.Y < minY {
			minY = n.Y
		}
		if n.X+n.Width > maxX {
			maxX = n.X + n.Width
		}
		if n.Y+n.Height > maxY {
			maxY = n.Y + n.Height
		}
	}
	const pad = 32.0
	if len(cf.Nodes) == 0 || math.IsInf(minX, 1) {
		minX, minY, maxX, maxY = 0, 0, 800, 500
	}
	offX, offY := pad-minX, pad-minY
	W := math.Max(1, maxX-minX+2*pad)
	H := math.Max(1, maxY-minY+2*pad)

	rects := map[string]canvasRect{}
	for _, n := range cf.Nodes {
		rects[n.ID] = canvasRect{x: n.X + offX, y: n.Y + offY, w: n.Width, h: n.Height}
	}

	var b strings.Builder
	b.WriteString(`<article class="canvas-page" data-quartz-plugin="canvas-page"><div class="canvas-container" data-enable-interaction="true" data-min-zoom="0.1" data-max-zoom="5" data-width="`)
	b.WriteString(strconv.FormatFloat(W, 'f', 0, 64))
	b.WriteString(`" data-height="`)
	b.WriteString(strconv.FormatFloat(H, 'f', 0, 64))
	b.WriteString(`"><div class="canvas-controls"><div class="canvas-zoom-group">`)
	b.WriteString(`<button class="canvas-zoom-in" type="button" aria-label="Zoom in">` + canvasZoomInSVG + `</button>`)
	b.WriteString(`<button class="canvas-zoom-out" type="button" aria-label="Zoom out">` + canvasZoomOutSVG + `</button></div>`)
	b.WriteString(`<button class="canvas-reset-view" type="button" aria-label="Reset view">` + canvasResetSVG + `</button>`)
	b.WriteString(`<button class="canvas-fullscreen-toggle" type="button" aria-label="Toggle fullscreen">` + canvasFullscreenSVG + `</button>`)
	b.WriteString(`</div><div class="canvas-viewport">`)

	// Edges first (behind nodes inside the viewport).
	if len(cf.Edges) > 0 {
		b.WriteString(`<svg class="canvas-edges" width="`)
		b.WriteString(strconv.FormatFloat(W, 'f', 0, 64))
		b.WriteString(`" height="`)
		b.WriteString(strconv.FormatFloat(H, 'f', 0, 64))
		b.WriteString(`" viewBox="0 0 `)
		b.WriteString(strconv.FormatFloat(W, 'f', 0, 64))
		b.WriteString(` `)
		b.WriteString(strconv.FormatFloat(H, 'f', 0, 64))
		b.WriteString(`"><defs><marker id="canvas-arrow" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 0 L10 5 L0 10 z" fill="context-stroke"></path></marker></defs>`)
		for _, e := range cf.Edges {
			fr, okA := rects[e.FromNode]
			to, okB := rects[e.ToNode]
			if !okA || !okB {
				continue
			}
			sx, sy, sdx, sdy := canvasAnchor(fr, e.FromSide)
			ex, ey, edx, edy := canvasAnchor(to, e.ToSide)
			dist := math.Hypot(ex-sx, ey-sy)
			handle := math.Max(30, dist*0.35)
			c1x, c1y := sx+sdx*handle, sy+sdy*handle
			c2x, c2y := ex+edx*handle, ey+edy*handle
			style := ""
			if c := canvasColor(e.Color); c != "" {
				style = ` style="stroke:` + c + `"`
			}
			b.WriteString(`<path class="canvas-edge" d="M `)
			b.WriteString(fmtNum(sx) + " " + fmtNum(sy) + " C " + fmtNum(c1x) + " " + fmtNum(c1y) + ", " + fmtNum(c2x) + " " + fmtNum(c2y) + ", " + fmtNum(ex) + " " + fmtNum(ey))
			b.WriteString(`"`)
			if e.FromEnd != "" && e.FromEnd != "none" {
				b.WriteString(` marker-start="url(#canvas-arrow)"`)
			}
			if e.ToEnd != "" && e.ToEnd != "none" {
				b.WriteString(` marker-end="url(#canvas-arrow)"`)
			}
			b.WriteString(style)
			b.WriteString(`></path>`)
			if e.Label != "" {
				// cubic Bezier midpoint
				bx := 0.125*sx + 0.375*c1x + 0.375*c2x + 0.125*ex
				by := 0.125*sy + 0.375*c1y + 0.375*c2y + 0.125*ey
				b.WriteString(`<text class="canvas-edge-label" x="` + fmtNum(bx) + `" y="` + fmtNum(by) + `">` + stdhtml.EscapeString(e.Label) + `</text>`)
			}
		}
		b.WriteString(`</svg>`)
	}

	// Nodes: groups first so they sit behind everything else.
	nodes := append([]canvasNode(nil), cf.Nodes...)
	sort.SliceStable(nodes, func(i, j int) bool {
		gi, gj := nodes[i].Type == "group", nodes[j].Type == "group"
		if gi != gj {
			return gi
		}
		return false
	})
	b.WriteString(`<div class="canvas-nodes">`)
	for _, n := range nodes {
		class := "canvas-node canvas-node-" + strings.ToLower(n.Type)
		if n.Type == "group" {
			class += " canvas-node-group"
		}
		style := "left:" + fmtNum(n.X+offX) + "px;top:" + fmtNum(n.Y+offY) + "px;width:" + fmtNum(n.Width) + "px;height:" + fmtNum(n.Height) + "px;"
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
			b.WriteString(`<div class="canvas-node-content"></div>`)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`</div></div></div></article>`)
	return b.String(), nil
}

func fmtNum(f float64) string {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "0"
	}
	s := strconv.FormatFloat(f, 'f', 1, 64)
	s = strings.TrimSuffix(s, ".0")
	return s
}

// canvasAnchor returns the attachment point on a node side and the outward
// direction used for the edge's Bezier control point.
func canvasAnchor(r canvasRect, side string) (x, y, dx, dy float64) {
	switch side {
	case "top":
		return r.x + r.w/2, r.y, 0, -1
	case "bottom":
		return r.x + r.w/2, r.y + r.h, 0, 1
	case "left":
		return r.x, r.y + r.h/2, -1, 0
	case "right":
		return r.x + r.w, r.y + r.h/2, 1, 0
	}
	// Obsidian defaults to right -> left.
	return r.x + r.w, r.y + r.h/2, 1, 0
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
	file := strings.TrimSpace(n.File)
	if dec, err := url.PathUnescape(file); err == nil {
		file = dec
	}
	if file == "" {
		return `<div class="canvas-node-content"></div>`
	}
	fake := &ofm.Doc{RelPath: ep.RelPath, Slug: ep.Slug}

	// Markdown note.
	mdKey := normalizeRel(strings.TrimSuffix(file, ".md"))
	docs := s.ByPath[mdKey]
	if len(docs) == 0 {
		docs = s.ByBase[normalizeName(path.Base(strings.TrimSuffix(file, ".md")))]
	}
	if len(docs) > 0 {
		d := s.chooseDoc(fake, docs)
		if !s.PubSet[d] {
			return `<div class="canvas-node-content"><span class="internal internal-link broken">` + stdhtml.EscapeString(d.Title) + `</span></div>`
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
		return b.String()
	}

	// Canvas/base page.
	if ep2 := s.findExtraTarget(fake, file); ep2 != nil {
		href := slug.PageHref(ep.Slug, ep2.Slug)
		s.extraEdges = append(s.extraEdges, [2]string{ep.Slug, ep2.Slug})
		return `<div class="canvas-file-label"><a class="internal internal-link" href="` + stdhtml.EscapeString(href) + `">` + stdhtml.EscapeString(ep2.Title) + `</a></div>`
	}

	// Attachment.
	assetRel := ""
	if r, ok := s.AssetByPath[normalizeRel(file)]; ok {
		assetRel = r
	} else if rels := s.AssetByBase[normalizeName(path.Base(file))]; len(rels) > 0 {
		assetRel = s.chooseAsset(fake, rels)
	}
	if assetRel != "" {
		s.ReferencedAssets[assetRel] = true
		href := slug.AssetHref(ep.Slug, assetRel)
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

	return `<div class="canvas-node-content"><span class="internal internal-link broken">` + stdhtml.EscapeString(file) + `</span></div>`
}
