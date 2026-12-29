package ofm

import (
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
	if writeUnavailableWikiLink(w, n, false) {
		return ast.WalkSkipChildren, nil
	}
	_, insideParagraph := n.Parent().(*ast.Paragraph)
	if n.EmbedHTML != "" && !insideParagraph {
		w.WriteString(n.EmbedHTML)
		return ast.WalkSkipChildren, nil
	}
	if n.Asset {
		r.renderAssetEmbed(w, n)
		return ast.WalkSkipChildren, nil
	}
	// Inline note embeds (inside a paragraph) stay as links to keep the HTML valid.
	if !n.Expand || n.TargetDoc == nil || insideParagraph {
		writeWikiLinkAnchor(w, n)
		return ast.WalkSkipChildren, nil
	}
	if err := r.renderTransclusion(w, n); err != nil {
		return ast.WalkStop, err
	}
	return ast.WalkSkipChildren, nil
}

func writeWikiLinkAnchor(w util.BufWriter, n *WikiLink) {
	fmt.Fprintf(w, `<a class="internal internal-link" href="%s">%s</a>`,
		stdhtml.EscapeString(n.Href), stdhtml.EscapeString(wikiDisplay(n)))
}

// renderTransclusion writes the blockquote wrapper around an expanded note
// embed, then its body and a link back to the source note.
func (r *nodeRenderer) renderTransclusion(w util.BufWriter, n *WikiLink) error {
	doc := n.TargetDoc
	fmt.Fprintf(w, `<blockquote class="transclude" data-url="%s" data-slug="%s">`,
		stdhtml.EscapeString(n.Href), stdhtml.EscapeString(doc.Slug))
	if err := r.renderTranscludedBody(w, doc, n); err != nil {
		return err
	}
	fmt.Fprintf(w, `<a class="internal internal-link transclude-src" href="%s">Link to original</a></blockquote>`,
		stdhtml.EscapeString(n.Href))
	return nil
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
	targetLevel := 0
	for c := doc.AST.FirstChild(); c != nil; c = c.NextSibling() {
		if targetLevel == 0 {
			if h, ok := c.(*ast.Heading); ok {
				if v, ok := attrString(h, "id"); ok && v == anchor {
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
		writeImageEmbed(w, n, alt)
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

func writeImageEmbed(w util.BufWriter, n *WikiLink, alt string) {
	width, height, ok := parseImageSize(n.Alias)
	fmt.Fprintf(w, `<img class="internal-embed" src="%s" alt="%s" loading="lazy"`,
		stdhtml.EscapeString(n.Href), stdhtml.EscapeString(alt))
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
