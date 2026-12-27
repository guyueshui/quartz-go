package vault

import "testing"

func TestIgnoredUnicode(t *testing.T) {
	patterns := []string{"life/亲子", "求职/ToLearn.md", "**/*.private.md", ".*"}
	cases := []struct {
		rel   string
		isDir bool
		want  bool
	}{
		{"life/亲子", true, true},
		{"life/亲子/诗盎礼单.md", false, false}, // dir pruned when isDir=true
		{"求职/ToLearn.md", false, true},
		{"x/求职/ToLearn.md", false, false}, // path pattern is anchored at vault root
		{"a/b/x.private.md", false, true},
		{"notes/a.md", false, false},
		{".obsidian", true, true},
		{".hidden/note.md", false, false},
	}
	for _, c := range cases {
		if got := ignored(patterns, c.rel, c.isDir); got != c.want {
			t.Errorf("ignored(%q, isDir=%v) = %v, want %v", c.rel, c.isDir, got, c.want)
		}
	}
}
