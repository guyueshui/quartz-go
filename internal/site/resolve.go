package site

import (
	"path"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
	"github.com/yychi/quartz-go/internal/vault"
)

var schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.\-]*:`)

func (s *Site) resolveLinks() {
	for _, doc := range s.Published {
		s.resolveDocAST(doc)
	}
}

// imageRewrite is an image node that resolvedImage asked to turn into an
// internal link (markdown image syntax that targets a note). Rewrites are
// applied after the AST walk: goldmark's walker advances with NextSibling()
// on the node it just visited, and that pointer is nil once the node has been
// replaced, which would silently skip every following sibling.
type imageRewrite struct {
	img  *ast.Image
	link *ast.Link
}

// hrefPair is the (page-relative, site-root-relative) pair of URLs written onto
// a resolved node. The rendered link is relative to the source page; the root
// href is rebased later when content is embedded into another page.
type hrefPair struct {
	page string
	root string
}

// pageHrefPair returns the url pair for a link from sourceSlug to targetSlug.
func pageHrefPair(sourceSlug, targetSlug string) hrefPair {
	return hrefPair{
		page: slug.PageHref(sourceSlug, targetSlug),
		root: slug.PageHref("index", targetSlug),
	}
}

// assetHrefPair returns the url pair for a link from sourceSlug to an asset.
func assetHrefPair(sourceSlug, assetRel string) hrefPair {
	return hrefPair{
		page: slug.AssetHref(sourceSlug, assetRel),
		root: slug.AssetHref("index", assetRel),
	}
}

// withFragment appends a raw "#fragment" (including the '#') to both urls.
func (h hrefPair) withFragment(frag string) hrefPair {
	if frag == "" {
		return h
	}
	return hrefPair{page: h.page + frag, root: h.root + frag}
}

// resolveDocAST resolves every link-like node in doc.AST. It is shared by
// published notes and by canvas text nodes (renderCanvasMarkdown).
func (s *Site) resolveDocAST(doc *ofm.Doc) {
	var rewrites []imageRewrite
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
			if rw := s.resolveImage(doc, x); rw != nil {
				rewrites = append(rewrites, *rw)
			}
		}
		return ast.WalkContinue, nil
	})
	for _, rw := range rewrites {
		parent := rw.img.Parent()
		if parent == nil {
			continue
		}
		parent.ReplaceChild(parent, rw.img, rw.link)
	}
}

// ------------------------------------------------------------- wikilinks

func (s *Site) resolveWiki(source *ofm.Doc, n *ofm.WikiLink) {
	s.Stats.Links++
	target := strings.TrimSpace(n.Target)
	anchor := strings.TrimSpace(n.Anchor)
	if target == "" {
		n.SamePage = true
		if anchor != "" {
			n.Href = s.anchorFragment(source, n, source, anchor)
		} else {
			n.Href = "#"
		}
		return
	}
	lookupName := target
	if strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") {
		lookupName = path.Join(path.Dir(source.RelPath), target)
	}
	doc, asset, ambiguous := s.lookupTarget(source, lookupName)
	if ambiguous {
		s.noteAmbiguous(source, n.Raw)
	}
	if doc != nil {
		if !s.PubSet[doc] {
			n.Unpublished = true
			s.noteUnpublished(source, n.Raw)
			return
		}
		n.TargetDoc = doc
		hrefs := pageHrefPair(source.Slug, doc.Slug)
		if anchor != "" {
			hrefs = hrefs.withFragment(s.anchorFragment(source, n, doc, anchor))
		}
		n.Href = hrefs.page
		ofm.SetRootHref(n, source.Slug, hrefs.root)
		kind := "link"
		if n.Embed {
			kind = "embed"
		}
		s.addBacklink(doc, source, n.Pos(), kind, n.ResolvedAnchor)
		return
	}
	if asset != "" {
		n.Asset = true
		n.AssetFile = asset
		hrefs := assetHrefPair(source.Slug, asset)
		n.Href = hrefs.page
		ofm.SetRootHref(n, source.Slug, hrefs.root)
		s.ReferencedAssets[asset] = true
		return
	}
	if ep := s.findExtraTarget(source, lookupName); ep != nil {
		hrefs := pageHrefPair(source.Slug, ep.Slug)
		n.Href = hrefs.page
		ofm.SetRootHref(n, source.Slug, hrefs.root)
		s.recordExtraEdge(source.Slug, ep.Slug)
		// Obsidian supports ![[File.base]] and ![[File.base#View]] to embed a
		// base file; render it in place using the source page as link context.
		if n.Embed && ep.Kind == vault.KindBase && s.Cfg.Features.BasesOn() {
			n.EmbedHTML = s.renderEmbeddedBaseFile(source.Slug, ep, anchor)
			n.EmbedHTMLSlug = source.Slug
		}
		return
	}
	n.Broken = true
	s.brokenLink(source, n.Raw, "not found")
}

func (s *Site) resolveTag(source *ofm.Doc, t *ofm.Tag) {
	ts := slug.TagSlug(t.Name)
	if ts == "" {
		return
	}
	hrefs := pageHrefPair(source.Slug, "tags/"+ts)
	t.Href = hrefs.page
	ofm.SetRootHref(t, source.Slug, hrefs.root)
}

func (s *Site) resolveMarkdownLink(source *ofm.Doc, l *ast.Link) {
	s.Stats.Links++
	dest := string(l.Destination)
	if strings.HasPrefix(dest, "#") {
		s.resolveSamePageAnchor(source, l, dest)
		return
	}
	rel, frag, ok := localDestPath(source, dest)
	if !ok {
		return
	}
	if escapesVault(rel) {
		s.brokenLink(source, dest, "path escapes vault")
		markBrokenLink(l)
		return
	}
	key := normalizeRel(strings.TrimSuffix(rel, ".md"))
	docs := s.ByPath[key]
	if len(docs) > 0 {
		s.linkToDoc(source, l, docs, frag)
		return
	}
	if ep := s.findExtraTarget(source, rel); ep != nil {
		s.linkToExtra(source, l, ep, frag)
		return
	}
	if r, ok := s.AssetByPath[normalizeRel(rel)]; ok {
		s.linkToAsset(source, l, r, frag)
		return
	}
	// Fallback: match by basename (lenient, like Obsidian's link resolution).
	baseKey := normalizeName(path.Base(strings.TrimSuffix(rel, ".md")))
	if docs := s.ByBase[baseKey]; len(docs) > 0 {
		s.linkToDoc(source, l, docs, frag)
		return
	}
	if rels := s.AssetByBase[normalizeName(path.Base(rel))]; len(rels) > 0 {
		s.linkToAsset(source, l, s.chooseAsset(source, rels), frag)
		return
	}
	s.brokenLink(source, dest, "not found")
	markBrokenLink(l)
}

func markBrokenLink(l *ast.Link) {
	l.Destination = []byte("#")
	l.SetAttributeString("class", []byte("internal-link broken"))
}

// linkToAsset rewrites a markdown link to an attachment URL and records the
// attachment as referenced.
func (s *Site) linkToAsset(source *ofm.Doc, l *ast.Link, assetRel, frag string) {
	s.ReferencedAssets[assetRel] = true
	s.setLinkTarget(l, source, assetHrefPair(source.Slug, assetRel).withFragment(hashFragment(frag)), "internal-link asset")
}

func (s *Site) linkToExtra(source *ofm.Doc, l *ast.Link, ep *ExtraPage, frag string) {
	s.setLinkTarget(l, source, pageHrefPair(source.Slug, ep.Slug).withFragment(hashFragment(frag)), "internal-link")
	s.recordExtraEdge(source.Slug, ep.Slug)
}

// selectDoc narrows a candidate list to the one target link resolution uses,
// records the ambiguity when there was a choice, and reports whether that
// target is published. doc is nil when there are no candidates.
func (s *Site) selectDoc(source *ofm.Doc, docs []*ofm.Doc, raw string) (doc *ofm.Doc, published bool) {
	if len(docs) == 0 {
		return nil, false
	}
	doc = s.chooseDoc(source, docs)
	if len(docs) > 1 {
		s.noteAmbiguous(source, raw)
	}
	return doc, s.PubSet[doc]
}

func (s *Site) linkToDoc(source *ofm.Doc, l *ast.Link, docs []*ofm.Doc, frag string) {
	dest := string(l.Destination)
	doc, published := s.selectDoc(source, docs, dest)
	if !published {
		s.noteUnpublished(source, dest)
		l.SetAttributeString("class", []byte("internal-link unpublished"))
		l.Destination = []byte("#")
		return
	}
	hrefs := pageHrefPair(source.Slug, doc.Slug)
	anchorID := ""
	if frag != "" {
		f, id := s.markdownFragment(source, doc, frag)
		hrefs = hrefs.withFragment(f)
		anchorID = id
	}
	s.setLinkTarget(l, source, hrefs, "internal-link")
	s.addBacklink(doc, source, l.Pos(), "markdown", anchorID)
}

// setLinkTarget writes a resolved href pair and CSS class onto a markdown
// link node.
func (s *Site) setLinkTarget(l *ast.Link, source *ofm.Doc, hrefs hrefPair, class string) {
	l.Destination = []byte(hrefs.page)
	l.SetAttributeString("class", []byte(class))
	ofm.SetRootHref(l, source.Slug, hrefs.root)
}

// hashFragment prefixes a raw fragment with "#"; an empty fragment stays empty.
func hashFragment(frag string) string {
	if frag == "" {
		return ""
	}
	return "#" + frag
}

// resolveImage resolves a markdown image reference. It returns a non-nil
// rewrite when `![alt](note.md[#anchor])` must be rendered as an internal
// link to the target note; the caller applies the rewrite after the walk.
//
// Missing image targets are left as authored (the <img> is kept, so the
// browser shows alt text) but are recorded for `qg doctor` through
// noteBrokenImage. They are intentionally not added to Stats.Warnings: doctor
// lists them itself and warnings are capped.
func (s *Site) resolveImage(source *ofm.Doc, img *ast.Image) *imageRewrite {
	dest := string(img.Destination)
	rel, frag, ok := localDestPath(source, dest)
	if !ok {
		return nil
	}
	if escapesVault(rel) {
		s.noteBrokenImage(source, dest, ImageIssueEscapesVault)
		return nil
	}
	if hasMarkdownExt(rel) {
		return s.rewriteImageToNoteLink(source, img, rel, frag, dest)
	}
	var assetRel string
	if r, ok := s.AssetByPath[normalizeRel(rel)]; ok {
		assetRel = r
	} else if rels := s.AssetByBase[normalizeName(path.Base(rel))]; len(rels) > 0 {
		assetRel = s.chooseAsset(source, rels)
	}
	if assetRel == "" {
		// `![alt](Note)` / `![alt](Note#Heading)` without the .md suffix:
		// resolve it as a note reference and render a link, which is what the
		// author meant when the destination names an existing note.
		if s.imageTargetsNote(rel) {
			return s.rewriteImageToNoteLink(source, img, rel, frag, dest)
		}
		s.noteBrokenImage(source, dest, ImageIssueMissingAsset)
		return nil
	}
	s.ReferencedAssets[assetRel] = true
	hrefs := assetHrefPair(source.Slug, assetRel).withFragment(hashFragment(frag))
	img.Destination = []byte(hrefs.page)
	img.SetAttributeString("class", []byte("internal-embed"))
	ofm.SetRootHref(img, source.Slug, hrefs.root)
	return nil
}

// imageTargetsNote reports whether a non-.md image destination names an
// existing note (by exact vault path or by basename/alias).
func (s *Site) imageTargetsNote(rel string) bool {
	if docs := s.ByPath[normalizeRel(rel)]; len(docs) > 0 {
		return true
	}
	base := normalizeName(path.Base(rel))
	if docs := s.ByBase[base]; len(docs) > 0 {
		return true
	}
	return len(s.ByAlias[base]) > 0
}

// rewriteImageToNoteLink turns `![alt](note.md[#anchor])` into an internal
// link to the note, mirroring Quartz v4's behaviour for markdown image syntax
// that points at a note. The label is the alt text, falling back to the note
// title when the alt is empty. An unresolvable target becomes a broken link
// (no <img src> that is guaranteed to 404) and is still reported.
func (s *Site) rewriteImageToNoteLink(source *ofm.Doc, img *ast.Image, rel, frag, dest string) *imageRewrite {
	// The legacy warning is kept for compatibility: the syntax targets a note
	// even though the output is now a link rather than a broken <img>.
	s.warnf("image syntax targets a markdown note: %s -> %s", source.RelPath, dest)
	// `[![alt](note.md)](other.md)` would nest an <a> inside an <a>; keep the
	// image untouched and report it instead.
	if _, nested := img.Parent().(*ast.Link); nested {
		s.noteBrokenImage(source, dest, ImageIssueNestedLink)
		return nil
	}
	docs := s.ByPath[normalizeRel(trimMarkdownExt(rel))]
	if len(docs) == 0 {
		docs = s.ByBase[normalizeName(path.Base(trimMarkdownExt(rel)))]
	}
	link := ast.NewLink()
	link.SetPos(img.Pos())
	link.Title = img.Title
	for c := img.FirstChild(); c != nil; {
		next := c.NextSibling()
		img.RemoveChild(img, c)
		link.AppendChild(link, c)
		c = next
	}
	doc, published := s.selectDoc(source, docs, dest)
	if doc == nil {
		s.noteBrokenImage(source, dest, ImageIssueMissingNote)
		link.Destination = []byte("#")
		link.SetAttributeString("class", []byte("internal-link broken"))
		imageLinkFallbackLabel(link, dest, "")
		return &imageRewrite{img: img, link: link}
	}
	if !published {
		s.noteUnpublished(source, dest)
		link.Destination = []byte("#")
		link.SetAttributeString("class", []byte("internal-link unpublished"))
		imageLinkFallbackLabel(link, dest, doc.Title)
		return &imageRewrite{img: img, link: link}
	}
	// `![](note.md)` never renders as an image; the note is reachable, so the
	// reference is listed for doctor purposes as an image targeting a note.
	s.noteBrokenImage(source, dest, ImageIssueTargetsNote)
	hrefs := pageHrefPair(source.Slug, doc.Slug)
	anchorID := ""
	if frag != "" {
		f, id := s.markdownFragment(source, doc, frag)
		hrefs = hrefs.withFragment(f)
		anchorID = id
	}
	link.Destination = []byte(hrefs.page)
	link.SetAttributeString("class", []byte("internal-link"))
	ofm.SetRootHref(link, source.Slug, hrefs.root)
	imageLinkFallbackLabel(link, dest, doc.Title)
	s.addBacklink(doc, source, link.Pos(), "markdown", anchorID)
	return &imageRewrite{img: img, link: link}
}

// hasMarkdownExt reports whether rel names a markdown file. The check is
// case-insensitive because vault lookups normalize to lower case.
func hasMarkdownExt(rel string) bool {
	return strings.HasSuffix(strings.ToLower(rel), ".md")
}

// trimMarkdownExt removes a (case-insensitive) ".md" suffix.
func trimMarkdownExt(rel string) string {
	if hasMarkdownExt(rel) {
		return rel[:len(rel)-3]
	}
	return rel
}

// imageLinkFallbackLabel appends the note title (preferred) or the original
// destination as text when the image has no alt content, so the resulting link
// never renders empty.
func imageLinkFallbackLabel(link *ast.Link, dest, title string) {
	if link.HasChildren() {
		return
	}
	label := strings.TrimSpace(title)
	if label == "" {
		label = dest
	}
	link.AppendChild(link, ast.NewString([]byte(label)))
}
