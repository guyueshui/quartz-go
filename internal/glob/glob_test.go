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

func TestMatchNormalizesLeadingDotSlash(t *testing.T) {
	if !Match("./notes/a.md", "notes/a.md") {
		t.Error("./notes/a.md should match notes/a.md")
	}
	if !Match("./**/*.md", "notes/a.md") {
		t.Error("./**/*.md should match notes/a.md")
	}
}

func TestMatchInvalidRegexFallsBackToLiteral(t *testing.T) {
	// [z-a] is a valid glob character class but an invalid regexp range, so the
	// pattern falls back to a literal match. The leading "./" must be stripped
	// before the fallback, exactly as it is for successfully compiled patterns.
	if !Match("[z-a].md", "[z-a].md") {
		t.Error("[z-a].md should literally match [z-a].md")
	}
	if !Match("./[z-a].md", "[z-a].md") {
		t.Error("./[z-a].md should literally match [z-a].md")
	}
	if Match("[z-a].md", "z.md") {
		t.Error("[z-a].md should not match z.md")
	}
	// Repeat to exercise the compiled-pattern cache.
	if !Match("./[z-a].md", "[z-a].md") {
		t.Error("cached fallback pattern should still match")
	}
}

func TestMatchRel(t *testing.T) {
	cases := []struct {
		pattern, rel string
		want         bool
	}{
		{"secret.md", "secret.md", true},
		{"secret.md", "a/b/secret.md", true}, // bare names match the base at any depth
		{"*.md", "a/b.md", true},
		{"notes/*.md", "notes/a.md", true},
		{"notes/*.md", "other/notes/a.md", false}, // patterns with a slash are anchored
		{"notes/**", "notes/private/a.md", true},
		{"notes/**", "notes", false},
		{"  notes/**  ", "notes/a.md", true}, // surrounding whitespace is ignored
		{"notes/", "notes/a.md", false},      // one trailing slash is dropped
		{"", "notes/a.md", false},
		{"life/亲子/**", "life/亲子/诗盎礼单.md", true},
	}
	for _, c := range cases {
		if got := MatchRel(c.pattern, c.rel); got != c.want {
			t.Errorf("MatchRel(%q, %q) = %v, want %v", c.pattern, c.rel, got, c.want)
		}
	}
}
