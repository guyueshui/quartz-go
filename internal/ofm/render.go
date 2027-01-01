package ofm

import (
	"fmt"
	stdhtml "html"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	ghtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

type nodeRenderer struct {
	engine *Engine
	// baseHook, when set, renders the contents of a ```base fenced code block
	// (an embedded Obsidian Base) to HTML. The site package installs it while
	// rendering pages; nil keeps the normal code block output.
	baseHook func(source string) string

	// Page-scoped render session. Nil for a standalone render call; non-nil
	// when several top-level calls share one page namespace (Canvas nodes).
	sess *RenderSession

	// Transclusion state for one top-level render call (guarded by renderMu).
	// transcludeSeq names each expanded embed so two copies of the same note
	// get different id prefixes; sawTransclusion enables document-level id
	// de-duplication; hostSource is the outermost note source used to avoid
	// prefixes that would shadow ids already present in the host.
	transcludeSeq   int
	sawTransclusion bool
	hostSource      []byte

	// pageSlug is the slug of the page whose HTML is being produced. Internal
	// links resolved for another note (transclusions, Canvas file nodes) are
	// re-expressed relative to this page. Empty means "no page context": the
	// node's own resolved href is emitted as-is.
	pageSlug string

	// htmlImage is goldmark's HTML renderer for ast.Image, captured at engine
	// construction; it is used so image markup stays byte-identical.
	htmlImage renderer.NodeRendererFunc
}

func (r *nodeRenderer) beginRender(source []byte, pageSlug string) {
	if r.sess != nil {
		r.transcludeSeq = r.sess.seq
	} else {
		r.transcludeSeq = 0
	}
	r.sawTransclusion = false
	r.hostSource = source
	r.pageSlug = pageSlug
}

func (r *nodeRenderer) endRender() {
	if r.sess != nil {
		r.sess.seq = r.transcludeSeq
	}
	r.transcludeSeq = 0
	r.sawTransclusion = false
	r.hostSource = nil
	r.pageSlug = ""
}

func (r *nodeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindWikiLink, r.renderWikiLink)
	reg.Register(KindTag, r.renderTag)
	reg.Register(KindHighlight, r.renderHighlight)
	reg.Register(KindMath, r.renderMath)
	reg.Register(KindMathBlock, r.renderMathBlock)
	reg.Register(ast.KindBlockquote, r.renderBlockquote)
	reg.Register(ast.KindFencedCodeBlock, r.renderFencedCodeBlock)
	reg.Register(ast.KindLink, r.renderLink)
	reg.Register(ast.KindAutoLink, r.renderAutoLink)
	reg.Register(ast.KindImage, r.renderImage)
	reg.Register(ast.KindHeading, r.renderHeading)
}

const externalIconSVG = `<svg aria-hidden="true" class="external-icon" style="max-width:0.8em;max-height:0.8em;" viewBox="0 0 512 512"><path d="M320 0H288V64h32 82.7L201.4 265.4 178.7 288 224 333.3l22.6-22.6L448 109.3V192v32h64V192 32 0H480 320zM32 32H0V64 480v32H32 456h32V480 352 320H424v32 96H64V96h96 32V32H160 32z"></path></svg>`

const headingAnchorSVG = `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"></path><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"></path></svg>`

// isExternalDest reports whether a destination is an absolute URL (any scheme)
// or protocol-relative, mirroring Quartz's isAbsoluteUrl.
func isExternalDest(dest string) bool {
	d := strings.TrimSpace(dest)
	if strings.HasPrefix(d, "//") {
		return true
	}
	for i := 0; i < len(d); i++ {
		c := d[i]
		if c == ':' {
			return i > 0
		}
		alpha := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if i == 0 {
			if !alpha {
				return false
			}
			continue
		}
		if !(alpha || c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.') {
			return false
		}
	}
	return false
}

func classList(n ast.Node) []string {
	v, ok := n.AttributeString("class")
	if !ok {
		return nil
	}
	s, _ := attrValueString(v)
	return strings.Fields(s)
}

func withClasses(existing []string, add ...string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(existing)+len(add))
	for _, c := range existing {
		if c != "" && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	for _, c := range add {
		if c != "" && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

func setClasses(n ast.Node, classes []string) {
	n.SetAttributeString("class", []byte(strings.Join(classes, " ")))
}

// attrString reads a string-valued node attribute. goldmark stores attribute
// values as either []byte or string depending on how they were set.
func attrString(n ast.Node, name string) (string, bool) {
	v, ok := n.AttributeString(name)
	if !ok {
		return "", false
	}
	return attrValueString(v)
}

// attrValueString converts an attribute value to a string. goldmark stores
// values as either []byte or string depending on how they were set.
func attrValueString(v any) (string, bool) {
	switch x := v.(type) {
	case []byte:
		return string(x), true
	case string:
		return x, true
	}
	return "", false
}

// writeHref writes an already URL-escaped destination into an href attribute.
// Dangerous schemes (javascript:, file:, ...) are neutralised to the bare
// fragment "#" so the anchor stays inert; emitting the percent-encoded "%23"
// would make the browser request it as a relative path.
func writeHref(w util.BufWriter, escaped []byte) {
	if ghtml.IsDangerousURL(escaped) {
		w.WriteString("#")
		return
	}
	w.Write(util.EscapeHTML(escaped))
}

func (r *nodeRenderer) renderLink(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.Link)
	external := isExternalDest(string(n.Destination))
	if external {
		setClasses(n, withClasses(classList(n), "external", "external-link"))
	} else {
		setClasses(n, withClasses(classList(n), "internal", "internal-link"))
	}
	if entering {
		w.WriteString(`<a href="`)
		writeHref(w, util.URLEscape([]byte(r.href(n, string(n.Destination))), true))
		w.WriteByte('"')
		if n.Title != nil {
			w.WriteString(` title="`)
			w.Write(util.EscapeHTML(n.Title))
			w.WriteByte('"')
		}
		if n.Attributes() != nil {
			ghtml.RenderAttributes(w, node, ghtml.LinkAttributeFilter)
		}
		w.WriteByte('>')
	} else {
		if external {
			w.WriteString(externalIconSVG)
		}
		w.WriteString("</a>")
	}
	return ast.WalkContinue, nil
}

func (r *nodeRenderer) renderAutoLink(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.AutoLink)
	url := util.URLEscape(n.URL(src), false)
	label := n.Label(src)
	w.WriteString(`<a href="`)
	if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(string(url)), "mailto:") {
		w.WriteString("mailto:")
	}
	writeHref(w, url)
	w.WriteString(`" class="external external-link">`)
	w.Write(util.EscapeHTML(label))
	w.WriteString(externalIconSVG)
	w.WriteString("</a>")
	return ast.WalkContinue, nil
}

func (r *nodeRenderer) renderHeading(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.Heading)
	if entering {
		w.WriteString("<h")
		w.WriteByte("0123456"[n.Level])
		if n.Attributes() != nil {
			ghtml.RenderAttributes(w, node, ghtml.HeadingAttributeFilter)
		}
		w.WriteByte('>')
	} else {
		if id, ok := attrString(node, "id"); ok {
			w.WriteString(`<a role="anchor" aria-hidden="true" tabindex="-1" data-no-popover href="#`)
			w.WriteString(stdhtml.EscapeString(id))
			w.WriteString(`" class="internal internal-link">`)
			w.WriteString(headingAnchorSVG)
			w.WriteString(`</a>`)
		}
		w.WriteString("</h")
		w.WriteByte("0123456"[n.Level])
		w.WriteString(">\n")
	}
	return ast.WalkContinue, nil
}

func (r *nodeRenderer) renderWikiLink(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkSkipChildren, nil
	}
	n := node.(*WikiLink)
	if n.Embed {
		return r.renderEmbed(w, n)
	}
	if r.writeUnavailableWikiLink(w, n, true) {
		return ast.WalkSkipChildren, nil
	}
	classes := []string{"internal", "internal-link"}
	if n.Asset {
		classes = append(classes, "asset")
	}
	if n.TargetDoc != nil && n.TargetDoc.Title != wikiDisplay(n) {
		classes = append(classes, "alias")
	}
	writeInternalAnchor(w, strings.Join(classes, " "), r.href(n, n.Href), wikiDisplay(n))
	return ast.WalkSkipChildren, nil
}

// writeInternalAnchor writes an internal link anchor. classes is the full
// space-separated class list, href and label are escaped here.
func writeInternalAnchor(w util.BufWriter, classes, href, label string) {
	fmt.Fprintf(w, `<a class="%s" href="%s">%s</a>`,
		classes, stdhtml.EscapeString(href), stdhtml.EscapeString(label))
}

// writeUnavailableWikiLink renders the non-clickable placeholder for a broken
// or unpublished target and reports whether n was such a placeholder. Links
// carry a tooltip explaining the failure; embeds only carry it for broken
// targets, which preserves the existing embed markup.
func (r *nodeRenderer) writeUnavailableWikiLink(w util.BufWriter, n *WikiLink, includeTooltip bool) bool {
	display := stdhtml.EscapeString(wikiDisplay(n))
	switch {
	case n.Broken:
		title := r.localize("未找到链接: "+n.Raw, "Link not found: "+n.Raw)
		fmt.Fprintf(w, `<span class="internal internal-link broken" title="%s">%s</span>`,
			stdhtml.EscapeString(title), display)
		return true
	case n.Unpublished:
		if includeTooltip {
			title := r.localize("页面未发布", "Page is not published")
			fmt.Fprintf(w, `<span class="internal internal-link unpublished" title="%s">%s</span>`,
				stdhtml.EscapeString(title), display)
		} else {
			fmt.Fprintf(w, `<span class="internal internal-link unpublished">%s</span>`, display)
		}
		return true
	}
	return false
}

// zh reports whether the configured site language selects the Chinese labels:
// any language tag starting with "zh" (zh, zh-CN, zh-TW, ...); every other
// value, including the empty string, keeps the English labels. The rule
// mirrors internal/site.isChineseLang so html lang, Go copy and the client
// util.pick() agree.
func (r *nodeRenderer) zh() bool {
	lang := strings.ToLower(strings.TrimSpace(r.engine.opts.Lang))
	return strings.HasPrefix(lang, "zh")
}

// localize returns the Chinese text when the site language is Chinese and the
// English text otherwise. Every generated label goes through this one rule.
func (r *nodeRenderer) localize(zh, en string) string {
	if r.zh() {
		return zh
	}
	return en
}

// wikiDisplay is the visible label of a wikilink: explicit alias, then target,
// then anchor (for same-page links such as [[#Heading]]).
func wikiDisplay(n *WikiLink) string {
	if n.Alias != "" {
		return n.Alias
	}
	if n.Target != "" {
		return n.Target
	}
	return n.Anchor
}

func (r *nodeRenderer) renderTag(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkSkipChildren, nil
	}
	n := node.(*Tag)
	if n.Href != "" {
		writeInternalAnchor(w, "internal internal-link tag-link", r.href(n, n.Href), n.Name)
	} else {
		fmt.Fprintf(w, `<span class="internal internal-link tag-link">%s</span>`, stdhtml.EscapeString(n.Name))
	}
	return ast.WalkSkipChildren, nil
}

func (r *nodeRenderer) renderHighlight(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkSkipChildren, nil
	}
	n := node.(*Highlight)
	fmt.Fprintf(w, `<span class="text-highlight">%s</span>`, stdhtml.EscapeString(n.Content))
	return ast.WalkSkipChildren, nil
}

func (r *nodeRenderer) renderMath(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkSkipChildren, nil
	}
	n := node.(*Math)
	class := "math math-inline"
	if n.Display {
		class = "math math-display"
	}
	fmt.Fprintf(w, `<span class="%s">%s</span>`, class, stdhtml.EscapeString(n.Value))
	return ast.WalkSkipChildren, nil
}

func (r *nodeRenderer) renderMathBlock(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkSkipChildren, nil
	}
	n := node.(*MathBlock)
	fmt.Fprintf(w, `<div class="math math-display">%s</div>`+"\n", stdhtml.EscapeString(strings.TrimSpace(n.Value)))
	return ast.WalkSkipChildren, nil
}
