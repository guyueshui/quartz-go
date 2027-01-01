package site

import (
	"net/url"
	"strings"

	"github.com/yuin/goldmark/ast"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
)

func (s *Site) anchorFragment(source *ofm.Doc, n *ofm.WikiLink, target *ofm.Doc, anchor string) string {
	kind, id, ok := resolveAnchor(target, anchor)
	n.AnchorKind = kind
	n.ResolvedAnchor = id
	if !ok {
		n.AnchorBroken = true
		s.reportBrokenAnchor(source, target, kind, anchor)
	}
	if kind == anchorBlock {
		return "#^" + id
	}
	return "#" + id
}

// Anchor kinds recorded on resolved nodes.
const (
	anchorHeading = "heading"
	anchorBlock   = "block"
)

// resolveAnchor splits a raw fragment (without the leading '#') into a heading
// or block reference and checks it against target. ok reports whether the
// anchor exists; id carries the best-effort resolved anchor either way so a
// broken link still points at a stable fragment.
func resolveAnchor(target *ofm.Doc, frag string) (kind, id string, ok bool) {
	if blockID, isBlock := strings.CutPrefix(frag, "^"); isBlock {
		_, ok := target.Blocks[blockID]
		return anchorBlock, blockID, ok
	}
	id, ok = resolveHeadingAnchor(target, frag)
	return anchorHeading, id, ok
}

// resolveHeadingAnchor matches fragment against the target's headings: an
// already-slugged id wins, otherwise the anchor is resolved from heading text.
func resolveHeadingAnchor(target *ofm.Doc, frag string) (id string, ok bool) {
	if hasHeadingID(target, frag) {
		return frag, true
	}
	return findHeading(target, frag)
}

// reportBrokenAnchor records a fragment that matches nothing in target. Block
// references only produce a warning; missing headings also land in the audit
// log shown by `qg doctor`.
func (s *Site) reportBrokenAnchor(source, target *ofm.Doc, kind, frag string) {
	if kind == anchorBlock {
		s.warnf("broken block reference: %s#%s", target.RelPath, frag)
		return
	}
	s.reportBrokenHeading(source, target, frag)
}

// reportBrokenHeading warns about a missing heading anchor and records it for
// the doctor report.
func (s *Site) reportBrokenHeading(source, target *ofm.Doc, frag string) {
	s.warnf("broken heading reference: %s#%s", target.RelPath, frag)
	s.brokenHeadingAnchor(source, target, frag)
}

// brokenHeadingAnchor records a heading anchor that does not match any heading
// in target. target may be source itself for same-page links; the report
// always shows the resolved target note, not the link text.
func (s *Site) brokenHeadingAnchor(source, target *ofm.Doc, frag string) {
	s.audit.anchors = append(s.audit.anchors, linkIssue(source, target.RelPath+"#"+frag, AnchorIssueMissingHeading))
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

// resolveSamePageAnchor rewrites `[text](#anchor)` to the heading id the
// target page actually renders. Hand-written anchors often keep spaces or
// capitalization that the slug generator removed (for example
// `#Git%20merge` for the heading id `git-merge`); without this the link
// lands on nothing. Block anchors (`#^id`) and footnote references are
// handled elsewhere and stay untouched.
func (s *Site) resolveSamePageAnchor(source *ofm.Doc, l *ast.Link, dest string) {
	frag := strings.TrimPrefix(dest, "#")
	if frag == "" || strings.HasPrefix(frag, "^") {
		return
	}
	if dec, err := url.PathUnescape(frag); err == nil {
		frag = dec
	}
	// Only heading anchors reach this point: a raw block anchor ("#^id") was
	// filtered before decoding, so an encoded caret ("#%5Eid") is heading text
	// and must stay a heading reference for diagnostics.
	id, ok := resolveHeadingAnchor(source, frag)
	if !ok {
		s.reportBrokenHeading(source, source, frag)
	}
	l.Destination = []byte("#" + id)
}

// markdownFragment resolves a markdown link fragment against dest and returns
// the "#fragment" to append plus the plain anchor id recorded on backlinks.
func (s *Site) markdownFragment(source, dest *ofm.Doc, frag string) (string, string) {
	if dec, err := url.PathUnescape(frag); err == nil {
		frag = dec
	}
	kind, id, ok := resolveAnchor(dest, frag)
	if !ok {
		s.reportBrokenAnchor(source, dest, kind, frag)
	}
	if kind == anchorBlock {
		return "#^" + id, id
	}
	return "#" + id, id
}
