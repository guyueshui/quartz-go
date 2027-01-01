package site

import (
	"github.com/yuin/goldmark/ast"

	"github.com/yychi/quartz-go/internal/ofm"
)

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
