package ofm

import (
	"fmt"
	stdhtml "html"
	"path"
	"strconv"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	ghtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

var (
	chromaFormatter = chromahtml.New(
		chromahtml.WithClasses(true),
		chromahtml.WithModeClasses(true),
	)
	codeStyle = styles.Get("github")
)

type nodeRenderer struct {
	engine *Engine
	// baseHook, when set, renders the contents of a ```base fenced code block
	// (an embedded Obsidian Base) to HTML. The site package installs it while
	// rendering pages; nil keeps the normal code block output.
	baseHook func(source string) string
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
	switch x := v.(type) {
	case []byte:
		return strings.Fields(string(x))
	case string:
		return strings.Fields(x)
	}
	return nil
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

func (r *nodeRenderer) renderLink(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.Link)
	dest := string(n.Destination)
	external := isExternalDest(dest)
	if external {
		setClasses(n, withClasses(classList(n), "external", "external-link"))
	} else {
		setClasses(n, withClasses(classList(n), "internal", "internal-link"))
	}
	if entering {
		w.WriteString(`<a href="`)
		d := util.URLEscape(n.Destination, true)
		if ghtml.IsDangerousURL(d) {
			w.WriteString("%23")
		} else {
			w.Write(util.EscapeHTML(d))
		}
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
	if ghtml.IsDangerousURL(url) {
		w.WriteString("%23")
	} else {
		w.Write(util.EscapeHTML(url))
	}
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
	display := wikiDisplay(n)
	if n.Broken {
		fmt.Fprintf(w, `<span class="internal internal-link broken" title="Link not found: %s">%s</span>`,
			stdhtml.EscapeString(n.Raw), stdhtml.EscapeString(display))
		return ast.WalkSkipChildren, nil
	}
	if n.Unpublished {
		fmt.Fprintf(w, `<span class="internal internal-link unpublished" title="Page is not published">%s</span>`,
			stdhtml.EscapeString(display))
		return ast.WalkSkipChildren, nil
	}
	classes := []string{"internal", "internal-link"}
	if n.Asset {
		classes = append(classes, "asset")
	}
	if n.TargetDoc != nil && n.TargetDoc.Title != display {
		classes = append(classes, "alias")
	}
	fmt.Fprintf(w, `<a class="%s" href="%s">%s</a>`,
		strings.Join(classes, " "), stdhtml.EscapeString(n.Href), stdhtml.EscapeString(display))
	return ast.WalkSkipChildren, nil
}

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
		fmt.Fprintf(w, `<a class="internal internal-link tag-link" href="%s">%s</a>`,
			stdhtml.EscapeString(n.Href), stdhtml.EscapeString(n.Name))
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

// ------------------------------------------------------------- embeds

func (r *nodeRenderer) renderEmbed(w util.BufWriter, n *WikiLink) (ast.WalkStatus, error) {
	if n.Broken {
		fmt.Fprintf(w, `<span class="internal internal-link broken" title="Link not found: %s">%s</span>`,
			stdhtml.EscapeString(n.Raw), stdhtml.EscapeString(wikiDisplay(n)))
		return ast.WalkSkipChildren, nil
	}
	if n.Unpublished {
		fmt.Fprintf(w, `<span class="internal internal-link unpublished">%s</span>`, stdhtml.EscapeString(wikiDisplay(n)))
		return ast.WalkSkipChildren, nil
	}
	if n.EmbedHTML != "" {
		if _, inside := n.Parent().(*ast.Paragraph); !inside {
			w.WriteString(n.EmbedHTML)
			return ast.WalkSkipChildren, nil
		}
	}
	if n.Asset {
		r.renderAssetEmbed(w, n)
		return ast.WalkSkipChildren, nil
	}
	// Inline note embeds (inside a paragraph) stay as links to keep the HTML valid.
	_, insideParagraph := n.Parent().(*ast.Paragraph)
	if !n.Expand || n.TargetDoc == nil || insideParagraph {
		fmt.Fprintf(w, `<a class="internal internal-link" href="%s">%s</a>`,
			stdhtml.EscapeString(n.Href), stdhtml.EscapeString(wikiDisplay(n)))
		return ast.WalkSkipChildren, nil
	}
	doc := n.TargetDoc
	fmt.Fprintf(w, `<blockquote class="transclude" data-url="%s" data-slug="%s">`,
		stdhtml.EscapeString(n.Href), stdhtml.EscapeString(doc.Slug))
	switch n.AnchorKind {
	case "heading":
		for _, sub := range HeadingSection(doc, n.ResolvedAnchor) {
			if err := r.engine.render(w, doc.Source, sub); err != nil {
				return ast.WalkStop, err
			}
		}
	case "block":
		if sub := doc.Blocks[n.ResolvedAnchor]; sub != nil {
			if err := r.engine.render(w, doc.Source, sub); err != nil {
				return ast.WalkStop, err
			}
		}
	default:
		fmt.Fprintf(w, `<h1 class="markdown-embed-title">%s</h1>`, stdhtml.EscapeString(doc.Title))
		if err := r.engine.render(w, doc.Source, doc.AST); err != nil {
			return ast.WalkStop, err
		}
	}
	fmt.Fprintf(w, `<a class="internal internal-link transclude-src" href="%s">Link to original</a></blockquote>`,
		stdhtml.EscapeString(n.Href))
	return ast.WalkSkipChildren, nil
}

// HeadingSection returns the AST nodes belonging to a heading section: the
// heading itself plus following blocks up to the next heading of level <= it.
func HeadingSection(doc *Doc, anchor string) []ast.Node {
	var out []ast.Node
	targetLevel := 0
	for c := doc.AST.FirstChild(); c != nil; c = c.NextSibling() {
		if targetLevel == 0 {
			if h, ok := c.(*ast.Heading); ok {
				if v, ok := attrToString(h.AttributeString("id")); ok && v == anchor {
					targetLevel = h.Level
				}
			}
			if targetLevel == 0 {
				continue
			}
		} else if h, ok := c.(*ast.Heading); ok && h.Level <= targetLevel {
			break
		}
		out = append(out, c)
	}
	return out
}

var (
	imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true, ".webp": true, ".avif": true, ".bmp": true, ".ico": true}
	audioExts = map[string]bool{".mp3": true, ".wav": true, ".ogg": true, ".m4a": true, ".aac": true, ".flac": true, ".3gp": true}
	videoExts = map[string]bool{".mp4": true, ".webm": true, ".ogv": true, ".mov": true, ".mkv": true, ".avi": true}
)

func (r *nodeRenderer) renderAssetEmbed(w util.BufWriter, n *WikiLink) {
	ext := strings.ToLower(path.Ext(n.AssetFile))
	alt := wikiDisplay(n)
	if _, _, isSize := parseImageSize(n.Alias); isSize || strings.TrimSpace(alt) == "" {
		alt = path.Base(n.AssetFile)
	}
	switch {
	case imageExts[ext]:
		width, height, ok := parseImageSize(n.Alias)
		fmt.Fprintf(w, `<img class="internal-embed" src="%s" alt="%s" loading="lazy"`, stdhtml.EscapeString(n.Href), stdhtml.EscapeString(alt))
		if ok {
			if width > 0 {
				fmt.Fprintf(w, ` width="%d"`, width)
			}
			if height > 0 {
				fmt.Fprintf(w, ` height="%d"`, height)
			}
		}
		w.WriteString(`>`)
	case audioExts[ext]:
		fmt.Fprintf(w, `<audio class="internal-embed" controls src="%s"></audio>`, stdhtml.EscapeString(n.Href))
	case videoExts[ext]:
		fmt.Fprintf(w, `<video class="internal-embed" controls src="%s"></video>`, stdhtml.EscapeString(n.Href))
	case ext == ".pdf":
		fmt.Fprintf(w, `<iframe class="pdf-embed internal-embed" src="%s" loading="lazy"></iframe>`, stdhtml.EscapeString(n.Href))
	default:
		fmt.Fprintf(w, `<a class="internal internal-link internal-embed asset-link" href="%s">%s</a>`,
			stdhtml.EscapeString(n.Href), stdhtml.EscapeString(alt))
	}
}

func parseImageSize(alias string) (width, height int, ok bool) {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return 0, 0, false
	}
	parts := strings.Split(strings.ToLower(alias), "x")
	if len(parts) > 2 {
		return 0, 0, false
	}
	w, err := strconv.Atoi(parts[0])
	if err != nil || w <= 0 {
		return 0, 0, false
	}
	if len(parts) == 2 {
		h, err := strconv.Atoi(parts[1])
		if err != nil || h <= 0 {
			return 0, 0, false
		}
		return w, h, true
	}
	return w, 0, true
}

// ------------------------------------------------------------- callouts

func attrString(n ast.Node, name string) (string, bool) {
	v, ok := n.AttributeString(name)
	if !ok {
		return "", false
	}
	switch x := v.(type) {
	case []byte:
		return string(x), true
	case string:
		return x, true
	}
	return "", false
}

func (r *nodeRenderer) renderBlockquote(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	typ, isCallout := attrString(node, "data-callout")
	if !isCallout {
		if entering {
			if node.Attributes() != nil {
				w.WriteString("<blockquote")
				ghtml.RenderAttributes(w, node, ghtml.BlockquoteAttributeFilter)
				w.WriteByte('>')
			} else {
				w.WriteString("<blockquote>\n")
			}
		} else {
			w.WriteString("</blockquote>\n")
		}
		return ast.WalkContinue, nil
	}
	origType := typ
	title, _ := attrString(node, "data-callout-title")
	fold, _ := attrString(node, "data-callout-fold")
	typ = canonicalCallout(typ)
	if title == "" {
		title = capitalize(strings.ReplaceAll(origType, "-", " "))
	}
	titleHTML := stdhtml.EscapeString(title)
	if entering {
		class := "callout " + typ
		if fold != "" {
			class += " is-collapsible"
			if fold == "-" {
				class += " is-collapsed"
			}
		}
		fmt.Fprintf(w, `<div class="%s" data-callout="%s" data-callout-fold="%s"><div class="callout-title"><div class="callout-icon"></div><div class="callout-title-inner">%s</div>`,
			stdhtml.EscapeString(class), stdhtml.EscapeString(typ), stdhtml.EscapeString(fold), titleHTML)
		if fold != "" {
			w.WriteString(`<div class="fold-callout-icon"></div>`)
		}
		w.WriteString(`</div><div class="callout-content">` + "\n")
	} else {
		w.WriteString("</div>\n</div>\n")
	}
	return ast.WalkContinue, nil
}

var calloutAliases = map[string]string{
	"summary": "abstract", "tldr": "abstract",
	"hint": "tip", "important": "tip",
	"check": "success", "done": "success",
	"help": "question", "faq": "question",
	"attention": "warning", "caution": "warning",
	"missing": "failure", "fail": "failure",
	"error": "danger", "cite": "quote",
}

func canonicalCallout(t string) string {
	t = strings.ToLower(t)
	if c, ok := calloutAliases[t]; ok {
		return c
	}
	if t == "" {
		return "note"
	}
	return t
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ------------------------------------------------------------- code blocks

func (r *nodeRenderer) renderFencedCodeBlock(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.FencedCodeBlock)
	lang := string(n.Language(src))
	code := n.Lines().Value(src)
	if strings.EqualFold(lang, "base") && r.baseHook != nil {
		w.WriteString(r.baseHook(string(code)))
		w.WriteByte('\n')
		return ast.WalkContinue, nil
	}
	if strings.EqualFold(lang, "mermaid") {
		fmt.Fprintf(w, `<pre><code class="mermaid">%s</code></pre>`+"\n", stdhtml.EscapeString(string(code)))
		return ast.WalkContinue, nil
	}
	if err := highlightTo(w, lang, string(code)); err != nil {
		fmt.Fprintf(w, `<pre><code class="language-%s">%s</code></pre>`+"\n",
			stdhtml.EscapeString(lang), stdhtml.EscapeString(string(code)))
	}
	return ast.WalkContinue, nil
}

func highlightTo(w util.BufWriter, lang, code string) error {
	lang = strings.ToLower(strings.TrimSpace(lang))
	switch lang {
	case "", "text", "txt", "plaintext", "plain":
		// Plain text still gets the chroma wrapper + per-line spans so it shares
		// the Quartz line-number look and light/dark class toggling.
		w.WriteString(`<pre class="chroma light"><code>`)
		body := strings.TrimSuffix(code, "\n")
		for _, ln := range strings.Split(body, "\n") {
			w.WriteString(`<span class="line"><span class="cl">`)
			w.WriteString(stdhtml.EscapeString(ln))
			w.WriteString(`</span></span>`)
		}
		w.WriteString("</code></pre>\n")
		return nil
	}
	lexer := cachedLexer(lang)
	it, err := lexer.Tokenise(nil, code)
	if err != nil {
		return err
	}
	style := codeStyle
	if style == nil {
		style = styles.Fallback
	}
	return chromaFormatter.Format(w, style, it)
}

var lexerCache sync.Map // lang -> chroma.Lexer

func cachedLexer(lang string) chroma.Lexer {
	if v, ok := lexerCache.Load(lang); ok {
		return v.(chroma.Lexer)
	}
	lexer := lexers.Get(lang)
	if lexer == nil {
		lexer = lexers.Fallback
	}
	lexer = chroma.Coalesce(lexer)
	lexerCache.Store(lang, lexer)
	return lexer
}
