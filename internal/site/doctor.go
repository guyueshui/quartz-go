package site

import (
	"sort"

	"github.com/yychi/quartz-go/internal/ofm"
)

// DoctorReport is the structured diagnostics summary produced by Audit. It
// carries the legacy link issue lists unchanged and adds dedicated lists for
// markdown image references that cannot render as images and for heading
// anchors that point at headings the target note does not have.
type DoctorReport struct {
	Notes                int         `json:"notes"`
	Published            int         `json:"published"`
	Links                int         `json:"links"`
	Broken               int         `json:"broken"`
	Ambiguous            int         `json:"ambiguous"`
	Unpublished          int         `json:"unpublished"`
	BrokenLinks          []LinkIssue `json:"brokenLinks,omitempty"`
	AmbiguousLinks       []LinkIssue `json:"ambiguousLinks,omitempty"`
	UnpublishedLinks     []LinkIssue `json:"unpublishedLinks,omitempty"`
	BrokenImages         []LinkIssue `json:"brokenImages,omitempty"`
	BrokenHeadingAnchors []LinkIssue `json:"brokenHeadingAnchors,omitempty"`
	Warnings             []string    `json:"warnings,omitempty"`
}

// Reason values for entries in DoctorReport.BrokenImages. The first three are
// produced by resolveImage; the markdown note wording is shared with the
// legacy "image syntax targets a markdown note" warning.
const (
	// ImageIssueMissingAsset marks `![alt](missing.png)` whose target is not
	// an attachment in the vault. The <img> is kept as authored and 404s.
	ImageIssueMissingAsset = "asset not found"
	// ImageIssueTargetsNote marks `![alt](note.md[#anchor])`. Such a node is
	// rendered as an internal link rather than an image.
	ImageIssueTargetsNote = "targets a markdown note (rendered as a link)"
	// ImageIssueEscapesVault marks a destination that leaves the vault root.
	ImageIssueEscapesVault = "path escapes vault"
	// ImageIssueMissingNote marks `![alt](missing.md)`: the target is not a
	// note in the vault, so the image became a broken internal link.
	ImageIssueMissingNote = "markdown note not found (rendered as a broken link)"
	// ImageIssueNestedLink marks an image that is itself the text of a link
	// (`[![alt](note.md)](target)`). Rewriting it would nest anchors, so the
	// <img> is kept as authored and reported.
	ImageIssueNestedLink = "markdown note inside a link (left as image)"
)

// AnchorIssueMissingHeading is the Reason used in
// DoctorReport.BrokenHeadingAnchors entries.
const AnchorIssueMissingHeading = "heading not found"

// auditLog holds diagnostics gathered while resolving links. It is written
// from the resolve walk (notes) and from canvas markdown rendering; Audit
// converts it into a DoctorReport.
type auditLog struct {
	images  []LinkIssue
	anchors []LinkIssue
}

// Audit summarizes the problems found in a built site. It reads only data the
// build already collected (Stats and the resolve-time diagnostics) and never
// re-parses or re-renders anything. The returned report uses copies, so callers
// may sort or filter them freely.
func Audit(s *Site) *DoctorReport {
	rep := &DoctorReport{}
	if s == nil {
		return rep
	}
	if s.Stats != nil {
		rep.Notes = s.Stats.Notes
		rep.Published = s.Stats.Published
		rep.Links = s.Stats.Links
		rep.Broken = s.Stats.Broken
		rep.Ambiguous = s.Stats.Ambiguous
		rep.Unpublished = s.Stats.Unpublished
		rep.BrokenLinks = append([]LinkIssue(nil), s.Stats.BrokenLinks...)
		rep.AmbiguousLinks = append([]LinkIssue(nil), s.Stats.AmbiguousLinks...)
		rep.UnpublishedLinks = append([]LinkIssue(nil), s.Stats.UnpublishedLinks...)
		rep.Warnings = append([]string(nil), s.Stats.Warnings...)
	}
	rep.BrokenImages = uniqueIssues(s.audit.images)
	rep.BrokenHeadingAnchors = uniqueIssues(s.audit.anchors)
	return rep
}

// uniqueIssues drops exact duplicates (canvas markdown may be rendered more
// than once) and orders entries deterministically by source, target, reason.
func uniqueIssues(in []LinkIssue) []LinkIssue {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[LinkIssue]bool, len(in))
	out := make([]LinkIssue, 0, len(in))
	for _, is := range in {
		if seen[is] {
			continue
		}
		seen[is] = true
		out = append(out, is)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		if a.Target != b.Target {
			return a.Target < b.Target
		}
		return a.Reason < b.Reason
	})
	return out
}

// noteBrokenImage records a markdown image reference that cannot render as an
// image. It deliberately does not add a Stats.Warnings entry of its own: one
// image per broken reference is already visible in the doctor report, and
// warnings are capped at 200. Callers that keep their legacy warning text
// (the markdown-note case) still emit it.
func (s *Site) noteBrokenImage(source *ofm.Doc, target, reason string) {
	s.audit.images = append(s.audit.images, LinkIssue{
		Source: source.RelPath, Target: target, Reason: reason,
	})
}
