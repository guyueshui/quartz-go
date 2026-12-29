package site

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/yuin/goldmark/ast"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
	"github.com/yychi/quartz-go/internal/vault"
)

var schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.\-]*:`)

func (s *Site) resolveLinks() {
	for _, doc := range s.Published {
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
			n.Href = s.anchorFragment(n, source, anchor)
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
		href := slug.PageHref(source.Slug, doc.Slug)
		if anchor != "" {
			href += s.anchorFragment(n, doc, anchor)
		}
		n.Href = href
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
		n.Href = slug.AssetHref(source.Slug, asset)
		s.ReferencedAssets[asset] = true
		return
	}
	if ep := s.findExtraTarget(source, lookupName); ep != nil {
		n.Href = slug.PageHref(source.Slug, ep.Slug)
		s.recordExtraEdge(source.Slug, ep.Slug)
		// Obsidian supports ![[File.base]] and ![[File.base#View]] to embed a
		// base file; render it in place using the source page as link context.
		if n.Embed && ep.Kind == vault.KindBase && s.Cfg.Features.BasesOn() {
			n.EmbedHTML = s.renderEmbeddedBaseFile(source.Slug, ep, anchor)
		}
		return
	}
	n.Broken = true
	s.brokenLink(source, n.Raw, "not found")
}

func (s *Site) anchorFragment(n *ofm.WikiLink, target *ofm.Doc, anchor string) string {
	if strings.HasPrefix(anchor, "^") {
		id := strings.TrimPrefix(anchor, "^")
		n.AnchorKind = "block"
		n.ResolvedAnchor = id
		if _, ok := target.Blocks[id]; !ok {
			n.AnchorBroken = true
			s.warnf("broken block reference: %s#^%s", target.RelPath, id)
		}
		return "#^" + id
	}
	id, ok := findHeading(target, anchor)
	n.AnchorKind = "heading"
	n.ResolvedAnchor = id
	if !ok {
		n.AnchorBroken = true
		s.warnf("broken heading reference: %s#%s", target.RelPath, anchor)
	}
	return "#" + id
}

func hasHeadingID(doc *ofm.Doc, id string) bool {
	for _, h := range doc.Headings {
		if h.ID == id {
			return true
		}
	}
	return false
}

// findHeading matches an anchor by slug or by normalized heading text. The
// latter tolerates whitespace differences such as Obsidian's non-breaking
// spaces inside headings.
func findHeading(doc *ofm.Doc, anchor string) (string, bool) {
	id := slug.Anchor(anchor)
	for _, h := range doc.Headings {
		if h.ID == id {
			return h.ID, true
		}
	}
	want := slug.Anchor(collapseWS(anchor))
	for _, h := range doc.Headings {
		if slug.Anchor(collapseWS(h.Text)) == want {
			return h.ID, true
		}
	}
	return id, false
}

func collapseWS(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func (s *Site) resolveTag(source *ofm.Doc, t *ofm.Tag) {
	ts := slug.TagSlug(t.Name)
	if ts == "" {
		return
	}
	target := "tags/" + ts
	t.Href = slug.PageHref(source.Slug, target)
}

// ------------------------------------------------------------- lookup

func (s *Site) lookupTarget(source *ofm.Doc, raw string) (*ofm.Doc, string, bool) {
	t := strings.TrimSpace(raw)
	if t == "" {
		return nil, "", false
	}
	noMD := strings.TrimSuffix(t, ".md")
	if strings.Contains(noMD, "/") {
		key := normalizeRel(noMD)
		docs := s.ByPath[key]
		if len(docs) == 0 {
			docs = s.lookupPathSuffix(key)
		}
		if len(docs) > 0 {
			return s.chooseDoc(source, docs), "", len(docs) > 1
		}
		akey := normalizeRel(t)
		if rel, ok := s.AssetByPath[akey]; ok {
			return nil, rel, false
		}
		if rels := s.lookupAssetSuffix(akey); len(rels) > 0 {
			return nil, s.chooseAsset(source, rels), len(rels) > 1
		}
		return nil, "", false
	}
	baseKey := normalizeName(noMD)
	if docs := s.ByBase[baseKey]; len(docs) > 0 {
		return s.chooseDoc(source, docs), "", len(docs) > 1
	}
	if docs := s.ByAlias[normalizeName(noMD)]; len(docs) > 0 {
		return s.chooseDoc(source, docs), "", len(docs) > 1
	}
	akey := normalizeRel(t)
	if rel, ok := s.AssetByPath[akey]; ok {
		return nil, rel, false
	}
	if rels := s.AssetByBase[normalizeName(path.Base(t))]; len(rels) > 0 {
		return nil, s.chooseAsset(source, rels), len(rels) > 1
	}
	return nil, "", false
}

func (s *Site) lookupPathSuffix(key string) []*ofm.Doc {
	var out []*ofm.Doc
	for p, docs := range s.ByPath {
		if strings.HasSuffix(p, "/"+key) {
			out = append(out, docs...)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RelPath < out[j].RelPath })
	return out
}

func (s *Site) lookupAssetSuffix(key string) []string {
	var out []string
	for p, rel := range s.AssetByPath {
		if strings.HasSuffix(p, "/"+key) {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return out
}

func (s *Site) chooseDoc(source *ofm.Doc, docs []*ofm.Doc) *ofm.Doc {
	if len(docs) == 1 {
		return docs[0]
	}
	return pickShallowest(
		preferSameDir(source.RelPath, docs, func(d *ofm.Doc) string { return d.RelPath }),
		func(d *ofm.Doc) string { return d.RelPath },
	)
}

func (s *Site) chooseAsset(source *ofm.Doc, rels []string) string {
	if len(rels) == 1 {
		return rels[0]
	}
	return pickShallowest(
		preferSameDir(source.RelPath, rels, func(r string) string { return r }),
		func(r string) string { return r },
	)
}

// preferSameDir narrows a candidate pool to the source's directory when that
// leaves a single candidate, or to the same-directory candidates when there are
// several. Otherwise the whole pool is returned.
func preferSameDir[T any](sourceRel string, items []T, pathOf func(T) string) []T {
	if len(items) <= 1 {
		return items
	}
	dir := path.Dir(sourceRel)
	var same []T
	for _, item := range items {
		if path.Dir(pathOf(item)) == dir {
			same = append(same, item)
		}
	}
	if len(same) > 0 {
		return same
	}
	return items
}

// pickShallowest returns the item with the shallowest, shortest, then
// lexicographically smallest path. Ties keep their input order.
func pickShallowest[T any](items []T, pathOf func(T) string) T {
	sorted := append([]T(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return preferPath(pathOf(sorted[i]), pathOf(sorted[j]))
	})
	return sorted[0]
}

// preferPath orders vault paths deterministically by folder depth, then path
// length, then lexicographic order.
func preferPath(a, b string) bool {
	if da, db := strings.Count(a, "/"), strings.Count(b, "/"); da != db {
		return da < db
	}
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// ------------------------------------------------------------- markdown links

func internalDest(dest string) bool {
	d := strings.TrimSpace(dest)
	if d == "" || strings.HasPrefix(d, "#") || strings.HasPrefix(d, "//") {
		return false
	}
	return !schemeRe.MatchString(d)
}

func splitDest(dest string) (string, string) {
	if i := strings.IndexByte(dest, '#'); i >= 0 {
		return dest[:i], dest[i+1:]
	}
	return dest, ""
}

// localDestPath resolves an internal markdown destination to a cleaned
// vault-relative path plus its raw fragment. ok is false for external links,
// root fragment links (starting with '#') and empty paths.
func localDestPath(source *ofm.Doc, dest string) (rel, frag string, ok bool) {
	if !internalDest(dest) {
		return "", "", false
	}
	p, frag := splitDest(dest)
	if dec, err := url.PathUnescape(p); err == nil {
		p = dec
	}
	if p == "" {
		return "", "", false
	}
	if strings.HasPrefix(p, "/") {
		rel = strings.TrimPrefix(p, "/")
	} else {
		rel = path.Join(path.Dir(source.RelPath), p)
	}
	return path.Clean(rel), frag, true
}

func escapesVault(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, "../")
}

func (s *Site) resolveMarkdownLink(source *ofm.Doc, l *ast.Link) {
	s.Stats.Links++
	dest := string(l.Destination)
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
	href := slug.AssetHref(source.Slug, assetRel)
	if frag != "" {
		href += "#" + frag
	}
	l.Destination = []byte(href)
	l.SetAttributeString("class", []byte("internal-link asset"))
}

func (s *Site) linkToExtra(source *ofm.Doc, l *ast.Link, ep *ExtraPage, frag string) {
	href := slug.PageHref(source.Slug, ep.Slug)
	if frag != "" {
		href += "#" + frag
	}
	l.Destination = []byte(href)
	l.SetAttributeString("class", []byte("internal-link"))
	s.recordExtraEdge(source.Slug, ep.Slug)
}

func (s *Site) linkToDoc(source *ofm.Doc, l *ast.Link, docs []*ofm.Doc, frag string) {
	doc := s.chooseDoc(source, docs)
	if len(docs) > 1 {
		s.noteAmbiguous(source, string(l.Destination))
	}
	if !s.PubSet[doc] {
		s.noteUnpublished(source, string(l.Destination))
		l.SetAttributeString("class", []byte("internal-link unpublished"))
		l.Destination = []byte("#")
		return
	}
	href := slug.PageHref(source.Slug, doc.Slug)
	anchorID := ""
	if frag != "" {
		f, id := s.markdownFragment(doc, frag)
		href += f
		anchorID = id
	}
	l.Destination = []byte(href)
	l.SetAttributeString("class", []byte("internal-link"))
	s.addBacklink(doc, source, l.Pos(), "markdown", anchorID)
}

func (s *Site) markdownFragment(dest *ofm.Doc, frag string) (string, string) {
	if dec, err := url.PathUnescape(frag); err == nil {
		frag = dec
	}
	if strings.HasPrefix(frag, "^") {
		id := strings.TrimPrefix(frag, "^")
		if _, ok := dest.Blocks[id]; !ok {
			s.warnf("broken block reference: %s#^%s", dest.RelPath, id)
		}
		return "#^" + id, id
	}
	if hasHeadingID(dest, frag) {
		return "#" + frag, frag
	}
	id, ok := findHeading(dest, frag)
	if !ok {
		s.warnf("broken heading reference: %s#%s", dest.RelPath, frag)
	}
	return "#" + id, id
}

func (s *Site) resolveImage(source *ofm.Doc, img *ast.Image) {
	rel, frag, ok := localDestPath(source, string(img.Destination))
	if !ok || escapesVault(rel) {
		return
	}
	var assetRel string
	if r, ok := s.AssetByPath[normalizeRel(rel)]; ok {
		assetRel = r
	} else if rels := s.AssetByBase[normalizeName(path.Base(rel))]; len(rels) > 0 {
		assetRel = s.chooseAsset(source, rels)
	}
	if assetRel == "" {
		return
	}
	s.ReferencedAssets[assetRel] = true
	href := slug.AssetHref(source.Slug, assetRel)
	if frag != "" {
		href += "#" + frag
	}
	img.Destination = []byte(href)
	img.SetAttributeString("class", []byte("internal-embed"))
}

// ------------------------------------------------------------- backlinks

func (s *Site) addBacklink(target, source *ofm.Doc, pos int, kind, anchor string) {
	if target == source {
		return
	}
	s.Backlinks[target] = append(s.Backlinks[target], Backlink{
		Source:  source,
		Snippet: makeSnippet(source.Source, pos),
		Kind:    kind,
		Anchor:  anchor,
	})
	s.edges = append(s.edges, [2]*ofm.Doc{source, target})
}

func makeSnippet(src []byte, pos int) string {
	if pos < 0 || pos > len(src) {
		pos = 0
	}
	start := 0
	for i := pos - 1; i >= 0; i-- {
		if src[i] == '\n' {
			start = i + 1
			break
		}
	}
	end := len(src)
	for i := pos; i < len(src); i++ {
		if src[i] == '\n' {
			end = i
			break
		}
	}
	line := strings.TrimSpace(string(src[start:end]))
	line = strings.ReplaceAll(line, "**", "")
	line = strings.ReplaceAll(line, "__", "")
	line = strings.ReplaceAll(line, "==", "")
	line = strings.Join(strings.Fields(line), " ")
	r := []rune(line)
	if len(r) > 150 {
		line = string(r[:150]) + "…"
	}
	return line
}

func (s *Site) brokenLink(source *ofm.Doc, target, reason string) {
	s.Stats.Broken++
	s.Stats.BrokenLinks = append(s.Stats.BrokenLinks, LinkIssue{
		Source: source.RelPath, Target: target, Reason: reason,
	})
}

func (s *Site) noteAmbiguous(source *ofm.Doc, target string) {
	s.Stats.Ambiguous++
	s.Stats.AmbiguousLinks = append(s.Stats.AmbiguousLinks, LinkIssue{
		Source: source.RelPath, Target: target, Reason: "multiple candidates",
	})
}

func (s *Site) noteUnpublished(source *ofm.Doc, target string) {
	s.Stats.Unpublished++
	s.Stats.UnpublishedLinks = append(s.Stats.UnpublishedLinks, LinkIssue{
		Source: source.RelPath, Target: target, Reason: "target is not published",
	})
}

func (s *Site) warnf(format string, args ...any) {
	if len(s.Stats.Warnings) < 200 {
		s.Stats.Warnings = append(s.Stats.Warnings, fmt.Sprintf(format, args...))
	}
}

// ------------------------------------------------------------- embeds

const maxEmbedDepth = 5

func (s *Site) finalizeEmbeds() {
	embeds := s.collectEmbeds()
	breakEmbedCycles(s.Published, embeds)
	limitEmbedDepth(s.Published, embeds, maxEmbedDepth)
	s.propagateEmbedFlags(embeds)
}

// collectEmbeds finds every embeddable wikilink pointing at a published note
// and marks it for expansion.
func (s *Site) collectEmbeds() map[*ofm.Doc][]*ofm.WikiLink {
	embeds := make(map[*ofm.Doc][]*ofm.WikiLink, len(s.Published))
	for _, doc := range s.Published {
		var list []*ofm.WikiLink
		ast.Walk(doc.AST, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			if entering {
				if wl, ok := n.(*ofm.WikiLink); ok && wl.Embed && wl.TargetDoc != nil && s.PubSet[wl.TargetDoc] {
					wl.Expand = true
					list = append(list, wl)
				}
			}
			return ast.WalkContinue, nil
		})
		embeds[doc] = list
	}
	return embeds
}

// breakEmbedCycles disables expansion for any embed that closes a cycle.
func breakEmbedCycles(published []*ofm.Doc, embeds map[*ofm.Doc][]*ofm.WikiLink) {
	state := make(map[*ofm.Doc]int, len(published))
	var dfs func(d *ofm.Doc)
	dfs = func(d *ofm.Doc) {
		state[d] = 1
		for _, wl := range embeds[d] {
			t := wl.TargetDoc
			switch state[t] {
			case 0:
				dfs(t)
			case 1:
				wl.Expand = false
			}
		}
		state[d] = 2
	}
	for _, d := range published {
		if state[d] == 0 {
			dfs(d)
		}
	}
}

// limitEmbedDepth disables embeds whose expanded chain would exceed maxDepth.
func limitEmbedDepth(published []*ofm.Doc, embeds map[*ofm.Doc][]*ofm.WikiLink, maxDepth int) {
	height := make(map[*ofm.Doc]int, len(published))
	var hgt func(d *ofm.Doc) int
	hgt = func(d *ofm.Doc) int {
		if v, ok := height[d]; ok {
			return v
		}
		height[d] = 0
		best := 0
		for _, wl := range embeds[d] {
			if !wl.Expand {
				continue
			}
			if h := 1 + hgt(wl.TargetDoc); h > best {
				best = h
			}
		}
		height[d] = best
		return best
	}
	for _, d := range published {
		hgt(d)
	}
	for _, d := range published {
		for _, wl := range embeds[d] {
			if wl.Expand && 1+height[wl.TargetDoc] > maxDepth {
				wl.Expand = false
			}
		}
	}
}

// propagateEmbedFlags records per-note math/mermaid needs, including needs
// inherited through expandable embeds.
func (s *Site) propagateEmbedFlags(embeds map[*ofm.Doc][]*ofm.WikiLink) {
	s.useMath = map[*ofm.Doc]bool{}
	s.useMermaid = map[*ofm.Doc]bool{}
	memo := make(map[*ofm.Doc][2]bool, len(s.Published))
	var flags func(d *ofm.Doc) (bool, bool)
	flags = func(d *ofm.Doc) (bool, bool) {
		if v, ok := memo[d]; ok {
			return v[0], v[1]
		}
		m, mm := d.HasMath, d.Mermaid
		memo[d] = [2]bool{m, mm}
		for _, wl := range embeds[d] {
			if !wl.Expand || wl.TargetDoc == nil {
				continue
			}
			tm, tmm := flags(wl.TargetDoc)
			m = m || tm
			mm = mm || tmm
		}
		memo[d] = [2]bool{m, mm}
		return m, mm
	}
	for _, d := range s.Published {
		m, mm := flags(d)
		s.useMath[d] = m
		s.useMermaid[d] = mm
	}
}
