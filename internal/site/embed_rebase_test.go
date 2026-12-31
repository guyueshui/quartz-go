package site

import (
	"encoding/json"
	stdhtml "html"
	"net/url"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/yychi/quartz-go/internal/config"
)

// attrVals returns the raw values of attr="..." in html.
func attrVals(html, attr string) []string {
	re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(attr) + `="([^"]*)"`)
	var out []string
	for _, m := range re.FindAllStringSubmatch(html, -1) {
		out = append(out, stdhtml.UnescapeString(m[1]))
	}
	return out
}

// resolvePageRef resolves ref the way a browser would from the page URL
// /<pageSlug> (without a trailing slash), returning the resolved path.
func resolvePageRef(pageSlug, ref string) string {
	slug := strings.Trim(pageSlug, "/")
	baseDir := path.Dir(slug)
	if baseDir == "." {
		baseDir = ""
	}
	if strings.HasSuffix(slug, "/index") || slug == "index" {
		baseDir = strings.TrimSuffix(slug, "/index")
		if slug == "index" {
			baseDir = ""
		}
	}
	base, err := url.Parse("/" + baseDir + "/")
	if err != nil {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	return base.ResolveReference(u).Path
}

func countAttr(html, attr, val string) int {
	return strings.Count(html, attr+`="`+stdhtml.EscapeString(val)+`"`)
}

// assertResolvedPath checks that every href/src value resolving to path
// resolves there from pageSlug, and returns the count of values that resolve
// to wantPath.
func assertResolvedPath(t *testing.T, html, pageSlug, attr, wantPath string) int {
	t.Helper()
	n := 0
	for _, v := range attrVals(html, attr) {
		if v == "" || strings.HasPrefix(v, "#") || strings.HasPrefix(v, "//") {
			continue
		}
		if strings.Contains(v, "://") || strings.HasPrefix(v, "mailto:") {
			continue
		}
		if got := resolvePageRef(pageSlug, v); got == wantPath {
			n++
		}
	}
	return n
}

// articleBody returns the article content of a built note page, excluding the
// explorer sidebar whose own links are not under test.
func articleBody(t *testing.T, page string) string {
	t.Helper()
	if i := strings.Index(page, `<article class="popover-hint">`); i >= 0 {
		if j := strings.Index(page[i:], "</article>"); j >= 0 {
			return page[i : i+j]
		}
	}
	// Extra pages (Canvas/Base) use the widget layout, which has no <article>.
	const open = `<div class="markdown-preview-view markdown-rendered">`
	i := strings.Index(page, open)
	if i < 0 {
		t.Fatalf("page has no article body")
	}
	return page[i:]
}

func canvasJSON(t *testing.T, nodes ...map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"nodes": nodes, "edges": []any{}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestTransclusionRebasesRelativeLinksToHostDepth covers a note transcluded
// into a host page at a different folder depth: markdown links, markdown
// images, relative wikilinks, wiki asset embeds, a "#Section" fragment embed
// and nested transclusions must all be emitted relative to the host page.
func TestTransclusionRebasesRelativeLinksToHostDepth(t *testing.T) {
	vault := t.TempDir()
	out := t.TempDir()
	writeFiles(t, vault, map[string]string{
		"index.md":        "# Home\n",
		"a/b/c/d/host.md": "# Host\n\n![[../embed]]\n\n![[../embed#Section]]\n",
		"a/b/c/embed.md": "# Embed\n\n## Section\n\n" +
			"[md sib](../sib.md)\n\n" +
			"![md img](../img/embed.png)\n\n" +
			"[[../sib|Wiki sib]]\n\n" +
			"![[../img/embed.png|80]]\n\n" +
			"![[../nested]]\n\n" +
			"## Other\n\nOther text.\n",
		"a/b/sib.md":        "# Sib\n\nSibling note.\n",
		"a/b/nested.md":     "# Nested\n\n[nested sib](nested-sib.md)\n\n![nested img](../img/nested.png)\n",
		"a/b/nested-sib.md": "# Nested Sib\n",
		"a/b/img/embed.png": "EMBEDPNG",
		"a/img/nested.png":  "NESTEDPNG",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	host := articleBody(t, readOutput(t, out, "a/b/c/d/host.html"))
	const hostSlug = "a/b/c/d/host"

	// Every occurrence rendered inside the two transclusions (whole note and
	// #Section fragment) must point at the real targets when resolved from
	// the host page.
	for _, c := range []struct {
		attr, val string
		want      int
	}{
		{"href", "../../../../a/b/sib", 4},          // 2 md links + 2 wikilinks
		{"src", "../../../../a/b/img/embed.png", 4}, // 2 md images + 2 wiki asset embeds
		{"href", "../../../../a/b/nested-sib", 2},   // nested note link, rendered twice
		{"src", "../../../../a/img/nested.png", 2},  // nested note image, rendered twice
		{"data-url", "../../../../a/b/nested", 2},   // nested transclusion wrapper, rendered twice
	} {
		if got := countAttr(host, c.attr, c.val); got != c.want {
			t.Errorf("%s=%q occurs %d times, want %d", c.attr, c.val, got, c.want)
		}
	}
	for _, wrong := range []string{
		`href="../../../a/b/sib"`,
		`src="../../../a/b/img/embed.png"`,
		`href="../a/b/nested-sib"`,
		`src="../a/img/nested.png"`,
		`data-url="../../../a/b/nested"`,
	} {
		if strings.Contains(host, wrong) {
			t.Errorf("host output still contains embed-relative %s\n%s", wrong, host)
		}
	}
	if got := assertResolvedPath(t, host, hostSlug, "href", "/a/b/sib"); got != 4 {
		t.Errorf("hrefs resolving to /a/b/sib = %d, want 4", got)
	}
	if got := assertResolvedPath(t, host, hostSlug, "src", "/a/b/img/embed.png"); got != 4 {
		t.Errorf("srcs resolving to /a/b/img/embed.png = %d, want 4", got)
	}
	if got := assertResolvedPath(t, host, hostSlug, "href", "/a/b/nested-sib"); got != 2 {
		t.Errorf("hrefs resolving to /a/b/nested-sib = %d, want 2", got)
	}
	if got := assertResolvedPath(t, host, hostSlug, "src", "/a/img/nested.png"); got != 2 {
		t.Errorf("srcs resolving to /a/img/nested.png = %d, want 2", got)
	}
	if got := assertResolvedPath(t, host, hostSlug, "href", "/a/a/b/sib"); got != 0 {
		t.Errorf("found %d href(s) resolving to the broken /a/a/b/sib", got)
	}
	// The internal resolution attributes must never leak into HTML output.
	full := readOutput(t, out, "a/b/c/d/host.html")
	for _, leak := range []string{"qg-href-source", "qg-href-root"} {
		if strings.Contains(full, leak) {
			t.Errorf("host page leaks internal attribute %s", leak)
		}
	}

	// The embedded note's own page keeps its original, source-relative hrefs.
	embed := articleBody(t, readOutput(t, out, "a/b/c/embed.html"))
	for _, want := range []string{
		`href="../../../a/b/sib"`,
		`src="../../../a/b/img/embed.png"`,
		`data-url="../../../a/b/nested"`,
	} {
		if !strings.Contains(embed, want) {
			t.Errorf("non-embedded page changed: missing %s", want)
		}
	}
	for _, wrong := range []string{
		`href="../../../../a/b/sib"`,
		`src="../../../../a/b/img/embed.png"`,
		`data-url="../../../../a/b/nested"`,
	} {
		if strings.Contains(embed, wrong) {
			t.Errorf("non-embedded page must not be rebased: %s", wrong)
		}
	}
}

// TestCanvasFileNodeRebasesEmbeddedLinks covers Canvas file nodes (whole note
// and subpath) that embed a note living at a different depth than the canvas.
func TestCanvasFileNodeRebasesEmbeddedLinks(t *testing.T) {
	vault := t.TempDir()
	out := t.TempDir()
	board := string(canvasJSON(t,
		map[string]any{"id": "whole", "type": "file", "file": "a/b/c/embed.md", "x": 0, "y": 0, "width": 200, "height": 100},
		map[string]any{"id": "section", "type": "file", "file": "a/b/c/embed.md", "subpath": "#Section", "x": 0, "y": 120, "width": 200, "height": 100},
	))
	writeFiles(t, vault, map[string]string{
		"index.md":             "# Home\n",
		"a/b/sib.md":           "# Sib\n",
		"a/b/c/embed.md":       "# Embed\n\n## Section\n\n[sib](../sib.md)\n\n![img](../img/embed.png)\n",
		"a/b/img/embed.png":    "EMBEDPNG",
		"a/b/c/d/board.canvas": board,
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	on := true
	cfg.Features.Canvas = &on
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	html := articleBody(t, readOutput(t, out, "a/b/c/d/board.html"))
	const pageSlug = "a/b/c/d/board"
	if got := countAttr(html, "href", "../../../../a/b/sib"); got != 2 {
		t.Errorf("href to sib occurs %d times, want 2\n%s", got, html)
	}
	if got := countAttr(html, "src", "../../../../a/b/img/embed.png"); got != 2 {
		t.Errorf("src of image occurs %d times, want 2\n%s", got, html)
	}
	for _, wrong := range []string{
		`href="../sib.md"`,
		`href="../sib"`,
		`src="../img/embed.png"`,
	} {
		if strings.Contains(html, wrong) {
			t.Errorf("canvas output still contains embed-relative %s", wrong)
		}
	}
	if got := assertResolvedPath(t, html, pageSlug, "href", "/a/b/sib"); got != 2 {
		t.Errorf("canvas hrefs resolving to /a/b/sib = %d, want 2", got)
	}
	if got := assertResolvedPath(t, html, pageSlug, "src", "/a/b/img/embed.png"); got != 2 {
		t.Errorf("canvas srcs resolving to /a/b/img/embed.png = %d, want 2", got)
	}
}

// TestCanvasTextNodeLinksResolveFromCanvasPage guards markdown links, images
// and wikilinks authored in a Canvas text node: they are parsed relative to the
// canvas and must be emitted relative to the canvas page itself.
func TestCanvasTextNodeLinksResolveFromCanvasPage(t *testing.T) {
	vault := t.TempDir()
	out := t.TempDir()
	text := "[text sib](../sib.md)\n\n![text img](../img/text.png)\n\n[[../sib|Wiki text sib]]\n"
	board := string(canvasJSON(t, map[string]any{"id": "t", "type": "text", "text": text, "x": 0, "y": 0, "width": 200, "height": 100}))
	writeFiles(t, vault, map[string]string{
		"index.md":           "# Home\n",
		"a/b/sib.md":         "# Sib\n",
		"a/b/img/text.png":   "TEXTPNG",
		"a/b/c/board.canvas": board,
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	on := true
	cfg.Features.Canvas = &on
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	html := articleBody(t, readOutput(t, out, "a/b/c/board.html"))
	const pageSlug = "a/b/c/board"
	if got := countAttr(html, "href", "../../../a/b/sib"); got != 2 {
		t.Errorf("text-node href to sib occurs %d times, want 2\n%s", got, html)
	}
	if got := countAttr(html, "src", "../../../a/b/img/text.png"); got != 1 {
		t.Errorf("text-node src occurs %d times, want 1\n%s", got, html)
	}
	if got := assertResolvedPath(t, html, pageSlug, "href", "/a/b/sib"); got != 2 {
		t.Errorf("text-node hrefs resolving to /a/b/sib = %d, want 2", got)
	}
	if got := assertResolvedPath(t, html, pageSlug, "src", "/a/b/img/text.png"); got != 1 {
		t.Errorf("text-node srcs resolving to /a/b/img/text.png = %d, want 1", got)
	}
}

// TestBlockEmbedRebasesLinks covers a "#^blk" block transclusion rendered on
// a host page at a different depth than the embedded note.
func TestBlockEmbedRebasesLinks(t *testing.T) {
	s := widgetsSite(t)
	widgetsDoc(t, s, "a/b/sib.md", "a/b/sib", "Sib", "# Sib\n", nil, nil, true)
	widgetsDoc(t, s, "a/b/c/embed.md", "a/b/c/embed", "Embed",
		"# Embed\n\nBlock with [blk sib](../sib.md) ^blk\n", nil, nil, true)
	host := widgetsDoc(t, s, "a/b/c/d/host.md", "a/b/c/d/host", "Host",
		"# Host\n\n![[../embed#^blk]]\n", nil, nil, true)
	s.resolveLinks()
	s.finalizeEmbeds()
	out, err := s.renderDocContent(host, host.Slug)
	if err != nil {
		t.Fatal(err)
	}
	html := string(out)
	if !strings.Contains(html, `href="../../../../a/b/sib"`) {
		t.Errorf("block embed href not rebased:\n%s", html)
	}
	if strings.Contains(html, `href="../../../a/b/sib"`) {
		t.Errorf("block embed kept embed-relative href:\n%s", html)
	}
}

// An embedded .base file is pre-rendered in the resolver against the note
// that embeds it. When that note is transcluded into a page at another depth,
// the base links must be rebased to the host page as well.
func TestTransclusionRebasesEmbeddedBaseLinks(t *testing.T) {
	vault := t.TempDir()
	out := t.TempDir()
	writeFiles(t, vault, map[string]string{
		"index.md":        "# Home\n",
		"a/b/c/d/host.md": "# Host\n\n![[../embed]]\n",
		"a/b/c/embed.md":  "# Embed\n\n![[data.base]]\n",
		"a/b/c/data.base": "views:\n  - type: table\n    name: All\n    order: [file.name]\n",
		"a/b/c/item.md":   "# Item\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	on := true
	cfg.Features.Bases = &on
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	host := articleBody(t, readOutput(t, out, "a/b/c/d/host.html"))
	if got := assertResolvedPath(t, host, "a/b/c/d/host", "href", "/a/b/c/item"); got == 0 {
		t.Errorf("embedded base link does not resolve from host page\n%s", host)
	}
	if got := assertResolvedPath(t, host, "a/b/c/d/host", "href", "/a/a/b/c/item"); got != 0 {
		t.Errorf("embedded base link resolved against the embed's depth: %d broken", got)
	}
}
