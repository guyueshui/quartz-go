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

func TestSimplifyEdges(t *testing.T) {
	cases := map[string]string{
		"":                "/",
		"/":               "/",
		"/index":          "/",
		"index/":          "/",
		"a/index/":        "a",
		"/a/b/index":      "a/b",
		"a/b/index/index": "a/b/index",
		"/notes/a/":       "notes/a",
	}
	for in, want := range cases {
		if got := Simplify(in); got != want {
			t.Errorf("Simplify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPathToRootMore(t *testing.T) {
	cases := map[string]string{
		"":         ".",
		"index":    ".",
		"a":        ".",
		"/a/":      ".",
		"a/b":      "..",
		"a/b/c":    "../..",
		"a/b/c/d":  "../../..",
		"/a/b/c/d": "../../..",
	}
	for in, want := range cases {
		if got := PathToRoot(in); got != want {
			t.Errorf("PathToRoot(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestZeroValueSlugger(t *testing.T) {
	var s Slugger
	if got := s.Slug("Hello"); got != "hello" {
		t.Errorf("Slug = %q, want hello", got)
	}
	if got := s.Slug("Hello"); got != "hello-1" {
		t.Errorf("Slug = %q, want hello-1", got)
	}
}

func TestSluggerSkipsExistingSuffixes(t *testing.T) {
	s := NewSlugger()
	// Take hello-1 as a literal anchor first; the second "Hello" must skip it.
	if got := s.Slug("Hello 1"); got != "hello-1" {
		t.Fatalf("Slug(Hello 1) = %q, want hello-1", got)
	}
	if got := s.Slug("Hello"); got != "hello" {
		t.Fatalf("Slug(Hello) = %q, want hello", got)
	}
	if got := s.Slug("Hello"); got != "hello-2" {
		t.Errorf("Slug(Hello) = %q, want hello-2", got)
	}
	if got := s.Slug("!!!"); got != "section" {
		t.Errorf("Slug(!!!) = %q, want section", got)
	}
	if got := s.Slug("???"); got != "section-1" {
		t.Errorf("Slug(???) = %q, want section-1", got)
	}
}

func TestTagSlug(t *testing.T) {
	cases := map[string]string{
		"daily":      "daily",
		"A B":        "A-B",
		"/a&b/c d/":  "a-and-b/c-d",
		"100%/x?y#z": "100-percent/xyz",
		"笔记/双向 链接":   "笔记/双向-链接",
	}
	for in, want := range cases {
		if got := TagSlug(in); got != want {
			t.Errorf("TagSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAssetHref(t *testing.T) {
	cases := []struct{ cur, asset, want string }{
		{"index", "img/a.png", "./img/a.png"},
		{"notes/a", "img/a.png", "../img/a.png"},
		{"notes/a", "/img/a b.png", "../img/a%20b.png"},
		{"a/b/c", "img/中文.png", "../../img/%E4%B8%AD%E6%96%87.png"},
	}
	for _, c := range cases {
		if got := AssetHref(c.cur, c.asset); got != c.want {
			t.Errorf("AssetHref(%q, %q) = %q, want %q", c.cur, c.asset, got, c.want)
		}
	}
}

func TestFilePathKeepsHTMLAndHandlesIndex(t *testing.T) {
	cases := map[string]string{
		"index.md":           "index",
		"folder/_index.md":   "folder/index",
		"a/_index/_index.md": "a/_index/index",
		"page.html":          "page",
		"Upper Case/File.MD": "Upper-Case/File.MD",
		"/leading/slash.md":  "leading/slash",
		"trailing/slash/":    "trailing/slash",
	}
	for in, want := range cases {
		if got := FilePath(in); got != want {
			t.Errorf("FilePath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAnchorEdges(t *testing.T) {
	cases := map[string]string{
		"":              "",
		"Hello, World!": "hello-world",
		"a_b-c":         "a_b-c",
		"Contribução":   "contribução",
		"A  B":          "a--b",
	}
	for in, want := range cases {
		if got := Anchor(in); got != want {
			t.Errorf("Anchor(%q) = %q, want %q", in, got, want)
		}
	}
}
