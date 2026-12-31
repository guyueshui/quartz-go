package ofm

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestIsExternalDest(t *testing.T) {
	tests := []struct {
		dest string
		want bool
	}{
		{"https://example.com", true},
		{"//cdn.example.com/a", true},
		{"mailto:a@example.com", true},
		{"foo+1:bar", true},
		{"javascript:alert(1)", true},
		{"/local/path", false},
		{"local/path", false},
		{"#fragment", false},
		{"./x", false},
		{"../x", false},
		{"1abc:def", false},
		{"a/b:c", false},
		{"", false},
		{"  https://example.com  ", true},
	}
	for _, tt := range tests {
		if got := isExternalDest(tt.dest); got != tt.want {
			t.Errorf("isExternalDest(%q) = %v, want %v", tt.dest, got, tt.want)
		}
	}
}

func TestParseImageSize(t *testing.T) {
	tests := []struct {
		alias  string
		w, h   int
		wantOK bool
	}{
		{"", 0, 0, false},
		{"300", 300, 0, true},
		{"300x200", 300, 200, true},
		{"300X200", 300, 200, true},
		{" 300x200 ", 300, 200, true},
		{"0x1", 0, 0, false},
		{"-1", 0, 0, false},
		{"300x0", 0, 0, false},
		{"300x", 0, 0, false},
		{"300x200x1", 0, 0, false},
		{"abc", 0, 0, false},
	}
	for _, tt := range tests {
		w, h, ok := parseImageSize(tt.alias)
		if w != tt.w || h != tt.h || ok != tt.wantOK {
			t.Errorf("parseImageSize(%q) = (%d, %d, %v), want (%d, %d, %v)",
				tt.alias, w, h, ok, tt.w, tt.h, tt.wantOK)
		}
	}
}

func TestWikiDisplay(t *testing.T) {
	tests := []struct {
		name string
		link WikiLink
		want string
	}{
		{"alias wins", WikiLink{Target: "Page", Anchor: "Head", Alias: "Alias"}, "Alias"},
		{"target", WikiLink{Target: "Page", Anchor: "Head"}, "Page"},
		{"anchor", WikiLink{Anchor: "Here"}, "Here"},
		{"empty", WikiLink{}, ""},
	}
	for _, tt := range tests {
		if got := wikiDisplay(&tt.link); got != tt.want {
			t.Errorf("%s: wikiDisplay = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestSplitWikiContent(t *testing.T) {
	tests := []struct {
		raw                string
		target, anchor, al string
	}{
		{"Page", "Page", "", ""},
		{"Page|Alias", "Page", "", "Alias"},
		{"Note#Head|X", "Note", "Head", "X"},
		{"#Here", "", "Here", ""},
		{`Page\|Alias`, "Page", "", "Alias"},
		{" a # b | c ", "a", "b", "c"},
		{"|Alias", "", "", "Alias"},
	}
	for _, tt := range tests {
		target, anchor, alias := splitWikiContent(tt.raw)
		if target != tt.target || anchor != tt.anchor || alias != tt.al {
			t.Errorf("splitWikiContent(%q) = (%q, %q, %q), want (%q, %q, %q)",
				tt.raw, target, anchor, alias, tt.target, tt.anchor, tt.al)
		}
	}
}

func TestScanTagName(t *testing.T) {
	tests := []struct {
		rest string
		name string
		ok   bool
	}{
		{"tag", "tag", true},
		{"tag/", "tag", true},
		{"123", "", false},
		{"/", "", false},
		{"", "", false},
		{"中文/标签", "中文/标签", true},
		{"a-b_c9", "a-b_c9", true},
		{"tag/rest", "tag/rest", true},
	}
	for _, tt := range tests {
		name, ok := scanTagName([]byte(tt.rest))
		if name != tt.name || ok != tt.ok {
			t.Errorf("scanTagName(%q) = (%q, %v), want (%q, %v)",
				tt.rest, name, ok, tt.name, tt.ok)
		}
	}
}

func TestCalloutMarkup(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "empty note",
			body: "> [!NOTE]\n",
			want: `<div class="callout note" data-callout="note" data-callout-fold=""><div class="callout-title"><div class="callout-icon"></div><div class="callout-title-inner">Note</div></div><div class="callout-content">` + "\n</div>\n</div>\n",
		},
		{
			name: "folded custom title",
			body: "> [!warning]- Careful now\n> body\n",
			want: `<div class="callout warning is-collapsible is-collapsed" data-callout="warning" data-callout-fold="-"><div class="callout-title"><div class="callout-icon"></div><div class="callout-title-inner">Careful now</div><button type="button" class="fold-callout-icon" aria-expanded="false" aria-label="Toggle callout"></button></div><div class="callout-content">` + "\n<p>body</p>\n</div>\n</div>\n",
		},
		{
			name: "alias summary",
			body: "> [!summary]\n",
			want: `<div class="callout abstract" data-callout="abstract" data-callout-fold=""><div class="callout-title"><div class="callout-icon"></div><div class="callout-title-inner">Summary</div></div><div class="callout-content">` + "\n</div>\n</div>\n",
		},
		{
			name: "unknown type",
			body: "> [!unknown-type] Custom Title Here\n> x\n",
			want: `<div class="callout unknown-type" data-callout="unknown-type" data-callout-fold=""><div class="callout-title"><div class="callout-icon"></div><div class="callout-title-inner">Custom Title Here</div></div><div class="callout-content">` + "\n<p>x</p>\n</div>\n</div>\n",
		},
		{
			name: "expanded fold",
			body: "> [!tip]+ Tip title\n> tip body\n",
			want: `<div class="callout tip is-collapsible" data-callout="tip" data-callout-fold="+"><div class="callout-title"><div class="callout-icon"></div><div class="callout-title-inner">Tip title</div><button type="button" class="fold-callout-icon" aria-expanded="true" aria-label="Toggle callout"></button></div><div class="callout-content">` + "\n<p>tip body</p>\n</div>\n</div>\n",
		},
		{
			name: "multi-paragraph body",
			body: "> [!NOTE]\n> hello **world**\n>\n> second line\n",
			want: `<div class="callout note" data-callout="note" data-callout-fold=""><div class="callout-title"><div class="callout-icon"></div><div class="callout-title-inner">Note</div></div><div class="callout-content">` + "\n<p>hello <strong>world</strong></p>\n<p>second line</p>\n</div>\n</div>\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEngine()
			doc, _ := e.ParseDoc("a.md", []byte(tt.body))
			out, err := e.RenderToBytes(doc.Source, doc.AST)
			if err != nil {
				t.Fatal(err)
			}
			if got := string(out); got != tt.want {
				t.Errorf("markup mismatch\n got: %q\nwant: %q", got, tt.want)
			}
		})
	}
}

func TestWikiLinkUnavailableMarkup(t *testing.T) {
	e := newTestEngine()
	doc, _ := e.ParseDoc("a.md", []byte("[[Page]] [[#Here]] [[alias|gone]] [[alias|private]]\n"))
	links := collectWikiLinks(doc)
	if len(links) != 4 {
		t.Fatalf("got %d links, want 4", len(links))
	}
	links[0].Href = "/notes/page"
	links[0].Asset = true
	links[0].TargetDoc = &Doc{Title: "Page Title"}
	links[1].SamePage, links[1].Href = true, "#here"
	links[2].Broken = true
	links[3].Unpublished = true
	out, err := e.RenderToBytes(doc.Source, doc.AST)
	if err != nil {
		t.Fatal(err)
	}
	want := `<p><a class="internal internal-link asset alias" href="/notes/page">Page</a> <a class="internal internal-link" href="#here">Here</a> <span class="internal internal-link broken" title="Link not found: alias|gone">gone</span> <span class="internal internal-link unpublished" title="Page is not published">private</span></p>` + "\n"
	if got := string(out); got != want {
		t.Errorf("link markup mismatch\n got: %q\nwant: %q", got, want)
	}

	doc2, _ := e.ParseDoc("a.md", []byte("![[gone]]\n\n![[private]]\n"))
	embeds := collectWikiLinks(doc2)
	if len(embeds) != 2 {
		t.Fatalf("got %d embeds, want 2", len(embeds))
	}
	embeds[0].Broken = true
	embeds[1].Unpublished = true
	out2, err := e.RenderToBytes(doc2.Source, doc2.AST)
	if err != nil {
		t.Fatal(err)
	}
	want2 := `<span class="internal internal-link broken" title="Link not found: gone">gone</span>` +
		`<span class="internal internal-link unpublished">private</span>`
	if got := string(out2); got != want2 {
		t.Errorf("embed markup mismatch\n got: %q\nwant: %q", got, want2)
	}
}

const embedTargetBody = "---\ntitle: Target Title\n---\n# Target Title\n\nIntro para.\n\n## Section A\n\naaa\n\n## Section B\n\nbbb\n\nEnd block ^blk\n"

func TestRenderEmbeds(t *testing.T) {
	type testCase struct {
		name     string
		body     string
		setup    func(target *Doc, l *WikiLink)
		want     string
		contains []string
		absent   []string
	}
	asset := func(file, href string) func(*Doc, *WikiLink) {
		return func(_ *Doc, l *WikiLink) {
			l.Asset, l.AssetFile, l.Href = true, file, href
		}
	}
	expand := func(href, anchorKind, anchor string) func(*Doc, *WikiLink) {
		return func(target *Doc, l *WikiLink) {
			l.TargetDoc, l.Expand, l.Href = target, true, href
			l.AnchorKind, l.ResolvedAnchor = anchorKind, anchor
		}
	}
	tests := []testCase{
		{
			name:  "image with size",
			body:  "![[img.png|300x200]]\n",
			setup: asset("assets/img.png", "/assets/img.png"),
			want:  `<img class="internal-embed" src="/assets/img.png" alt="img.png" loading="lazy" width="300" height="200">`,
		},
		{
			name:  "image with alt",
			body:  "![[photo.jpg|alt text]]\n",
			setup: asset("assets/photo.jpg", "/assets/photo.jpg"),
			want:  `<img class="internal-embed" src="/assets/photo.jpg" alt="alt text" loading="lazy">`,
		},
		{
			name:  "audio",
			body:  "![[sound.mp3]]\n",
			setup: asset("assets/sound.mp3", "/assets/sound.mp3"),
			want:  `<audio class="internal-embed" controls src="/assets/sound.mp3"></audio>`,
		},
		{
			name:  "video",
			body:  "![[clip.mp4]]\n",
			setup: asset("assets/clip.mp4", "/assets/clip.mp4"),
			want:  `<video class="internal-embed" controls src="/assets/clip.mp4"></video>`,
		},
		{
			name:  "pdf",
			body:  "![[doc.pdf]]\n",
			setup: asset("assets/doc.pdf", "/assets/doc.pdf"),
			want:  `<iframe class="pdf-embed internal-embed" src="/assets/doc.pdf" loading="lazy"></iframe>`,
		},
		{
			name:  "generic asset link",
			body:  "![[data.txt|My file]]\n",
			setup: asset("assets/data.txt", "/assets/data.txt"),
			want:  `<a class="internal internal-link internal-embed asset-link" href="/assets/data.txt">My file</a>`,
		},
		{
			name:  "inline note embed falls back to link",
			body:  "inline ![[target]] here\n",
			setup: expand("/notes/target", "", ""),
			want:  `<p>inline <a class="internal internal-link" href="/notes/target">target</a> here</p>` + "\n",
		},
		{
			name: "collapsed note embed stays a link",
			body: "![[target]]\n",
			setup: func(target *Doc, l *WikiLink) {
				l.TargetDoc, l.Href = target, "/notes/target"
			},
			want: `<a class="internal internal-link" href="/notes/target">target</a>`,
		},
		{
			name:  "full note transclusion",
			body:  "![[target]]\n",
			setup: expand("/notes/target", "", ""),
			contains: []string{
				`<blockquote class="transclude" data-url="/notes/target" data-slug="notes/target">`,
				`<h1 class="markdown-embed-title">Target Title</h1>`,
				`<p>Intro para.</p>`,
				`<a class="internal internal-link transclude-src" href="/notes/target">Link to original</a></blockquote>`,
			},
		},
		{
			name:  "heading transclusion",
			body:  "![[target#Section A]]\n",
			setup: expand("/notes/target#section-a", "heading", "section-a"),
			contains: []string{
				`<h2 id="transclude-1~section-a">Section A`,
				`<p>aaa</p>`,
			},
			absent: []string{`markdown-embed-title`, `Section B`},
		},
		{
			name:  "block transclusion",
			body:  "![[target#^blk]]\n",
			setup: expand("/notes/target#^blk", "block", "blk"),
			contains: []string{
				`<p id="transclude-1~^blk">End block</p>`,
			},
			absent: []string{`markdown-embed-title`, `Intro para.`},
		},
		{
			name: "pre-rendered embed html at block level",
			body: "![[base.base]]\n",
			setup: func(_ *Doc, l *WikiLink) {
				l.EmbedHTML, l.Href = `<div class="base-embed"></div>`, "/notes/base"
			},
			want: `<div class="base-embed"></div>`,
		},
		{
			name: "pre-rendered embed html inside paragraph falls back to link",
			body: "inside ![[base.base]] here\n",
			setup: func(_ *Doc, l *WikiLink) {
				l.EmbedHTML, l.Href = `<div class="base-embed"></div>`, "/notes/base"
			},
			want: `<p>inside <a class="internal internal-link" href="/notes/base">base.base</a> here</p>` + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEngine()
			target, _ := e.ParseDoc("notes/target.md", []byte(embedTargetBody))
			doc, _ := e.ParseDoc("notes/source.md", []byte(tt.body))
			links := collectWikiLinks(doc)
			if len(links) != 1 {
				t.Fatalf("got %d wikilinks, want 1", len(links))
			}
			tt.setup(target, links[0])
			out, err := e.RenderToBytes(doc.Source, doc.AST)
			if err != nil {
				t.Fatal(err)
			}
			got := string(out)
			if tt.want != "" && got != tt.want {
				t.Errorf("output mismatch\n got: %q\nwant: %q", got, tt.want)
			}
			for _, sub := range tt.contains {
				if !strings.Contains(got, sub) {
					t.Errorf("output missing %q:\n%s", sub, got)
				}
			}
			for _, sub := range tt.absent {
				if strings.Contains(got, sub) {
					t.Errorf("output unexpectedly contains %q:\n%s", sub, got)
				}
			}
		})
	}
}

func TestHeadingSection(t *testing.T) {
	e := newTestEngine()
	doc, _ := e.ParseDoc("notes/target.md", []byte(embedTargetBody))
	tests := []struct {
		anchor   string
		contains []string
		absent   []string
	}{
		{"section-a", []string{"Section A", "aaa"}, []string{"Section B", "Intro para."}},
		{"section-b", []string{"Section B", "bbb"}, []string{"Section A", "Intro para."}},
		{"target-title", []string{"Target Title", "Intro para.", "Section A", "Section B", "End block"}, nil},
		{"missing", nil, []string{"Target Title"}},
	}
	for _, tt := range tests {
		nodes := HeadingSection(doc, tt.anchor)
		var got strings.Builder
		for _, n := range nodes {
			out, err := e.RenderToBytes(doc.Source, n)
			if err != nil {
				t.Fatal(err)
			}
			got.Write(out)
		}
		if tt.anchor == "missing" && len(nodes) != 0 {
			t.Errorf("missing anchor returned %d nodes", len(nodes))
		}
		for _, sub := range tt.contains {
			if !strings.Contains(got.String(), sub) {
				t.Errorf("anchor %q: output missing %q:\n%s", tt.anchor, sub, got.String())
			}
		}
		for _, sub := range tt.absent {
			if strings.Contains(got.String(), sub) {
				t.Errorf("anchor %q: output unexpectedly contains %q:\n%s", tt.anchor, sub, got.String())
			}
		}
	}
}

func TestFencedCodeBlockOutput(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "plain fence",
			body: "```\na\nb\n```\n",
			want: `<pre class="chroma light"><code><span class="line"><span class="cl">a</span></span><span class="line"><span class="cl">b</span></span></code></pre>` + "\n",
		},
		{
			name: "text language",
			body: "```txt\na\n```\n",
			want: `<pre class="chroma light"><code><span class="line"><span class="cl">a</span></span></code></pre>` + "\n",
		},
		{
			name: "mermaid",
			body: "```mermaid\ngraph TD;A-->B\n```\n",
			want: `<pre><code class="mermaid">graph TD;A--&gt;B` + "\n</code></pre>\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEngine()
			doc, _ := e.ParseDoc("a.md", []byte(tt.body))
			out, err := e.RenderToBytes(doc.Source, doc.AST)
			if err != nil {
				t.Fatal(err)
			}
			if got := string(out); got != tt.want {
				t.Errorf("output mismatch\n got: %q\nwant: %q", got, tt.want)
			}
		})
	}
}

func TestBaseHookRenderAndRestore(t *testing.T) {
	e := newTestEngine()
	const body = "```base\nfilters:\n```\n"
	doc, _ := e.ParseDoc("a.md", []byte(body))
	hook := func(source string) string { return `<div class="base-embed">` + source + `</div>` }
	out, err := e.RenderToBytesWithBaseHook(doc.Source, doc.AST, hook)
	if err != nil {
		t.Fatal(err)
	}
	want := "<div class=\"base-embed\">filters:\n</div>\n"
	if got := string(out); got != want {
		t.Errorf("hook output mismatch\n got: %q\nwant: %q", got, want)
	}
	out2, err := e.RenderToBytes(doc.Source, doc.AST)
	if err != nil {
		t.Fatal(err)
	}
	want2 := `<pre class="chroma light"><code><span class="line"><span class="cl">filters:` + "\n</span></span></code></pre>"
	if got := string(out2); got != want2 {
		t.Errorf("hook was not restored\n got: %q\nwant: %q", got, want2)
	}
}

func TestConcurrentBaseHookIsolation(t *testing.T) {
	e := newTestEngine()
	doc, _ := e.ParseDoc("a.md", []byte("```base\nx\n```\n"))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		tag := fmt.Sprintf("hook-%d", i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				want := "<div>" + tag + "</div>"
				out, err := e.RenderToBytesWithBaseHook(doc.Source, doc.AST, func(string) string { return want })
				if err != nil {
					t.Errorf("render: %v", err)
					return
				}
				if !strings.Contains(string(out), want) {
					t.Errorf("output leaked another hook:\n%s", out)
					return
				}
			}
		}()
	}
	wg.Wait()
	out, err := e.RenderToBytes(doc.Source, doc.AST)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "hook-") || !strings.Contains(string(out), `<pre class="chroma light">`) {
		t.Errorf("base hook leaked into later render:\n%s", out)
	}
}

func TestStripCommentsTable(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"inline", "a %%hidden%% b", "a  b"},
		{"unclosed block keeps newlines", "a %%unclosed\nnext\n", "a \n\n"},
		{"multiline block", "%%\nblock\n%%\nafter\n", "\n\n\nafter\n"},
		{"code span preserved", "`%%keep%%` and %%drop%%", "`%%keep%%` and "},
		{"multi-backtick code span", "``code ` %% keep %%`` %%drop%%", "``code ` %% keep %%`` "},
		{"unclosed backtick", "`unclosed %%gone%%", "`unclosed "},
		{"backtick fence", "```\n%%keep%%\n```\n%%drop%%\n", "```\n%%keep%%\n```\n\n"},
		{"tilde fence", "~~~\n%%keep%%\n~~~\n", "~~~\n%%keep%%\n~~~\n"},
		{"only marker", "%%%%", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(StripComments([]byte(tt.in))); got != tt.want {
				t.Errorf("StripComments(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestPlainTextFlatten(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "custom inline nodes",
			body: "[[Page|Alias]] [[Page]] [[#Here]] #tag ==hl== $x$ <https://example.com> `code` **bold**",
			want: "Alias Page Here #tag hl x https://example.com code bold",
		},
		{
			name: "math block keeps lines",
			body: "$$\na+b\nc\n$$\n",
			want: "a+b\nc\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEngine()
			doc, _ := e.ParseDoc("a.md", []byte(tt.body))
			if got := PlainText(doc.AST, doc.Source); got != tt.want {
				t.Errorf("PlainText = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderFresh(t *testing.T) {
	e := newTestEngine()
	out, err := e.RenderFresh([]byte("hi *there*\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(out), "<p>hi <em>there</em></p>\n"; got != want {
		t.Errorf("RenderFresh = %q, want %q", got, want)
	}
}

func TestParseDocMetadata(t *testing.T) {
	tests := []struct {
		name    string
		relPath string
		body    string
		want    func(t *testing.T, doc *Doc)
	}{
		{
			name:    "frontmatter title wins",
			relPath: "notes/a.md",
			body:    "---\ntitle: FM Title\n---\n# H1\n",
			want: func(t *testing.T, doc *Doc) {
				if doc.Title != "FM Title" {
					t.Errorf("Title = %q, want %q", doc.Title, "FM Title")
				}
				if len(doc.Headings) != 1 || doc.Headings[0].Text != "H1" {
					t.Errorf("Headings = %+v", doc.Headings)
				}
			},
		},
		{
			name:    "h1 does not become the title",
			relPath: "notes/a.md",
			body:    "# First\n\n# Second\n",
			want: func(t *testing.T, doc *Doc) {
				if doc.Title != "a" {
					t.Errorf("Title = %q, want file stem %q", doc.Title, "a")
				}
				if len(doc.Headings) != 2 || doc.Headings[0].ID != "first" || doc.Headings[1].ID != "second" {
					t.Errorf("Headings = %+v", doc.Headings)
				}
			},
		},
		{
			name:    "title from file name",
			relPath: "notes/My Note.md",
			body:    "plain body\n",
			want: func(t *testing.T, doc *Doc) {
				if doc.Title != "My Note" {
					t.Errorf("Title = %q, want %q", doc.Title, "My Note")
				}
			},
		},
		{
			name:    "tags and aliases",
			relPath: "notes/a.md",
			body:    "---\ntags: [alpha, Beta, alpha]\ntag: [Beta, delta]\naliases: [A, \" \"]\nalias: B\n---\n#alpha #BETA #gamma #alpha\n",
			want: func(t *testing.T, doc *Doc) {
				if got, want := strings.Join(doc.Tags, ","), "alpha,Beta,delta,gamma"; got != want {
					t.Errorf("Tags = %q, want %q", got, want)
				}
				if got, want := strings.Join(doc.Aliases, ","), "A,B"; got != want {
					t.Errorf("Aliases = %q, want %q", got, want)
				}
			},
		},
		{
			name:    "structure flags",
			relPath: "notes/a.md",
			body:    "# T\n\n$$x$$\n\n$$\na\n$$\n\n```mermaid\na\n```\n\npara ^bid\n",
			want: func(t *testing.T, doc *Doc) {
				if !doc.HasMath || !doc.Mermaid {
					t.Errorf("flags: HasMath=%v Mermaid=%v", doc.HasMath, doc.Mermaid)
				}
				if _, ok := doc.Blocks["bid"]; !ok {
					t.Errorf("Blocks missing bid: %v", doc.Blocks)
				}
				if len(doc.Headings) != 1 || doc.Headings[0].ID != "t" || doc.Headings[0].Text != "T" {
					t.Errorf("Headings = %+v", doc.Headings)
				}
			},
		},
		{
			name:    "malformed frontmatter warns",
			relPath: "notes/a.md",
			body:    "---\ntitle: [unclosed\n---\nhi\n",
			want: func(t *testing.T, doc *Doc) {
				if len(doc.FrontMatter) != 0 {
					t.Errorf("FrontMatter = %v, want empty", doc.FrontMatter)
				}
				if doc.Title != "a" {
					t.Errorf("Title = %q, want fallback %q", doc.Title, "a")
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEngine()
			doc, warn := e.ParseDoc(tt.relPath, []byte(tt.body))
			tt.want(t, doc)
			if tt.name == "malformed frontmatter warns" && !strings.HasPrefix(warn, "frontmatter: ") {
				t.Errorf("warn = %q, want frontmatter prefix", warn)
			}
		})
	}
}

func TestLinkHrefSafety(t *testing.T) {
	const icon = externalIconSVG
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "javascript link",
			body: "[x](javascript:alert(1))",
			want: `<p><a href="#" class="external external-link">x` + icon + `</a></p>` + "\n",
		},
		{
			name: "file link",
			body: "[local doc](file:///usr/share/doc/neomutt/manual.html)",
			want: `<p><a href="#" class="external external-link">local doc` + icon + `</a></p>` + "\n",
		},
		{
			name: "javascript autolink",
			body: "<javascript:alert(1)>",
			want: `<p><a href="#" class="external external-link">javascript:alert(1)` + icon + `</a></p>` + "\n",
		},
		{
			name: "relative link unchanged",
			body: "[relative](/diary/x)",
			want: `<p><a href="/diary/x" class="internal internal-link">relative</a></p>` + "\n",
		},
		{
			name: "escaped external link unchanged",
			body: "[external](https://example.com/a%20b)",
			want: `<p><a href="https://example.com/a%20b" class="external external-link">external` + icon + `</a></p>` + "\n",
		},
		{
			name: "escaped autolink unchanged",
			body: "<https://example.com/a%20b>",
			want: `<p><a href="https://example.com/a%20b" class="external external-link">https://example.com/a%20b` + icon + `</a></p>` + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEngine()
			doc, _ := e.ParseDoc("a.md", []byte(tt.body))
			out, err := e.RenderToBytes(doc.Source, doc.AST)
			if err != nil {
				t.Fatal(err)
			}
			if got := string(out); got != tt.want {
				t.Errorf("output mismatch\n got: %q\nwant: %q", got, tt.want)
			}
		})
	}
}
