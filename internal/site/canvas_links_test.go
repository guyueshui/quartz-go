package site

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/yychi/quartz-go/internal/config"
)

func TestCanvasFileNodeSubpathAnchorAndSection(t *testing.T) {
	s := widgetsSite(t)
	widgetsDoc(t, s, "notes/alpha.md", "notes/alpha", "Alpha", "# Alpha\n\n## Details\n\nDetails body.\n\n## Other\n\nOther body.\n\nTarget paragraph ^blk1\n", nil, nil, true)

	raw := `{"nodes":[` +
		`{"id":"h","type":"file","file":"notes/alpha.md","subpath":"#Details","x":0,"y":0,"width":200,"height":100},` +
		`{"id":"b","type":"file","file":"notes/alpha.md","subpath":"#^blk1","x":0,"y":200,"width":200,"height":100},` +
		`{"id":"none","type":"file","file":"notes/alpha.md","x":0,"y":400,"width":200,"height":100}` +
		`],"edges":[]}`
	ep := &ExtraPage{RelPath: "notes/board.canvas", Slug: "notes/board", Title: "Board", Raw: []byte(raw)}
	out, err := s.renderCanvasPage(ep)
	if err != nil {
		t.Fatalf("renderCanvasPage: %v", err)
	}

	for _, want := range []string{
		`href="../notes/alpha#details"`,
		`href="../notes/alpha#^blk1"`,
		`Details body.`,
		`Target paragraph`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("canvas subpath output missing %q\n%s", want, out)
		}
	}
	// Two nodes carry a subpath and one embeds the whole note, so every body
	// appears twice except the sibling section, which only the whole-note node
	// contains.
	if n := strings.Count(out, "Details body."); n != 2 {
		t.Errorf("Details body appears %d times, want 2 (heading section + whole note)", n)
	}
	if n := strings.Count(out, "Target paragraph"); n != 2 {
		t.Errorf("Target paragraph appears %d times, want 2 (block + whole note)", n)
	}
	if n := strings.Count(out, "Other body."); n != 1 {
		t.Errorf("Other body appears %d times, want 1 (whole note only, no section leak)", n)
	}
}

func TestCanvasFileNodeSubpathBrokenFallsBackToWholeNote(t *testing.T) {
	s := widgetsSite(t)
	widgetsDoc(t, s, "notes/alpha.md", "notes/alpha", "Alpha", "# Alpha\n\nWhole body.\n", nil, nil, true)

	raw := `{"nodes":[{"id":"f","type":"file","file":"notes/alpha.md","subpath":"#Missing","x":0,"y":0,"width":200,"height":100}],"edges":[]}`
	ep := &ExtraPage{RelPath: "notes/board.canvas", Slug: "notes/board", Title: "Board", Raw: []byte(raw)}
	out, err := s.renderCanvasPage(ep)
	if err != nil {
		t.Fatalf("renderCanvasPage: %v", err)
	}
	if !strings.Contains(out, `href="../notes/alpha#missing"`) {
		t.Errorf("broken subpath should keep a deterministic anchor: %s", out)
	}
	if !strings.Contains(out, "Whole body.") {
		t.Errorf("broken subpath should fall back to the whole note: %s", out)
	}
}

func TestCanvasLinkNodeResolvesVaultRelativeLinks(t *testing.T) {
	s := widgetsSite(t)
	widgetsDoc(t, s, "notes/alpha.md", "notes/alpha", "Alpha", "# Alpha\n\n## Details\n\nText.\n", nil, nil, true)
	widgetsDoc(t, s, "notes/private.md", "notes/private", "Private", "secret", nil, nil, false)

	extra := &ExtraPage{RelPath: "refs/data.base", Slug: "refs/data", Title: "Data", Raw: []byte("views: []")}
	s.ExtraPages = append(s.ExtraPages, extra)
	s.extraByPath[normalizeRel(extra.RelPath)] = extra
	s.extraByBase[normalizeName("data.base")] = []*ExtraPage{extra}
	s.extraByNoExt[normalizeName("data")] = []*ExtraPage{extra}
	s.AssetByPath["images/pic.png"] = "images/pic.png"
	s.AssetByBase[normalizeName(path.Base("images/pic.png"))] = []string{"images/pic.png"}

	node := func(id, url string) string {
		return `{"id":"` + id + `","type":"link","url":"` + url + `","x":0,"y":0,"width":100,"height":100}`
	}
	raw := `{"nodes":[` +
		node("doc", "alpha.md#Details") + `,` +
		node("docplain", "alpha.md") + `,` +
		node("pic", "../images/pic.png") + `,` +
		node("base", "refs/data.base") + `,` +
		node("missing", "missing.md") + `,` +
		node("private", "private.md") + `,` +
		node("fragment", "#Details") + `,` +
		node("ext", "https://example.com/?a=1&b=<2>") +
		`],"edges":[]}`
	ep := &ExtraPage{RelPath: "notes/board.canvas", Slug: "notes/board", Title: "Board", Raw: []byte(raw)}
	out, err := s.renderCanvasPage(ep)
	if err != nil {
		t.Fatalf("renderCanvasPage: %v", err)
	}

	for _, want := range []string{
		`<div class="canvas-node-content canvas-node-link"><a class="internal internal-link" href="../notes/alpha#details">alpha.md#Details</a></div>`,
		`<div class="canvas-node-content canvas-node-link"><a class="internal internal-link" href="../notes/alpha">alpha.md</a></div>`,
		`<div class="canvas-node-content canvas-node-link"><a class="internal internal-link asset" href="../images/pic.png">../images/pic.png</a></div>`,
		`<div class="canvas-node-content canvas-node-link"><a class="internal internal-link" href="../refs/data">refs/data.base</a></div>`,
		`<div class="canvas-node-content canvas-node-link"><span class="internal internal-link broken">missing.md</span></div>`,
		`<div class="canvas-node-content canvas-node-link"><span class="internal internal-link unpublished">private.md</span></div>`,
		`href="#Details"`,
		`<div class="canvas-node-content canvas-node-link"><a class="external external-link" href="https://example.com/?a=1&amp;b=&lt;2&gt;">https://example.com/?a=1&amp;b=&lt;2&gt;</a></div>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("canvas link node output missing %q\n%s", want, out)
		}
	}
	// Relative links must no longer be emitted as external links.
	for _, bad := range []string{
		`class="external external-link" href="alpha.md"`,
		`class="external external-link" href="alpha.md#Details"`,
		`class="external external-link" href="../images/pic.png"`,
		`class="external external-link" href="missing.md"`,
	} {
		if strings.Contains(out, bad) {
			t.Errorf("relative canvas link still rendered external: %q", bad)
		}
	}
	if !s.ReferencedAssets["images/pic.png"] {
		t.Error("relative link to an asset should mark it referenced")
	}
	edges := map[[2]string]bool{}
	for _, e := range s.extraEdges {
		edges[e] = true
	}
	for _, want := range [][2]string{{"notes/board", "notes/alpha"}, {"notes/board", "refs/data"}} {
		if !edges[want] {
			t.Errorf("missing extra edge %v in %v", want, s.extraEdges)
		}
	}
}

// Regression: a canvas link node used to emit its URL verbatim, so a
// javascript: URL produced a clickable script link on the static page.
func TestCanvasLinkNodeNeutralisesDangerousSchemes(t *testing.T) {
	s := widgetsSite(t)
	raw := `{"nodes":[` +
		`{"id":"js","type":"link","url":"javascript:alert(1)","x":0,"y":0,"width":100,"height":100},` +
		`{"id":"data","type":"link","url":"data:text/html,<script>alert(1)</script>","x":0,"y":0,"width":100,"height":100},` +
		`{"id":"empty","type":"link","url":"","x":0,"y":0,"width":100,"height":100},` +
		`{"id":"proto","type":"link","url":"//example.com/x","x":0,"y":0,"width":100,"height":100}` +
		`],"edges":[]}`
	ep := &ExtraPage{RelPath: "notes/board.canvas", Slug: "notes/board", Title: "Board", Raw: []byte(raw)}
	out, err := s.renderCanvasPage(ep)
	if err != nil {
		t.Fatalf("renderCanvasPage: %v", err)
	}
	for _, bad := range []string{`href="javascript:`, `href="data:`} {
		if strings.Contains(out, bad) {
			t.Errorf("dangerous href leaked into canvas output: %q\n%s", bad, out)
		}
	}
	if !strings.Contains(out, `<a class="external external-link" href="#">javascript:alert(1)</a>`) {
		t.Errorf("javascript link should be neutralised to #: %s", out)
	}
	if !strings.Contains(out, `<a class="external external-link" href="#">data:text/html,&lt;script&gt;alert(1)&lt;/script&gt;</a>`) {
		t.Errorf("data link should be neutralised to #: %s", out)
	}
	if !strings.Contains(out, `<span class="internal internal-link broken"></span>`) {
		t.Errorf("empty URL link should render as a broken span: %s", out)
	}
	if !strings.Contains(out, `<a class="external external-link" href="//example.com/x">//example.com/x</a>`) {
		t.Errorf("protocol-relative URL should stay external: %s", out)
	}
}

func TestCanvasSamePageAnchorResolvesAgainstRenderedHeadings(t *testing.T) {
	s := widgetsSite(t)
	widgetsDoc(t, s, "notes/embedded.md", "notes/embedded",
		"Embedded", "# Embedded\n\n## Details\n\n## Only In Note\n\nBody.\n", nil, nil, true)
	widgetsDoc(t, s, "notes/hidden.md", "notes/hidden", "Hidden", "# Hidden\n\n## Secret\n", nil, nil, false)

	raw := `{"nodes":[` +
		`{"id":"text","type":"text","text":"## Text Heading\n\nSome text.","x":0,"y":0,"width":200,"height":100},` +
		`{"id":"heading-link","type":"link","url":"#Details","x":0,"y":100,"width":200,"height":50},` +
		`{"id":"text-link","type":"link","url":"#Text%20Heading","x":0,"y":150,"width":200,"height":50},` +
		`{"id":"exact-link","type":"link","url":"#text-heading","x":0,"y":200,"width":200,"height":50},` +
		`{"id":"whole","type":"file","file":"notes/embedded.md","x":0,"y":250,"width":200,"height":100},` +
		`{"id":"section","type":"file","file":"notes/embedded.md","subpath":"#Details","x":0,"y":350,"width":200,"height":100},` +
		`{"id":"block","type":"file","file":"notes/embedded.md","subpath":"#^missing","x":0,"y":450,"width":200,"height":100},` +
		`{"id":"missing","type":"link","url":"#Missing","x":0,"y":550,"width":200,"height":50},` +
		`{"id":"hidden-link","type":"link","url":"#Secret","x":0,"y":600,"width":200,"height":50},` +
		`{"id":"block-link","type":"link","url":"#^blk1","x":0,"y":650,"width":200,"height":50},` +
		`{"id":"empty-link","type":"link","url":"#","x":0,"y":700,"width":200,"height":50}` +
		`],"edges":[]}`
	ep := &ExtraPage{RelPath: "notes/board.canvas", Slug: "notes/board", Title: "Board", Raw: []byte(raw)}
	out, err := s.renderCanvasPage(ep)
	if err != nil {
		t.Fatalf("renderCanvasPage: %v", err)
	}

	for _, want := range []string{
		`href="#details">#Details</a>`,
		`href="#text-heading">#Text%20Heading</a>`,
		`href="#text-heading">#text-heading</a>`,
		`href="#Missing">#Missing</a>`,
		`href="#Secret">#Secret</a>`,
		`href="#^blk1">#^blk1</a>`,
		`href="#">#</a>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("canvas same-page link output missing %q\n%s", want, out)
		}
	}

	var missing, secret bool
	for _, w := range s.Stats.Warnings {
		if strings.Contains(w, "broken heading reference: notes/board.canvas#Missing") {
			missing = true
		}
		if strings.Contains(w, "#Secret") {
			secret = true
		}
	}
	if !missing {
		t.Errorf("missing canvas heading should warn, warnings = %v", s.Stats.Warnings)
	}
	if !secret {
		t.Errorf("heading of an unpublished note must not resolve, warnings = %v", s.Stats.Warnings)
	}
}

func TestCanvasSamePageAnchorIgnoresHeadingsOutsideEmbeddedSection(t *testing.T) {
	s := widgetsSite(t)
	widgetsDoc(t, s, "notes/embedded.md", "notes/embedded",
		"Embedded", "# Embedded\n\n## Inside\n\nBody.\n\n## Outside\n\nOther.\n", nil, nil, true)
	raw := `{"nodes":[` +
		`{"id":"section","type":"file","file":"notes/embedded.md","subpath":"#Inside","x":0,"y":0,"width":200,"height":100},` +
		`{"id":"link","type":"link","url":"#Inside","x":0,"y":150,"width":200,"height":50},` +
		`{"id":"out","type":"link","url":"#Outside","x":0,"y":200,"width":200,"height":50}` +
		`],"edges":[]}`
	ep := &ExtraPage{RelPath: "notes/board.canvas", Slug: "notes/board", Title: "Board", Raw: []byte(raw)}
	out, err := s.renderCanvasPage(ep)
	if err != nil {
		t.Fatalf("renderCanvasPage: %v", err)
	}
	if !strings.Contains(out, `href="#inside">#Inside</a>`) {
		t.Errorf("heading inside the embedded section should resolve: %s", out)
	}
	if !strings.Contains(out, `href="#Outside">#Outside</a>`) {
		t.Errorf("heading outside the embedded section should stay unresolved: %s", out)
	}
	if strings.Contains(out, `id="outside"`) || strings.Contains(out, `id="embedded"`) {
		t.Errorf("embedded section should render only the selected heading: %s", out)
	}
}

func TestCanvasContainerIsFocusableRegion(t *testing.T) {
	s := widgetsSite(t)
	out, err := s.renderCanvasPage(&ExtraPage{RelPath: "x.canvas", Slug: "x", Raw: []byte("{}")})
	if err != nil {
		t.Fatalf("renderCanvasPage: %v", err)
	}
	if !strings.Contains(out, `<div class="canvas-container" role="region" aria-label="Canvas" tabindex="0" data-enable-interaction="true"`) {
		t.Errorf("canvas container missing region role/label/tabindex: %s", out)
	}

	zh := widgetsSite(t)
	zh.Cfg.Site.Lang = "zh-CN"
	out, err = zh.renderCanvasPage(&ExtraPage{RelPath: "x.canvas", Slug: "x", Raw: []byte("{}")})
	if err != nil {
		t.Fatalf("renderCanvasPage: %v", err)
	}
	if !strings.Contains(out, `role="region" aria-label="画布" tabindex="0"`) {
		t.Errorf("zh canvas container label missing: %s", out)
	}
}

// A canvas page shares one render session across nodes, so transclusion id
// prefixes keep counting instead of restarting at 1 per node.
func TestCanvasNodesShareTransclusionPrefixes(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md": "# Home\n",
		"inner.md": "## Shared\n\nInner body.\n",
		"outer.md": "## Shared\n\n![[inner]]\n\n## Other\n",
		"board.canvas": `{"nodes":[` +
			`{"id":"a","type":"file","file":"outer.md","x":0,"y":0,"width":200,"height":100},` +
			`{"id":"b","type":"file","file":"outer.md","x":0,"y":120,"width":200,"height":100}` +
			`],"edges":[]}`,
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	on := true
	cfg.Features.Canvas = &on
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	page := readOutput(t, out, "board.html")
	ids := map[string]int{}
	for _, m := range regexp.MustCompile(`\sid="([^"]*)"`).FindAllStringSubmatch(page, -1) {
		ids[m[1]]++
		if ids[m[1]] == 2 {
			t.Errorf("duplicate id %q on canvas page", m[1])
		}
	}
	if len(ids) == 0 {
		t.Fatal("no ids rendered")
	}
	transcludeIDs := 0
	for id := range ids {
		if strings.HasPrefix(id, "transclude-") {
			transcludeIDs++
		}
	}
	if transcludeIDs < 2 {
		t.Errorf("expected distinct transcluded ids across both canvas nodes, got %v", ids)
	}
}
