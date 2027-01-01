package ofm

import (
	"bufio"
	"bytes"
	"fmt"
	stdhtml "html"
	"path"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/util"
)

// renderEmbed renders `![[...]]`: a transcluded note section, a media/asset
// embed, or a pre-rendered extra page. Embeds that cannot be expanded fall
// back to a plain link.
func (r *nodeRenderer) renderEmbed(w util.BufWriter, n *WikiLink) (ast.WalkStatus, error) {
	if r.writeUnavailableWikiLink(w, n, false) {
		return ast.WalkSkipChildren, nil
	}
	_, insideParagraph := n.Parent().(*ast.Paragraph)
	if n.EmbedHTML != "" && !insideParagraph {
		html := n.EmbedHTML
		if r.pageSlug != "" && n.EmbedHTMLSlug != "" {
			html = rebaseEmbedHTML(html, n.EmbedHTMLSlug, r.pageSlug)
		}
		w.WriteString(html)
		return ast.WalkSkipChildren, nil
	}
	if n.Asset {
		r.renderAssetEmbed(w, n)
		return ast.WalkSkipChildren, nil
	}
	// Inline note embeds (inside a paragraph) stay as links to keep the HTML valid.
	if !n.Expand || n.TargetDoc == nil || insideParagraph {
		r.writeWikiLinkAnchor(w, n)
		return ast.WalkSkipChildren, nil
	}
	if err := r.renderTransclusion(w, n); err != nil {
		return ast.WalkStop, err
	}
	return ast.WalkSkipChildren, nil
}

func (r *nodeRenderer) writeWikiLinkAnchor(w util.BufWriter, n *WikiLink) {
	writeInternalAnchor(w, "internal internal-link", r.href(n, n.Href), wikiDisplay(n))
}

// renderTransclusion writes the blockquote wrapper around an expanded note
// embed, then its body and a link back to the source note.
func (r *nodeRenderer) renderTransclusion(w util.BufWriter, n *WikiLink) error {
	doc := n.TargetDoc
	// Every expanded embed gets its own id prefix so its headings, block
	// anchors and footnotes never collide with the host page or with another
	// embedding of the same note.
	prefix := r.nextTransclusionPrefix(doc.Source)

	// Render the body into a buffer first so the whole fragment (including
	// nested transclusions, which have already prefixed their own content)
	// can be namespaced in one pass. Nested embeds therefore end up with
	// one prefix layer per enclosing transclusion.
	var body bytes.Buffer
	bw := bufio.NewWriter(&body)
	if err := r.renderTranscludedBody(bw, doc, n); err != nil {
		return err
	}
	if err := bw.Flush(); err != nil {
		return err
	}
	html := prefixFragmentIDs(body.String(), prefix)
	r.sawTransclusion = true

	href := r.href(n, n.Href)
	fmt.Fprintf(w, `<blockquote class="transclude" data-url="%s" data-slug="%s">`,
		stdhtml.EscapeString(href), stdhtml.EscapeString(doc.Slug))
	w.WriteString(html)
	linkLabel := r.localize("指向原始笔记的链接", "Link to original")
	fmt.Fprintf(w, `<a class="internal internal-link transclude-src" href="%s">%s</a></blockquote>`,
		stdhtml.EscapeString(href), linkLabel)
	return nil
}

// nextTransclusionPrefix allocates the id prefix of one expanded embed. The
// trailing "~" (not produced by heading slugs, block ids or "fn:" ids) keeps
// the prefix distinct from the id it namespaces. A prefix already present in
// the host source or the target note is skipped so a host or embedded raw id
// can never be shadowed by an embed prefix.
func (r *nodeRenderer) nextTransclusionPrefix(targetSource []byte) string {
	for {
		r.transcludeSeq++
		prefix := "transclude-" + strconv.Itoa(r.transcludeSeq) + "~"
		if !bytes.Contains(r.hostSource, []byte(prefix)) &&
			!bytes.Contains(targetSource, []byte(prefix)) &&
			(r.sess == nil || !r.sess.hasIDPrefix(prefix)) {
			return prefix
		}
	}
}

// renderTranscludedBody renders only the requested anchor of doc; with no
// anchor it renders the whole note under an embed title.
func (r *nodeRenderer) renderTranscludedBody(w util.BufWriter, doc *Doc, n *WikiLink) error {
	switch n.AnchorKind {
	case "heading":
		for _, sub := range HeadingSection(doc, n.ResolvedAnchor) {
			if err := r.engine.render(w, doc.Source, sub); err != nil {
				return err
			}
		}
	case "block":
		if sub := doc.Blocks[n.ResolvedAnchor]; sub != nil {
			return r.engine.render(w, doc.Source, sub)
		}
	default:
		fmt.Fprintf(w, `<h1 class="markdown-embed-title">%s</h1>`, stdhtml.EscapeString(doc.Title))
		return r.engine.render(w, doc.Source, doc.AST)
	}
	return nil
}

// HeadingSection returns the AST nodes belonging to a heading section: the
// heading itself plus following blocks up to the next heading of level <= it.
func HeadingSection(doc *Doc, anchor string) []ast.Node {
	var out []ast.Node
	// The section starts at the matching heading and ends just before the next
	// heading of the same or a higher level. targetLevel == 0 means "not
	// started yet".
	targetLevel := 0
	for c := doc.AST.FirstChild(); c != nil; c = c.NextSibling() {
		h, isHeading := c.(*ast.Heading)
		if targetLevel == 0 {
			if isHeading {
				// The id attribute must be present: a heading without one
				// never matches an anchor, even the empty string.
				if id, ok := attrString(h, "id"); ok && id == anchor {
					targetLevel = h.Level
				}
			}
			if targetLevel == 0 {
				continue
			}
		} else if isHeading && h.Level <= targetLevel {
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
	src := stdhtml.EscapeString(r.href(n, n.Href))
	switch {
	case imageExts[ext]:
		r.writeImageEmbed(w, n, alt)
	case audioExts[ext]:
		fmt.Fprintf(w, `<audio class="internal-embed" controls src="%s"></audio>`, src)
	case videoExts[ext]:
		fmt.Fprintf(w, `<video class="internal-embed" controls src="%s"></video>`, src)
	case ext == ".pdf":
		fmt.Fprintf(w, `<iframe class="pdf-embed internal-embed" src="%s" loading="lazy"></iframe>`, src)
	default:
		fmt.Fprintf(w, `<a class="internal internal-link internal-embed asset-link" href="%s">%s</a>`,
			src, stdhtml.EscapeString(alt))
	}
}

func (r *nodeRenderer) writeImageEmbed(w util.BufWriter, n *WikiLink, alt string) {
	width, height, ok := parseImageSize(n.Alias)
	fmt.Fprintf(w, `<img class="internal-embed" src="%s" alt="%s" loading="lazy"`,
		stdhtml.EscapeString(r.href(n, n.Href)), stdhtml.EscapeString(alt))
	if ok {
		if width > 0 {
			fmt.Fprintf(w, ` width="%d"`, width)
		}
		if height > 0 {
			fmt.Fprintf(w, ` height="%d"`, height)
		}
	}
	w.WriteString(`>`)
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
