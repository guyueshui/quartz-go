package ofm

import (
	stdhtml "html"
	"net/url"
	"strings"
	"testing"
)

// markupIDs is the HTML shape extracted from a rendered page: every id in
// order and every same-document fragment link (href="#..."), decoded the way
// a browser resolves them.
type markupIDs struct {
	ids  []string
	href []string
}

func extractMarkupIDs(html string) markupIDs {
	var got markupIDs
	rewriteHTMLAttrs(html, func(_, attr, val string) (string, bool) {
		switch strings.ToLower(attr) {
		case "id":
			got.ids = append(got.ids, stdhtml.UnescapeString(val))
		case "href":
			if len(val) > 1 && val[0] == '#' {
				frag := stdhtml.UnescapeString(val[1:])
				if dec, err := url.PathUnescape(frag); err == nil {
					frag = dec
				}
				got.href = append(got.href, frag)
			}
		}
		return "", false
	})
	return got
}

// assertUniqueIDsAndAnchors checks the core invariant: every id occurs once,
// and every same-document link targets an id present in the rendered output.
func assertUniqueIDsAndAnchors(t *testing.T, html string) markupIDs {
	t.Helper()
	got := extractMarkupIDs(html)
	seen := map[string]int{}
	for _, id := range got.ids {
		if id == "" {
			t.Errorf("empty id in output:\n%s", html)
			continue
		}
		seen[id]++
		if seen[id] == 2 {
			t.Errorf("duplicate id %q in output:\n%s", id, html)
		}
	}
	for _, frag := range got.href {
		if frag == "" {
			continue
		}
		if seen[frag] == 0 {
			t.Errorf("fragment link #%s has no matching id in output:\n%s", frag, html)
		}
	}
	return got
}

// parseTestDocs parses named notes ("a" -> notes/a.md) and resolves every
// embed's TargetDoc/Anchor fields the way the site resolver does, so tests can
// exercise transclusion without importing internal/site.
func parseTestDocs(t *testing.T, bodies map[string]string) (*Engine, map[string]*Doc) {
	t.Helper()
	e := newTestEngine()
	docs := map[string]*Doc{}
	for name, body := range bodies {
		doc, _ := e.ParseDoc("notes/"+name+".md", []byte(body))
		docs[name] = doc
	}
	for _, doc := range docs {
		for _, wl := range collectWikiLinks(doc) {
			if !wl.Embed {
				continue
			}
			target := docs[wl.Target]
			if target == nil {
				continue
			}
			wl.TargetDoc = target
			wl.Expand = true
			wl.Href = "/notes/" + wl.Target
			if wl.Anchor == "" {
				continue
			}
			if strings.HasPrefix(wl.Anchor, "^") {
				wl.AnchorKind = "block"
				wl.ResolvedAnchor = strings.TrimPrefix(wl.Anchor, "^")
				wl.Href += "#^" + wl.ResolvedAnchor
				continue
			}
			for _, h := range target.Headings {
				if h.ID == wl.Anchor || h.Text == wl.Anchor {
					wl.AnchorKind = "heading"
					wl.ResolvedAnchor = h.ID
					wl.Href += "#" + h.ID
					break
				}
			}
		}
	}
	return e, docs
}

func renderTestDoc(t *testing.T, e *Engine, doc *Doc) string {
	t.Helper()
	out, err := e.RenderToBytes(doc.Source, doc.AST)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestTransclusionIDs(t *testing.T) {
	tests := []struct {
		name     string
		host     string
		notes    map[string]string
		contains []string
		absent   []string
	}{
		{
			name: "host and embed share a heading",
			host: "## Setup\n\nHost text with [jump](#setup).\n\n![[a]]\n",
			notes: map[string]string{
				"a": "## Setup\n\nTarget text with [jump](#setup).\n",
			},
			contains: []string{
				`<h2 id="setup">`,
				`<a href="#setup" class="internal internal-link">jump</a>`,
				`<h2 id="transclude-1~setup">`,
				`<a role="anchor" aria-hidden="true" tabindex="-1" data-no-popover href="#transclude-1~setup"`,
				`<a href="#transclude-1~setup" class="internal internal-link">jump</a>`,
				`data-url="/notes/a" data-slug="notes/a"`,
			},
		},
		{
			name: "same note embedded twice",
			host: "![[a]]\n\n![[a]]\n",
			notes: map[string]string{
				"a": "## Setup\n\nSee [jump](#setup) and footnote[^1].\n\n[^1]: first note.\n",
			},
			contains: []string{
				`id="transclude-1~setup"`,
				`id="transclude-2~setup"`,
				`href="#transclude-1~setup"`,
				`href="#transclude-2~setup"`,
				`id="transclude-1~fn:1"`,
				`id="transclude-2~fn:1"`,
			},
		},
		{
			name: "heading transclusion",
			host: "## Setup\n\n![[a#Setup]]\n",
			notes: map[string]string{
				"a": "## Setup\n\nInside [here](#setup).\n\n## Other\n\nElsewhere.\n",
			},
			contains: []string{
				`<h2 id="setup">`,
				`<h2 id="transclude-1~setup">`,
				`href="#transclude-1~setup"`,
			},
			absent: []string{`Elsewhere.`},
		},
		{
			name: "block transclusion",
			host: "Block ^blk\n\n![[a#^blk]]\n",
			notes: map[string]string{
				"a": "Intro.\n\nTarget block ^blk\n\nSee [block](#^blk).\n",
			},
			contains: []string{
				`<p id="^blk">Block</p>`,
				`<p id="transclude-1~^blk">Target block</p>`,
			},
		},
		{
			name: "footnote transclusion",
			host: "Host ref[^1].\n\n[^1]: Host note.\n\n![[a]]\n",
			notes: map[string]string{
				"a": "Target ref[^1].\n\n[^1]: Target note.\n",
			},
			contains: []string{
				`id="fn:1"`,
				`id="fnref:1"`,
				`id="transclude-1~fn:1"`,
				`id="transclude-1~fnref:1"`,
				`href="#transclude-1~fn:1"`,
				`href="#transclude-1~fnref:1"`,
			},
		},
		{
			name: "nested transclusion",
			host: "## Shared\n\n![[a]]\n",
			notes: map[string]string{
				"a": "## Shared\n\nA body[^a].\n\n[^a]: A note.\n\n![[b]]\n",
				"b": "## Shared\n\nB body.\n\n![[c]]\n",
				"c": "## Shared\n\nC body[^c].\n\n[^c]: C note.\n",
			},
		},
		{
			name: "prefix already present in host source is skipped",
			host: "Literal transclude-1~setup in prose.\n\n## Setup\n\n![[a]]\n",
			notes: map[string]string{
				"a": "## Setup\n",
			},
			contains: []string{
				`<h2 id="transclude-2~setup">`,
			},
			absent: []string{`id="transclude-1~setup"`},
		},
		{
			name: "prefix already present in target source is skipped",
			host: "![[a]]\n",
			notes: map[string]string{
				"a": "Literal transclude-1~setup in target prose.\n\n## Setup\n",
			},
			contains: []string{`<h2 id="transclude-2~setup">`},
			absent:   []string{`id="transclude-1~setup"`},
		},
		{
			name: "embedded raw html ids are namespaced",
			host: "## Shared\n\n![[a]]\n",
			notes: map[string]string{
				"a": "## Shared\n\n<div id=\"raw\">raw</div>\n",
			},
			contains: []string{`<div id="transclude-1~raw">raw</div>`},
		},
		{
			name: "duplicate ids inside one embedded note are de-duplicated",
			host: "![[a]]\n",
			notes: map[string]string{
				"a": "## Shared\n\n<div id=\"raw\">one</div>\n\n<div id=\"raw\">two</div>\n",
			},
			contains: []string{
				`id="transclude-1~raw"`,
				`id="transclude-1~raw-2"`,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bodies := map[string]string{}
			for k, v := range tt.notes {
				bodies[k] = v
			}
			e, docs := parseTestDocs(t, bodies)
			host, _ := e.ParseDoc("notes/host.md", []byte(tt.host))
			docs["host"] = host
			// Resolve embeds written in the host now that its links exist.
			for _, wl := range collectWikiLinks(host) {
				if !wl.Embed {
					continue
				}
				target := docs[wl.Target]
				wl.TargetDoc, wl.Expand, wl.Href = target, true, "/notes/"+wl.Target
				if wl.Anchor == "" {
					continue
				}
				if strings.HasPrefix(wl.Anchor, "^") {
					wl.AnchorKind, wl.ResolvedAnchor = "block", strings.TrimPrefix(wl.Anchor, "^")
					wl.Href += "#^" + wl.ResolvedAnchor
					continue
				}
				for _, h := range target.Headings {
					if h.ID == wl.Anchor || h.Text == wl.Anchor {
						wl.AnchorKind, wl.ResolvedAnchor = "heading", h.ID
						wl.Href += "#" + h.ID
						break
					}
				}
			}
			html := renderTestDoc(t, e, host)
			assertUniqueIDsAndAnchors(t, html)
			for _, sub := range tt.contains {
				if !strings.Contains(html, sub) {
					t.Errorf("output missing %q:\n%s", sub, html)
				}
			}
			for _, sub := range tt.absent {
				if strings.Contains(html, sub) {
					t.Errorf("output unexpectedly contains %q:\n%s", sub, html)
				}
			}
		})
	}
}

// TestTransclusionNestedPrefixes pins the layering of nested transclusions:
// the inner note's ids carry the prefix of every enclosing embed, so each
// expansion instance is independently addressable.
func TestTransclusionNestedPrefixes(t *testing.T) {
	e, docs := parseTestDocs(t, map[string]string{
		"a": "## Shared\n\nA body.\n\n![[b]]\n",
		"b": "## Shared\n\nB body.\n\n![[c]]\n",
		"c": "## Deep\n\nC body with [up](#deep).\n",
	})
	_ = e
	host, _ := e.ParseDoc("notes/host.md", []byte("## Shared\n\n![[a]]\n"))
	anchor := collectWikiLinks(host)[0]
	anchor.TargetDoc, anchor.Expand, anchor.Href = docs["a"], true, "/notes/a"
	html := renderTestDoc(t, e, host)
	assertUniqueIDsAndAnchors(t, html)
	for _, want := range []string{
		`id="shared"`,
		`id="transclude-1~shared"`,
		`id="transclude-1~transclude-2~shared"`,
		`id="transclude-1~transclude-2~transclude-3~deep"`,
		`href="#transclude-1~transclude-2~transclude-3~deep"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("output missing %q:\n%s", want, html)
		}
	}
}

// TestNonEmbeddedOutputUnchanged guards backward compatibility: a page without
// transclusions is rendered byte-for-byte as before (no prefixing and no
// document-level id rewrite).
func TestNonEmbeddedOutputUnchanged(t *testing.T) {
	e := newTestEngine()
	doc, _ := e.ParseDoc("notes/plain.md", []byte(
		"## Setup\n\n[x](#setup) and [! jump](#^blk)\n\nBlock ^blk\n\nRef[^1].\n\n[^1]: note.\n"))
	got := renderTestDoc(t, e, doc)
	if strings.Contains(got, "transclude-") {
		t.Errorf("plain page gained transclusion edge-case ids:\n%s", got)
	}
	for _, want := range []string{`id="setup"`, `href="#setup"`, `id="^blk"`, `id="fn:1"`, `id="fnref:1"`} {
		if !strings.Contains(got, want) {
			t.Errorf("plain page lost %q:\n%s", want, got)
		}
	}
}

func TestRewriteHTMLAttrsPreservesNonTagText(t *testing.T) {
	in := `<!-- <a id="in-comment"> -->` +
		`<script>var s = '<a id="in-script">';</script>` +
		`<p title="a>b" id='x'>t &amp; "q"</p>` +
		`<div data-x="<a id='nested'>">y</div>`
	out := rewriteHTMLAttrs(in, func(_, attr, val string) (string, bool) {
		if attr == "id" {
			return "p-" + val, true
		}
		return "", false
	})
	want := `<!-- <a id="in-comment"> -->` +
		`<script>var s = '<a id="in-script">';</script>` +
		`<p title="a>b" id='p-x'>t &amp; "q"</p>` +
		`<div data-x="<a id='nested'>">y</div>`
	if out != want {
		t.Errorf("rewriteHTMLAttrs mismatch\n got: %q\nwant: %q", out, want)
	}
}

func TestDedupeHTMLIDs(t *testing.T) {
	in := `<h2 id="a">A</h2><p id="a">dup</p><p id="a-2">existing</p><p id="a">dup2</p><a href="#a">go</a>`
	got := dedupeHTMLIDs(in)
	want := `<h2 id="a">A</h2><p id="a-2">dup</p><p id="a-2-2">existing</p><p id="a-3">dup2</p><a href="#a">go</a>`
	if got != want {
		t.Errorf("dedupeHTMLIDs mismatch\n got: %q\nwant: %q", got, want)
	}
}

func TestPrefixFragmentIDsRewritesIDREF(t *testing.T) {
	in := `<div id="raw"><span id="x">t</span><button aria-labelledby="raw x" aria-describedby="x" aria-controls="raw" for="x" headers="raw"></button><a href="#raw">go</a></div>`
	got := prefixFragmentIDs(in, "t1~")
	for _, want := range []string{
		`aria-labelledby="t1~raw t1~x"`,
		`aria-describedby="t1~x"`,
		`aria-controls="t1~raw"`,
		`for="t1~x"`,
		`headers="t1~raw"`,
		`href="#t1~raw"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("prefixed IDREF missing %q: %s", want, got)
		}
	}
}

func TestDedupeHTMLIDsRewritesScopedReferences(t *testing.T) {
	// A reference inside the renamed element's own subtree follows the new id;
	// an ambiguous reference elsewhere keeps pointing at the surviving id.
	in := `<h2 id="setup">A</h2><div id="setup"><a href="#setup">self</a><button aria-labelledby="setup"></button></div><a href="#setup">outer</a>`
	got := dedupeHTMLIDs(in)
	if !strings.Contains(got, `<div id="setup-2"><a href="#setup-2">self</a><button aria-labelledby="setup-2"></button></div>`) {
		t.Errorf("scoped refs not renamed with their element: %s", got)
	}
	if !strings.Contains(got, `<a href="#setup">outer</a>`) {
		t.Errorf("ambiguous outer ref should keep the remaining id: %s", got)
	}
}

func TestPrefixFragmentIDsRewritesSVGAndItemref(t *testing.T) {
	in := `<svg><defs><linearGradient id="g"></linearGradient></defs><rect fill="url(#g)"></rect></svg><div itemref="g x"><span id="x">t</span></div>`
	got := prefixFragmentIDs(in, "t1~")
	for _, want := range []string{
		`id="t1~g"`, `fill="url(#t1~g)"`, `itemref="t1~g t1~x"`, `id="t1~x"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("prefixed svg/itemref missing %q: %s", want, got)
		}
	}
}

func TestDedupeHTMLIDsRespectsImplicitParagraphClose(t *testing.T) {
	in := `<div id="x">first</div><p id="x">second<p>third</p><a href="#x">go</a>`
	got := dedupeHTMLIDs(in)
	if strings.Contains(got, `<a href="#x-2">go</a>`) {
		t.Errorf("reference outside the renamed <p> must keep the surviving id: %s", got)
	}
	if !strings.Contains(got, `<p id="x-2">second`) {
		t.Errorf("duplicate p id should still be renamed: %s", got)
	}
}

func TestRebaseEmbedHTML(t *testing.T) {
	in := `<a class="internal internal-link" href="../../../a/b/c/d/host">x</a><a href="../sib">s</a><a href="https://x/y">e</a><a href="#frag">f</a>`
	got := rebaseEmbedHTML(in, "a/b/c/embed", "a/b/c/d/host")
	if !strings.Contains(got, `href="./host"`) {
		t.Errorf("host link not rebased: %s", got)
	}
	if !strings.Contains(got, `href="../../sib"`) {
		t.Errorf("sibling link not rebased: %s", got)
	}
	if !strings.Contains(got, `href="https://x/y"`) || !strings.Contains(got, `href="#frag"`) {
		t.Errorf("absolute/fragment links must stay: %s", got)
	}
	if same := rebaseEmbedHTML(in, "a/b/embed", "a/b/embed"); same != in {
		t.Errorf("same slug must be a no-op: %s", same)
	}
}
