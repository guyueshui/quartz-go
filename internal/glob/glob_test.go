package glob

import "testing"

func TestMatch(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{"life/亲子", "life/亲子", true},
		{"life/亲子", "life/亲子/诗盎礼单.md", false},
		{"life/亲子/**", "life/亲子/诗盎礼单.md", true},
		{"求职/ToLearn.md", "求职/ToLearn.md", true},
		{"assets/**", "assets/excalidraw/draw.md", true},
		{"assets/**", "assets", false},
		{"**/*.private.md", "a/b/x.private.md", true},
		{"*.md", "a/b.md", false},
		{"*.md", "b.md", true},
		{"a+b.md", "a+b.md", true}, // + is a literal, not a quantifier
		{"a?b", "a亲b", true},       // ? matches one rune
		{"[ab].md", "a.md", true},
		{"[ab].md", "c.md", false},
	}
	for _, c := range cases {
		if got := Match(c.pattern, c.name); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}
