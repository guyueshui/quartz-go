package site

import (
	"testing"

	"github.com/yychi/quartz-go/internal/ofm"
)

func TestChooseExtraPrefersSameDir(t *testing.T) {
	a := &ExtraPage{RelPath: "a/board.base"}
	b := &ExtraPage{RelPath: "dir/sub/board.base"}
	c := &ExtraPage{RelPath: "dir/board.base"}
	list := []*ExtraPage{a, b, c}

	source := &ofm.Doc{RelPath: "dir/sub/note.md"}
	if got := (&Site{}).chooseExtra(source, list); got != b {
		t.Errorf("same dir candidate should win: got %v, want %v", got, b)
	}
	// Without a same-directory candidate the shallowest path still wins.
	other := &ofm.Doc{RelPath: "other/note.md"}
	if got := (&Site{}).chooseExtra(other, list); got != a {
		t.Errorf("shallowest path should win: got %v, want %v", got, a)
	}
	// A nil source must not panic and falls back to the shallowest path.
	if got := (&Site{}).chooseExtra(nil, list); got != a {
		t.Errorf("nil source should use shallowest path: got %v, want %v", got, a)
	}
}

func TestFindExtraTargetUsesSourceDir(t *testing.T) {
	s := &Site{
		extraByPath:  map[string]*ExtraPage{},
		extraByBase:  map[string][]*ExtraPage{},
		extraByNoExt: map[string][]*ExtraPage{},
	}
	root := &ExtraPage{RelPath: "board.base", Slug: "board"}
	deep := &ExtraPage{RelPath: "dir/board.base", Slug: "dir/board"}
	for _, ep := range []*ExtraPage{root, deep} {
		s.extraByPath[normalizeRel(ep.RelPath)] = ep
		s.extraByBase[normalizeName("board.base")] = append(s.extraByBase[normalizeName("board.base")], ep)
		s.extraByNoExt[normalizeName("board")] = append(s.extraByNoExt[normalizeName("board")], ep)
	}
	source := &ofm.Doc{RelPath: "dir/note.md"}
	if got := s.findExtraTarget(source, "board"); got != deep {
		t.Errorf("findExtraTarget should prefer the source directory: got %v", got)
	}
	if got := s.findExtraTarget(&ofm.Doc{RelPath: "elsewhere/note.md"}, "board"); got != root {
		t.Errorf("findExtraTarget should fall back to the shallowest page: got %v", got)
	}
}
