package ofm

import (
	"strings"
	"testing"

	"github.com/yuin/goldmark/ast"
)

func newTestEngine() *Engine {
	return NewEngine(Options{StrictLineBreaks: true, RawHTML: "allow"})
}

func collectWikiLinks(doc *Doc) []*WikiLink {
	var out []*WikiLink
	ast.Walk(doc.AST, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if wl, ok := n.(*WikiLink); ok {
				out = append(out, wl)
			}
		}
		return ast.WalkContinue, nil
	})
	return out
}

func TestWikiLinkSyntax(t *testing.T) {
	e := newTestEngine()
	doc, _ := e.ParseDoc("notes/a.md", []byte(
		"a [[Page|Alias]] b [[Note#Head|X]] c [[#Here]] d [[Note#^blk]] e ![[img.png|300x200]]"))
	links := collectWikiLinks(doc)
	if len(links) != 5 {
		t.Fatalf("got %d wikilinks, want 5", len(links))
	}
	type want struct {
		target, anchor, alias string
		embed                 bool
	}
	wants := []want{
		{"Page", "", "Alias", false},
		{"Note", "Head", "X", false},
		{"", "Here", "", false},
		{"Note", "^blk", "", false},
		{"img.png", "", "300x200", true},
	}
	for i, w := range wants {
		l := links[i]
		if l.Target != w.target || l.Anchor != w.anchor || l.Alias != w.alias || l.Embed != w.embed {
			t.Errorf("link %d = {%q %q %q %v}, want %+v", i, l.Target, l.Anchor, l.Alias, l.Embed, w)
		}
	}
}

func TestWikiLinkInTable(t *testing.T) {
	e := newTestEngine()
	doc, _ := e.ParseDoc("notes/a.md", []byte("| col |\n| --- |\n| [[Page\\|Alias]] |\n"))
	links := collectWikiLinks(doc)
	if len(links) != 1 {
		t.Fatalf("got %d wikilinks, want 1", len(links))
	}
	if links[0].Target != "Page" || links[0].Alias != "Alias" {
		t.Errorf("got target=%q alias=%q", links[0].Target, links[0].Alias)
	}
}

func TestCallout(t *testing.T) {
	e := newTestEngine()
	src := []byte("> [!NOTE]\n> hello **world**\n>\n> second line\n")
	doc, _ := e.ParseDoc("a.md", src)
	out, err := e.RenderToBytes(doc.Source, doc.AST)
	if err != nil {
		t.Fatal(err)
	}
	html := string(out)
	for _, want := range []string{
		`<div class="callout note" data-callout="note" data-callout-fold="">`,
		`<strong>world</strong>`,
		`<p>second line</p>`,
	} {
		if want != "" && !strings.Contains(html, want) {
			t.Errorf("output missing %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "[!NOTE]") {
		t.Errorf("callout marker should be removed:\n%s", html)
	}

	// Foldable callout with custom title.
	doc2, _ := e.ParseDoc("a.md", []byte("> [!warning]- Careful now\n> body\n"))
	out2, _ := e.RenderToBytes(doc2.Source, doc2.AST)
	if !strings.Contains(string(out2), `<div class="callout warning is-collapsible is-collapsed" data-callout="warning"`) {
		t.Errorf("collapsed callout markup wrong:\n%s", out2)
	}
	if !strings.Contains(string(out2), `Careful now`) {
		t.Errorf("custom title missing:\n%s", out2)
	}
}

func TestComments(t *testing.T) {
	src := []byte("a %%hidden%% b\n\n```\n%%keep%%\n```\n\n%%\nblock\n%%\nafter\n")
	out := string(StripComments(src))
	if strings.Contains(out, "hidden") || strings.Contains(out, "block") {
		t.Errorf("comments not stripped: %q", out)
	}
	if !strings.Contains(out, "%%keep%%") {
		t.Errorf("comment inside fenced code was stripped: %q", out)
	}
	if !strings.Contains(out, "after") {
		t.Errorf("text after block comment lost: %q", out)
	}
	if strings.Contains(out, "```") == false {
		t.Errorf("fence lost: %q", out)
	}
}

func TestHighlightMath(t *testing.T) {
	e := newTestEngine()
	doc, _ := e.ParseDoc("a.md", []byte("==hi== and $x^2$ and\n\n$$\na+b\n$$\n"))
	out, err := e.RenderToBytes(doc.Source, doc.AST)
	if err != nil {
		t.Fatal(err)
	}
	html := string(out)
	for _, want := range []string{`<span class="text-highlight">hi</span>`, `class="math math-inline">x^2</span>`, `class="math math-display">a+b</div>`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
	if !doc.HasMath {
		t.Error("HasMath not set")
	}
}

func TestHeadingIDsAndBlocks(t *testing.T) {
	e := newTestEngine()
	doc, _ := e.ParseDoc("a.md", []byte("## Hello World\n## Hello World\n\nSome text ^my-id\n"))
	if len(doc.Headings) != 2 {
		t.Fatalf("want 2 headings, got %d", len(doc.Headings))
	}
	if doc.Headings[0].ID != "hello-world" || doc.Headings[1].ID != "hello-world-1" {
		t.Errorf("ids = %q, %q", doc.Headings[0].ID, doc.Headings[1].ID)
	}
	if _, ok := doc.Blocks["my-id"]; !ok {
		t.Error("block id not collected")
	}
	out, _ := e.RenderToBytes(doc.Source, doc.AST)
	if !strings.Contains(string(out), `<p id="^my-id">Some text</p>`) {
		t.Errorf("block id paragraph not rendered with id:\n%s", out)
	}
}

func TestTagsAndFrontmatter(t *testing.T) {
	e := newTestEngine()
	doc, _ := e.ParseDoc("a.md", []byte("---\ntags: [fm-tag, other]\naliases:\n  - Alias One\n---\n\nText #inline/sub and #123 and #中文标签\n"))
	got := map[string]bool{}
	for _, tag := range doc.Tags {
		got[tag] = true
	}
	for _, want := range []string{"fm-tag", "other", "inline/sub", "中文标签"} {
		if !got[want] {
			t.Errorf("missing tag %q in %v", want, doc.Tags)
		}
	}
	if got["123"] {
		t.Errorf("numeric-only tag should be ignored: %v", doc.Tags)
	}
	if len(doc.Aliases) != 1 || doc.Aliases[0] != "Alias One" {
		t.Errorf("aliases = %v", doc.Aliases)
	}
}

func TestFootnote(t *testing.T) {
	e := newTestEngine()
	doc, _ := e.ParseDoc("a.md", []byte("text[^1]\n\n[^1]: note\n"))
	out, _ := e.RenderToBytes(doc.Source, doc.AST)
	if !strings.Contains(string(out), "footnote-ref") {
		t.Errorf("footnote not rendered:\n%s", out)
	}
}
