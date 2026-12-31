package site

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yychi/quartz-go/internal/config"
)

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBuildFixture(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md": "# Home\n\nWelcome [[notes/a]].\n",
		"notes/a.md": "---\ntags: [alpha]\n---\n# A\n\n" +
			"Link to [[b]], [[b#Section]], [[b#^blk1]], [[missing]], and [md](b.md).\n\n" +
			"![[pic.png|120]]\n\n![[b#Section]]\n",
		"notes/b.md":              "# B\n\n## Section\n\nHello section text.\n\nParagraph with block ^blk1\n",
		"notes/c.md":              "# C\n\n[[a]] and [md](a.md)\n",
		"notes/draft.md":          "---\ndraft: true\n---\n# Draft\n",
		"notes/links-to-draft.md": "# I2D\n\n[[draft]]\n",
		"folder/_index.md":        "# Folder\n\nintro [[a]]\n",
		"folder/child.md":         "# Child\n",
		"a/dup.md":                "# Dup A\n",
		"b/dup.md":                "# Dup B\n",
		"a/page.md":               "# Page\n\n[[dup]]\n",
		"assets/pic.png":          "PNGDATA",
	})

	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	cfg.Site.Title = "Test Site"
	cfg.Publish.Rules = []config.PublishRule{
		{Field: "draft", Equals: true, Action: "exclude"},
	}

	s, err := Build(cfg, out)
	if err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(b)
	}

	// Home page.
	home := read("index.html")
	if !strings.Contains(home, `href="./notes/a"`) {
		t.Errorf("home missing link to notes/a:\n%s", home)
	}
	if !strings.Contains(home, "Test Site") {
		t.Error("home missing site title")
	}

	// Note page: links, anchors, embed, image, backlinks.
	a := read("notes/a.html")
	for _, want := range []string{
		`href="../notes/b"`,
		`href="../notes/b#section"`,
		`href="../notes/b#^blk1"`,
		`class="internal internal-link broken"`,
		`src="../assets/pic.png"`,
		`width="120"`,
		`<blockquote class="transclude" data-url="../notes/b#section"`,
		`Hello section text.`,
		`id="transclude-1~section"`,
		`<div class="backlinks">`,
		`href="../notes/c"`,
		`href="../folder/"`,
	} {
		if !strings.Contains(a, want) {
			t.Errorf("notes/a.html missing %q", want)
		}
	}
	if strings.Contains(a, `href="../notes/missing"`) {
		t.Error("broken link should not be clickable")
	}
	if !strings.Contains(a, `class="popover-hint"`) {
		t.Error("article should carry popover-hint class")
	}
	if !strings.Contains(a, `class="graph"`) || !strings.Contains(a, `data-slug="notes/a"`) {
		t.Error("page should include the graph panel and data-slug")
	}

	// Graph data.
	gb, err := os.ReadFile(filepath.Join(out, "graph.json"))
	if err != nil {
		t.Fatal(err)
	}
	var graph GraphData
	if err := json.Unmarshal(gb, &graph); err != nil {
		t.Fatal(err)
	}
	if len(graph.Nodes) != 11 {
		t.Errorf("graph nodes = %d, want 11", len(graph.Nodes))
	}
	if len(graph.Links) != 6 {
		t.Errorf("graph links = %d, want 6", len(graph.Links))
	}
	byID := map[string]GraphNode{}
	for _, n := range graph.Nodes {
		byID[n.ID] = n
	}
	if n, ok := byID["notes/a"]; !ok || n.Degree != 5 || n.Group != "notes" {
		t.Errorf("unexpected graph node for notes/a: %+v", n)
	}
	if n, ok := byID["tags/alpha"]; !ok || n.Title != "#alpha" || n.URL != "tags/alpha" || n.Group != "tags" {
		t.Errorf("unexpected tag graph node: %+v", n)
	}
	if n, ok := byID["folder/index"]; !ok || n.URL != "folder/" {
		t.Errorf("unexpected folder index URL: %+v", n)
	}
	if n, ok := byID["index"]; !ok || n.URL != "" {
		t.Errorf("unexpected root URL: %+v", n)
	}

	// Stats.
	if s.Stats.Broken != 1 {
		t.Errorf("Broken = %d, want 1", s.Stats.Broken)
	}
	if s.Stats.Unpublished != 1 {
		t.Errorf("Unpublished = %d, want 1", s.Stats.Unpublished)
	}
	if s.Stats.Ambiguous != 1 {
		t.Errorf("Ambiguous = %d, want 1", s.Stats.Ambiguous)
	}

	// Draft exclusion and unpublished link handling.
	if _, err := os.Stat(filepath.Join(out, "notes", "draft.html")); !os.IsNotExist(err) {
		t.Error("draft page should not be emitted")
	}
	i2d := read("notes/links-to-draft.html")
	if !strings.Contains(i2d, "unpublished") {
		t.Errorf("link to draft not marked unpublished:\n%s", i2d)
	}

	// Folder page listing + tag page.
	folder := read("folder/index.html")
	if !strings.Contains(folder, "intro") || !strings.Contains(folder, `href="../folder/child"`) {
		t.Errorf("folder page missing content or listing:\n%s", folder)
	}
	tag := read("tags/alpha.html")
	if !strings.Contains(tag, `href="../notes/a"`) || !strings.Contains(tag, "Tag: alpha") {
		t.Errorf("tag page wrong:\n%s", tag)
	}

	// Asset copied.
	b, err := os.ReadFile(filepath.Join(out, "assets", "pic.png"))
	if err != nil || string(b) != "PNGDATA" {
		t.Errorf("asset not copied: %v %q", err, b)
	}

	// Ambiguous basename resolves to the same folder deterministically.
	page := read("a/page.html")
	if !strings.Contains(page, `href="../a/dup"`) {
		t.Errorf("ambiguous link should choose same-folder target:\n%s", page)
	}

	// Static assets and 404 exist.
	for _, rel := range []string{"404.html", "static/style.css", "static/app.js", "static/chroma.css", "static/katex/katex.min.js", "static/mermaid/mermaid.min.js"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing output %s: %v", rel, err)
		}
	}
}

func TestCanvasAndBasePages(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md": "# Home\n\n[[board.canvas]] and [base](data.base)\n",
		"note1.md": "---\ntitle: Note One\ntags: [alpha]\nstatus: done\n---\n# Note One\n\nSome body.\n",
		"board.canvas": `{"nodes":[{"id":"a","type":"text","text":"Hello **canvas**","x":0,"y":0,"width":200,"height":100},` +
			`{"id":"b","type":"file","file":"note1.md","x":300,"y":0,"width":200,"height":100}],` +
			`"edges":[{"id":"e","fromNode":"a","fromSide":"right","toNode":"b","toSide":"left","toEnd":"arrow"}]}`,
		"data.base": "filters:\n  and:\n    - 'file.hasTag(\"alpha\")'\nviews:\n  - type: table\n    name: Alpha\n" +
			"    order:\n      - file.name\n      - status\n  - type: list\n    name: Beta\n    order:\n      - file.name\n",
		"embedded.md":  "# Embedded\n\n```base\nfilters:\n  and:\n    - 'file.hasTag(\"alpha\")'\nviews:\n  - type: table\n    name: Inline\n    order:\n      - file.name\n      - status\n```\n",
		"baseembed.md": "# Base embed\n\n![[data.base]]\n\n![[data.base#Alpha]]\n",
	})

	// Disabled by default: no canvas/base pages are generated.
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "board.html")); !os.IsNotExist(err) {
		t.Error("canvas page should not be emitted when features.canvas is off")
	}
	if _, err := os.Stat(filepath.Join(out, "data.html")); !os.IsNotExist(err) {
		t.Error("base page should not be emitted when features.bases is off")
	}
	if b, err := os.ReadFile(filepath.Join(out, "embedded.html")); err != nil {
		t.Fatalf("embedded note should still render: %v", err)
	} else if strings.Contains(string(b), "bases-table") {
		t.Error("embedded base should stay a code block when features.bases is off")
	}

	// Enabled: both pages render and links resolve to them.
	cfg = config.Default()
	cfg.Vault = vault
	cfg.Out = out
	on := true
	cfg.Features.Canvas = &on
	cfg.Features.Bases = &on
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(out, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(b)
	}
	canvas := read("board.html")
	for _, want := range []string{
		`class="canvas-page"`, `class="canvas-node canvas-node-text"`,
		`class="canvas-node canvas-node-file"`, `canvas-edge`, `marker-end`,
		`Hello <strong>canvas</strong>`, `href="./note1"`, `Note One`,
	} {
		if !strings.Contains(canvas, want) {
			t.Errorf("canvas page missing %q", want)
		}
	}
	base := read("data.html")
	for _, want := range []string{
		`class="bases-table"`, `data-view-type="table"`, `Alpha`,
		`href="./note1"`, `Note One`, `done`,
	} {
		if !strings.Contains(base, want) {
			t.Errorf("base page missing %q", want)
		}
	}
	if strings.Contains(base, "Note Two") {
		t.Error("base filter should exclude untagged notes")
	}
	embed := read("embedded.html")
	for _, want := range []string{`class="bases-embed"`, `class="bases-table"`, `Inline`, `Note One`, `done`} {
		if !strings.Contains(embed, want) {
			t.Errorf("embedded base missing %q", want)
		}
	}
	if strings.Contains(embed, "Note Two") {
		t.Error("embedded base filter should exclude untagged notes")
	}
	// ![[File.base]] embeds every view; ![[File.base#View]] selects one.
	baseembed := read("baseembed.html")
	if n := strings.Count(baseembed, `class="bases-embed"`); n != 2 {
		t.Errorf("base file embeds = %d, want 2", n)
	}
	if n := strings.Count(baseembed, `class="bases-view"`); n != 3 {
		t.Errorf("embedded base views = %d, want 3 (2 + 1)", n)
	}
	if n := strings.Count(baseembed, ">Beta</h2>"); n != 1 {
		t.Errorf("view Beta rendered %d times, want 1", n)
	}
	if n := strings.Count(baseembed, ">Alpha</h2>"); n != 2 {
		t.Errorf("view Alpha rendered %d times, want 2", n)
	}
	home := read("index.html")
	for _, want := range []string{`href="./board"`, `href="./data"`} {
		if !strings.Contains(home, want) {
			t.Errorf("home missing link %q", want)
		}
	}
	// Explorer lists the extra pages too.
	if !strings.Contains(home, `data-for="board"`) || !strings.Contains(home, `data-for="data"`) {
		t.Error("explorer should list canvas/base pages")
	}
}

func TestExplorerFilter(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md":                  "# Home\n\n![[pic.png]]\n",
		"note.md":                   "# Note\n",
		"assets/pic.png":            "png-bytes",
		"assets/excalidraw/draw.md": "# Draw\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	cfg.Explorer.Exclude = []string{"assets/**"}
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(out, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(b)
	}
	home := read("index.html")
	if strings.Contains(home, `data-folderpath="assets"`) || strings.Contains(home, `data-for="assets/excalidraw/draw"`) {
		t.Error("explorer should hide the assets folder and its notes")
	}
	if !strings.Contains(home, `data-for="note"`) {
		t.Error("explorer should still list normal notes")
	}
	// The filter is explorer-only: the page and the referenced image remain.
	if _, err := os.Stat(filepath.Join(out, "assets", "excalidraw", "draw.html")); err != nil {
		t.Errorf("filtered page should still be generated: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "assets", "pic.png")); err != nil {
		t.Errorf("referenced image should still be copied: %v", err)
	}
	if !strings.Contains(home, "assets/pic.png") {
		t.Error("image reference should remain in the rendered note")
	}
}

func TestCustomSCSS(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	custom := filepath.Join(t.TempDir(), "custom.scss")
	scss := `$secondary: #112233;
$darkmode-secondary: #445566;
@include callout("idea", #ff6600);
.custom-rule { color: $secondary; }
`
	if err := os.WriteFile(custom, []byte(scss), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, vault, map[string]string{"index.md": "# Home\n"})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	cfg.CustomSCSS = custom
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(out, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(b)
	}
	css := read("static/style.css")
	for _, want := range []string{
		"--secondary: #112233;",
		"--secondary: #445566;",
		`[data-callout="idea"]`,
		"--color: #ff6600;",
		".custom-rule {",
		"color: #112233;",
		`[data-callout="note"]`,
		"--light: #faf8f8;",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("style.css missing %q", want)
		}
	}
	home := read("index.html")
	if !strings.Contains(home, `href="./static/style.css"`) {
		t.Error("index.html should link style.css")
	}
	if strings.Contains(home, "custom.css") {
		t.Error("custom.css should no longer be linked")
	}
	if _, err := os.Stat(filepath.Join(out, "static", "custom.css")); !os.IsNotExist(err) {
		t.Error("custom.css should not be generated")
	}
	if !strings.Contains(home, "fonts.googleapis.com") {
		t.Error("default Google Fonts link should remain")
	}
}

func TestUserStatic(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	userStatic := filepath.Join(t.TempDir(), "static")
	if err := os.MkdirAll(filepath.Join(userStatic, "fonts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userStatic, "fonts", "myfont.woff2"), []byte("fontdata"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, vault, map[string]string{"index.md": "# Home\n"})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	cfg.UserStatic = userStatic
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "static", "fonts", "myfont.woff2")); err != nil {
		t.Errorf("user static file should be copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "static", "app.js")); err != nil {
		t.Errorf("embedded static files should remain: %v", err)
	}
}

func TestCustomHead(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	head := filepath.Join(t.TempDir(), "custom-head.html")
	link := `<link rel="stylesheet" href="https://cdn.example/font.css">`
	if err := os.WriteFile(head, []byte(link), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, vault, map[string]string{"index.md": "# Home\n"})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	cfg.CustomHead = head
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	if !strings.Contains(html, link) {
		t.Error("custom head should be injected verbatim into <head>")
	}
	if strings.Index(html, link) > strings.Index(html, "</head>") {
		t.Error("custom head should be inside <head>")
	}
}

func TestCustomFooter(t *testing.T) {
	now := time.Now().Year()
	vault := t.TempDir()
	writeFiles(t, vault, map[string]string{"index.md": "# Home\n"})
	build := func(footer config.Footer) string {
		t.Helper()
		out := filepath.Join(t.TempDir(), "out")
		cfg := config.Default()
		cfg.Vault = vault
		cfg.Out = out
		cfg.Footer = footer
		if _, err := Build(cfg, out); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(out, "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	if html := build(config.Footer{}); !strings.Contains(html, "Created with") {
		t.Error("unconfigured footer should keep the built-in quartz-go footer")
	}
	if html := build(config.Footer{Since: now}); !strings.Contains(html, fmt.Sprintf("© %d", now)) {
		t.Error("since == current year should render a single year")
	}
	if html := build(config.Footer{Since: now - 1}); !strings.Contains(html, fmt.Sprintf("© %d - %d", now-1, now)) {
		t.Error("since only should render the year range")
	}
	if html := build(config.Footer{Since: now - 1, Content: "© {since} - {year} ❤️ Yychi"}); !strings.Contains(html, fmt.Sprintf("© %d - %d ❤️ Yychi", now-1, now)) {
		t.Error("custom content should substitute {since} and {year}")
	}
	if html := build(config.Footer{Since: now - 1, Content: "{years} Yychi"}); !strings.Contains(html, fmt.Sprintf("%d - %d Yychi", now-1, now)) {
		t.Error("custom content should substitute {years}")
	}
}
