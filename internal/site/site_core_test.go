package site

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yychi/quartz-go/internal/config"
	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
)

func testSite(t *testing.T) *Site {
	t.Helper()
	return &Site{Cfg: config.Default()}
}

func TestListingLabels(t *testing.T) {
	s := testSite(t)
	if got := s.listingHTML("index", "", nil); got != "" {
		t.Errorf("listingHTML(nil) = %q, want empty", got)
	}
	one := s.listingHTML("index", "", []*TreeNode{{Doc: &ofm.Doc{Title: "One", Slug: "one"}}})
	if !strings.Contains(one, "1 item under this folder.") || !strings.Contains(one, `href="./one"`) {
		t.Errorf("single folder listing wrong:\n%s", one)
	}
	two := s.listingHTML("index", "", []*TreeNode{
		{Doc: &ofm.Doc{Title: "One", Slug: "one"}},
		{Doc: &ofm.Doc{Title: "Two", Slug: "two"}},
	})
	if !strings.Contains(two, "2 items under this folder.") {
		t.Errorf("two-item folder listing label wrong:\n%s", two)
	}
	folder := s.listingHTML("root/index", "root", []*TreeNode{
		{Name: "sub", IsFolder: true, IndexDoc: &ofm.Doc{Title: "Sub Index", Slug: "root/sub/index"}},
	})
	if !strings.Contains(folder, "Sub Index") || !strings.Contains(folder, `href="../root/sub/"`) {
		t.Errorf("folder entry should use index title and folder slug:\n%s", folder)
	}

	if got := s.docsListingHTML("tags/alpha", nil); got != "" {
		t.Errorf("docsListingHTML(nil) = %q, want empty", got)
	}
	single := s.docsListingHTML("tags/alpha", []*ofm.Doc{{Title: "One", Slug: "one"}})
	if !strings.Contains(single, "1 item with this tag.") || !strings.Contains(single, `href="../one"`) {
		t.Errorf("single tag listing wrong:\n%s", single)
	}
	plural := s.docsListingHTML("tags/alpha", []*ofm.Doc{{Title: "One", Slug: "one"}, {Title: "Two", Slug: "two"}})
	if !strings.Contains(plural, "2 items with this tag.") {
		t.Errorf("tag listing label wrong:\n%s", plural)
	}
}

func TestFolderPathHelpers(t *testing.T) {
	if got := joinFolderPath("", "notes"); got != "notes" {
		t.Errorf("joinFolderPath(\"\", notes) = %q", got)
	}
	if got := joinFolderPath("a", "b"); got != "a/b" {
		t.Errorf("joinFolderPath(a, b) = %q", got)
	}
	if got := folderSlug(""); got != "index" {
		t.Errorf("folderSlug(\"\") = %q", got)
	}
	if got := folderSlug("a/b"); got != "a/b/index" {
		t.Errorf("folderSlug(a/b) = %q", got)
	}
	if got := rootURL("index"); got != "./" {
		t.Errorf("rootURL(index) = %q", got)
	}
	if got := rootURL("notes/a"); got != "../" {
		t.Errorf("rootURL(notes/a) = %q", got)
	}
}

func TestBreadcrumbs(t *testing.T) {
	root := &TreeNode{IsFolder: true}
	guide := &TreeNode{Name: "guide", IsFolder: true, Slug: "guide/index"}
	deep := &TreeNode{Name: "deep", IsFolder: true, Slug: "guide/deep/index"}
	guide.Children = []*TreeNode{deep}
	root.Children = []*TreeNode{guide}
	idx := &ofm.Doc{RelPath: "guide/index.md", Slug: "guide/index", Title: "Guide Home"}
	s := &Site{
		Cfg:       &config.Config{},
		Root:      root,
		ByPath:    map[string][]*ofm.Doc{"guide/index": {idx}},
		PubSet:    map[*ofm.Doc]bool{idx: true},
		Backlinks: map[*ofm.Doc][]Backlink{},
	}

	page := &ofm.Doc{RelPath: "guide/deep/page.md", Slug: "guide/deep/page", Title: "Deep Page"}
	got := s.breadcrumbs("guide/deep/page", "Deep Page", page)
	want := []CrumbView{
		{Name: "Home", Href: slug.PageHref("guide/deep/page", "index")},
		{Name: "Guide Home", Href: slug.PageHref("guide/deep/page", "guide/index")},
		{Name: "deep", Href: slug.PageHref("guide/deep/page", "guide/deep/index")},
		{Name: "Deep Page", Last: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("breadcrumbs = %+v, want %+v", got, want)
	}

	// Folder index pages take their own document title for the last crumb.
	got = s.breadcrumbs("guide/index", "Folder: guide", idx)
	want = []CrumbView{
		{Name: "Home", Href: slug.PageHref("guide/index", "index")},
		{Name: "Guide Home", Last: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("index breadcrumbs = %+v, want %+v", got, want)
	}

	// Missing folders stay unlinked.
	got = s.breadcrumbs("ghost/page", "Page", nil)
	want = []CrumbView{
		{Name: "Home", Href: slug.PageHref("ghost/page", "index")},
		{Name: "ghost"},
		{Name: "Page", Last: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("missing-folder breadcrumbs = %+v, want %+v", got, want)
	}

	got = s.breadcrumbs("tags/alpha", "alpha", nil)
	want = []CrumbView{
		{Name: "Home", Href: slug.PageHref("tags/alpha", "index")},
		{Name: "alpha", Last: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tag breadcrumbs = %+v, want %+v", got, want)
	}

	for _, p := range []string{"index", "404"} {
		if got := s.breadcrumbs(p, "x", nil); got != nil {
			t.Errorf("breadcrumbs(%s) = %+v, want nil", p, got)
		}
	}
}

func TestLocalDestPath(t *testing.T) {
	src := &ofm.Doc{RelPath: "notes/a.md", Slug: "notes/a"}
	cases := []struct {
		dest string
		rel  string
		frag string
		ok   bool
	}{
		{"b.md#Sec", "notes/b.md", "Sec", true},
		{"/dir/c", "dir/c", "", true},
		{"b%20c.md", "notes/b c.md", "", true},
		{"https://example.com/x", "", "", false},
		{"#only-fragment", "", "", false},
		{"//host/path", "", "", false},
		{"", "", "", false},
	}
	for _, tc := range cases {
		rel, frag, ok := localDestPath(src, tc.dest)
		if ok != tc.ok || rel != tc.rel || frag != tc.frag {
			t.Errorf("localDestPath(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.dest, rel, frag, ok, tc.rel, tc.frag, tc.ok)
		}
	}

	rootDoc := &ofm.Doc{RelPath: "a.md", Slug: "a"}
	rel, _, ok := localDestPath(rootDoc, "../outside.md")
	if !ok || !escapesVault(rel) {
		t.Errorf("parent escape not detected: rel=%q ok=%v", rel, ok)
	}
	if escapesVault("a/../b") {
		t.Error("normalized in-vault path reported as escape")
	}
}

func TestChooseDocPrefersSameDirectory(t *testing.T) {
	s := testSite(t)
	src := &ofm.Doc{RelPath: "a/page.md"}
	same := &ofm.Doc{RelPath: "a/dup.md"}
	other := &ofm.Doc{RelPath: "b/dup.md"}
	if got := s.chooseDoc(src, []*ofm.Doc{other, same}); got != same {
		t.Errorf("chooseDoc = %s, want same-directory %s", got.RelPath, same.RelPath)
	}

	// Several same-directory candidates: shallowest, shortest, then lexical,
	// independent of input order.
	c1 := &ofm.Doc{RelPath: "a/dup1.md"}
	c2 := &ofm.Doc{RelPath: "a/dup2.md"}
	if got := s.chooseDoc(src, []*ofm.Doc{c2, other, c1}); got != c1 {
		t.Errorf("chooseDoc tie-break = %s, want a/dup1.md", got.RelPath)
	}

	// No same-directory candidate: shallowest overall.
	src2 := &ofm.Doc{RelPath: "c/page.md"}
	shallow := &ofm.Doc{RelPath: "z/x.md"}
	deep := &ofm.Doc{RelPath: "a/b/x.md"}
	if got := s.chooseDoc(src2, []*ofm.Doc{deep, shallow}); got != shallow {
		t.Errorf("chooseDoc fallback = %s, want z/x.md", got.RelPath)
	}

	// Assets follow the same rule.
	if got := s.chooseAsset(src, []string{"b/pic.png", "a/pic.png"}); got != "a/pic.png" {
		t.Errorf("chooseAsset = %q, want a/pic.png", got)
	}
}

func TestPreferPathOrder(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"a/b", "a/b/c", true}, // shallower first
		{"aa", "a/b", true},    // depth wins over length
		{"a/b", "a/c", true},   // lexical tie-break
		{"a/c", "a/b", false},  // lexical tie-break reversed
	}
	for _, tc := range cases {
		if got := preferPath(tc.a, tc.b); got != tc.want {
			t.Errorf("preferPath(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestEmbedFinalization(t *testing.T) {
	// Cycle: a -> b -> a; the back edge is disabled.
	a := &ofm.Doc{RelPath: "a.md"}
	b := &ofm.Doc{RelPath: "b.md"}
	ab := &ofm.WikiLink{TargetDoc: b, Expand: true}
	ba := &ofm.WikiLink{TargetDoc: a, Expand: true}
	breakEmbedCycles([]*ofm.Doc{a, b}, map[*ofm.Doc][]*ofm.WikiLink{
		a: {ab},
		b: {ba},
	})
	if !ab.Expand || ba.Expand {
		t.Errorf("cycle break: ab=%v ba=%v, want true/false", ab.Expand, ba.Expand)
	}

	// Self embed is a cycle too.
	self := &ofm.Doc{RelPath: "self.md"}
	loop := &ofm.WikiLink{TargetDoc: self, Expand: true}
	breakEmbedCycles([]*ofm.Doc{self}, map[*ofm.Doc][]*ofm.WikiLink{self: {loop}})
	if loop.Expand {
		t.Error("self embed should not expand")
	}

	// Linear chain d0 -> d1 -> ... -> d6: only the edge that would exceed the
	// depth limit is disabled.
	const chainLen = 7
	docs := make([]*ofm.Doc, chainLen)
	for i := range docs {
		docs[i] = &ofm.Doc{RelPath: strings.Repeat("x", i) + ".md"}
	}
	embeds := make(map[*ofm.Doc][]*ofm.WikiLink, chainLen)
	links := make([]*ofm.WikiLink, 0, chainLen-1)
	for i := 0; i < chainLen-1; i++ {
		wl := &ofm.WikiLink{TargetDoc: docs[i+1], Expand: true}
		links = append(links, wl)
		embeds[docs[i]] = []*ofm.WikiLink{wl}
	}
	limitEmbedDepth(docs, embeds, maxEmbedDepth)
	if links[0].Expand {
		t.Error("edge from d0 should exceed maxEmbedDepth and be disabled")
	}
	for i := 1; i < len(links); i++ {
		if !links[i].Expand {
			t.Errorf("edge d%d -> d%d should stay expanded", i, i+1)
		}
	}

	// Math/mermaid needs propagate through expanded embeds only.
	docs[chainLen-1].HasMath = true
	docs[3].Mermaid = true
	s := &Site{Published: docs}
	s.propagateEmbedFlags(embeds)
	if s.useMath[docs[0]] {
		t.Error("d0's embed was disabled; it must not inherit math")
	}
	for i := 1; i < chainLen; i++ {
		if !s.useMath[docs[i]] {
			t.Errorf("d%d should inherit math through embeds", i)
		}
	}
	if !s.useMermaid[docs[1]] || s.useMermaid[docs[0]] {
		t.Error("mermaid propagation should follow the same expanded edges")
	}
}

func TestSearchEntry(t *testing.T) {
	e := newSearchEntry("a/b", "Title", " one\n\ttwo  three ", nil)
	if e.URL != "a/b" || e.Title != "Title" || e.Content != "one two three" {
		t.Errorf("unexpected search entry: %+v", e)
	}
	if e.Tags == nil || len(e.Tags) != 0 {
		t.Errorf("nil tags should become an empty slice, got %#v", e.Tags)
	}
	long := newSearchEntry("s", "T", strings.Repeat("x", maxSearchContent+10), []string{"tag"})
	if got := len([]rune(long.Content)); got != maxSearchContent {
		t.Errorf("content length = %d, want %d", got, maxSearchContent)
	}
	if !reflect.DeepEqual(long.Tags, []string{"tag"}) {
		t.Errorf("tags = %#v", long.Tags)
	}
}

func TestGraphTagNodesAndDeterminism(t *testing.T) {
	cfg := config.Default()
	cfg.Graph.RemoveTags = []string{"#secret"}
	s := &Site{
		Cfg: cfg,
		Published: []*ofm.Doc{
			{RelPath: "notes/a.md", Slug: "notes/a", Title: "A", Tags: []string{"public", "secret"}},
			{RelPath: "notes/b.md", Slug: "notes/b", Title: "B", Tags: []string{"public"}},
		},
	}
	s.edges = [][2]*ofm.Doc{{s.Published[0], s.Published[1]}}

	g := s.buildGraph()
	byID := map[string]GraphNode{}
	for _, n := range g.Nodes {
		byID[n.ID] = n
	}
	if _, ok := byID["tags/secret"]; ok {
		t.Error("removed tag should not become a graph node")
	}
	if n, ok := byID["tags/public"]; !ok || n.Degree != 2 || n.Group != "tags" {
		t.Errorf("public tag node = %+v, want degree 2 in group tags", n)
	}
	if n := byID["notes/a"]; n.Group != "notes" || n.Degree != 2 {
		t.Errorf("notes/a node = %+v, want group notes degree 2", n)
	}

	// Layout and node order are deterministic.
	if g2 := s.buildGraph(); !reflect.DeepEqual(g, g2) {
		t.Error("buildGraph is not deterministic")
	}
}

func TestNotePageJobsPropagatesRenderErrors(t *testing.T) {
	s := testSite(t)
	s.Published = []*ofm.Doc{{RelPath: "notes/bad.md", Slug: "notes/bad", Title: "Bad"}}
	boom := errors.New("render exploded")
	jobs, err := s.buildNotePageJobs(func(*ofm.Doc, string) ([]byte, error) {
		return nil, boom
	})
	if err == nil {
		t.Fatal("a note render failure must abort, not silently skip the page")
	}
	if !errors.Is(err, boom) {
		t.Errorf("error = %v, want it to wrap %v", err, boom)
	}
	if !strings.Contains(err.Error(), "notes/bad.md") {
		t.Errorf("error should name the failing note, got %v", err)
	}
	if jobs != nil {
		t.Errorf("jobs = %d, want nil on failure", len(jobs))
	}
}

func TestFailedNoteRenderKeepsPreviousOutput(t *testing.T) {
	out := t.TempDir()
	const marker = "previous successful output"
	oldFile := filepath.Join(out, "index.html")
	if err := os.WriteFile(oldFile, []byte(marker), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Vault = t.TempDir()
	engine := ofm.NewEngine(ofm.Options{})
	doc, _ := engine.ParseDoc("bad.md", []byte("# Bad\n"))
	boom := errors.New("note render failed")
	s := &Site{
		Cfg:       cfg,
		Engine:    engine,
		Root:      &TreeNode{IsFolder: true},
		Published: []*ofm.Doc{doc},
		renderNote: func(*ofm.Doc, string) ([]byte, error) {
			return nil, boom
		},
	}
	err := s.renderAndEmit(out)
	if !errors.Is(err, boom) {
		t.Fatalf("renderAndEmit error = %v, want %v", err, boom)
	}
	got, err := os.ReadFile(oldFile)
	if err != nil {
		t.Fatalf("old output was destroyed by the failed build: %v", err)
	}
	if string(got) != marker {
		t.Errorf("old output changed: %q, want %q", got, marker)
	}
}
