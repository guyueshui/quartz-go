package slug

import "testing"

func TestFilePath(t *testing.T) {
	cases := map[string]string{
		"notes/About Me.md":   "notes/About-Me",
		"notes/A&B.md":        "notes/A-and-B",
		"notes/100%.md":       "notes/100-percent",
		"notes/Q&A?.md":       "notes/Q-and-A",
		"notes/a#b.md":        "notes/ab",
		"folder/sub/index.md": "folder/sub/index",
		"notes/_index.md":     "notes/index",
		"assets/img.png":      "assets/img.png",
		"笔记/双向链接.md":          "笔记/双向链接",
	}
	for in, want := range cases {
		if got := FilePath(in); got != want {
			t.Errorf("FilePath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSimplifyAndRoot(t *testing.T) {
	cases := map[string]string{
		"index":       "/",
		"notes/index": "notes",
		"notes/a":     "notes/a",
		"a/b/index":   "a/b",
	}
	for in, want := range cases {
		if got := Simplify(in); got != want {
			t.Errorf("Simplify(%q) = %q, want %q", in, got, want)
		}
	}
	if got := PathToRoot("index"); got != "." {
		t.Errorf("PathToRoot(index) = %q", got)
	}
	if got := PathToRoot("notes/a"); got != ".." {
		t.Errorf("PathToRoot(notes/a) = %q", got)
	}
	if got := PathToRoot("a/b/c"); got != "../.." {
		t.Errorf("PathToRoot(a/b/c) = %q", got)
	}
}

func TestPageHref(t *testing.T) {
	cases := []struct{ cur, target, want string }{
		{"notes/a", "notes/b", "../notes/b"},
		{"notes/a", "notes/index", "../notes/"},
		{"index", "notes/b", "./notes/b"},
		{"notes/a", "index", "../"},
		{"notes/a", "tags/foo/index", "../tags/foo/"},
	}
	for _, c := range cases {
		if got := PageHref(c.cur, c.target); got != c.want {
			t.Errorf("PageHref(%q,%q) = %q, want %q", c.cur, c.target, got, c.want)
		}
	}
}

func TestAnchorAndSlugger(t *testing.T) {
	if got := Anchor("Hello World"); got != "hello-world" {
		t.Errorf("Anchor = %q", got)
	}
	if got := Anchor("What's new?"); got != "whats-new" {
		t.Errorf("Anchor = %q", got)
	}
	if got := Anchor("I/O Multiplexing"); got != "io-multiplexing" {
		t.Errorf("Anchor = %q", got)
	}
	s := NewSlugger()
	if got := s.Slug("Hello"); got != "hello" {
		t.Errorf("Slug = %q", got)
	}
	if got := s.Slug("Hello"); got != "hello-1" {
		t.Errorf("Slug = %q", got)
	}
	if got := s.Slug("Hello"); got != "hello-2" {
		t.Errorf("Slug = %q", got)
	}
}

func TestEncodePath(t *testing.T) {
	if got := EncodePath("notes/中文 1/x y"); got != "notes/%E4%B8%AD%E6%96%87%201/x%20y" {
		t.Errorf("EncodePath = %q", got)
	}
}
