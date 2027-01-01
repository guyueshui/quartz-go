package site

import (
	"fmt"
	"strings"

	"github.com/yychi/quartz-go/internal/ofm"
)

// ------------------------------------------------------------- backlinks

// addBacklink records a reference from source to target. Self references are
// skipped: a note listing itself adds no information and would render a
// duplicate entry.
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

// linkIssue builds one diagnostics entry stamped with the source note path.
func linkIssue(source *ofm.Doc, target, reason string) LinkIssue {
	return LinkIssue{Source: source.RelPath, Target: target, Reason: reason}
}

func (s *Site) brokenLink(source *ofm.Doc, target, reason string) {
	s.Stats.Broken++
	s.Stats.BrokenLinks = append(s.Stats.BrokenLinks, linkIssue(source, target, reason))
}

func (s *Site) noteAmbiguous(source *ofm.Doc, target string) {
	s.Stats.Ambiguous++
	s.Stats.AmbiguousLinks = append(s.Stats.AmbiguousLinks, linkIssue(source, target, "multiple candidates"))
}

func (s *Site) noteUnpublished(source *ofm.Doc, target string) {
	s.Stats.Unpublished++
	s.Stats.UnpublishedLinks = append(s.Stats.UnpublishedLinks, linkIssue(source, target, "target is not published"))
}

func (s *Site) warnf(format string, args ...any) {
	if len(s.Stats.Warnings) < 200 {
		s.Stats.Warnings = append(s.Stats.Warnings, fmt.Sprintf(format, args...))
	}
}
