package ofm

import (
	"strings"
	"testing"
)

// renderFixture renders body with the given language after mutating each
// collected wiki link via setup.
func renderFixture(t *testing.T, lang, body string, setup func(*WikiLink)) string {
	t.Helper()
	e := NewEngine(Options{StrictLineBreaks: true, RawHTML: "allow", Lang: lang})
	doc, warn := e.ParseDoc("a.md", []byte(body))
	if warn != "" {
		t.Fatal(warn)
	}
	for _, l := range collectWikiLinks(doc) {
		setup(l)
	}
	out, err := e.RenderToBytes(doc.Source, doc.AST)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// The broken-link tooltip follows the same language rule as the site labels:
// any "zh" prefix selects Chinese, every other value keeps English.
func TestBrokenLinkTooltipLocalized(t *testing.T) {
	cases := []struct {
		lang string
		want string
	}{
		{"", `title="Link not found: gone"`},
		{"en", `title="Link not found: gone"`},
		{"ja-JP", `title="Link not found: gone"`},
		{"cn", `title="Link not found: gone"`},
		{"zh", `title="未找到链接: gone"`},
		{"zh-CN", `title="未找到链接: gone"`},
		{"zh-TW", `title="未找到链接: gone"`},
		{" ZH-cn ", `title="未找到链接: gone"`},
	}
	for _, tc := range cases {
		got := renderFixture(t, tc.lang, "[[gone]]", func(l *WikiLink) { l.Broken = true })
		if !strings.Contains(got, tc.want) {
			t.Errorf("lang=%q output %q missing %q", tc.lang, got, tc.want)
		}
	}
}

// The broken-link tooltip escapes the raw target, so a target containing HTML
// metacharacters cannot break out of the attribute.
func TestBrokenLinkTooltipEscapesTarget(t *testing.T) {
	got := renderFixture(t, "zh-CN", `[[a"b]]`, func(l *WikiLink) {
		l.Broken = true
		l.Raw = `a"b`
	})
	if !strings.Contains(got, `title="未找到链接: a&#34;b"`) {
		t.Errorf("tooltip should escape the raw target, got %q", got)
	}
}

// Unpublished links carry a localized tooltip in both languages; embeddings of
// unpublished notes stay bare (the old markup kept no title there).
func TestUnpublishedLinkTooltipLocalized(t *testing.T) {
	en := renderFixture(t, "en", "[[draft]]", func(l *WikiLink) { l.Unpublished = true })
	if !strings.Contains(en, `title="Page is not published"`) {
		t.Errorf("en unpublished output %q missing English tooltip", en)
	}
	zh := renderFixture(t, "zh-CN", "[[draft]]", func(l *WikiLink) { l.Unpublished = true })
	if !strings.Contains(zh, `title="页面未发布"`) {
		t.Errorf("zh unpublished output %q missing Chinese tooltip", zh)
	}
	if strings.Contains(zh, "Page is not published") {
		t.Errorf("zh unpublished output %q still contains English tooltip", zh)
	}

	for _, lang := range []string{"en", "zh-CN"} {
		got := renderFixture(t, lang, "![[draft]]", func(l *WikiLink) { l.Unpublished = true })
		if !strings.Contains(got, `<span class="internal internal-link unpublished">draft</span>`) {
			t.Errorf("lang=%q unpublished embed output %q changed markup", lang, got)
		}
		if strings.Contains(got, "title=") {
			t.Errorf("lang=%q unpublished embed output %q should carry no title", lang, got)
		}
	}
}

// Expanded note transclusions end with a localized link back to the source
// note; the English label is unchanged.
func TestTransclusionSourceLinkLocalized(t *testing.T) {
	for _, tc := range []struct {
		lang   string
		want   string
		absent string
	}{
		{"en", `<a class="internal internal-link transclude-src" href="/notes/target">Link to original</a>`, "指向原始笔记的链接"},
		{"zh-CN", `<a class="internal internal-link transclude-src" href="/notes/target">指向原始笔记的链接</a>`, "Link to original"},
	} {
		e := NewEngine(Options{StrictLineBreaks: true, RawHTML: "allow", Lang: tc.lang})
		target, warn := e.ParseDoc("notes/target.md", []byte(embedTargetBody))
		if warn != "" {
			t.Fatal(warn)
		}
		doc, warn := e.ParseDoc("notes/source.md", []byte("![[target]]\n"))
		if warn != "" {
			t.Fatal(warn)
		}
		links := collectWikiLinks(doc)
		if len(links) != 1 {
			t.Fatalf("got %d wikilinks, want 1", len(links))
		}
		links[0].TargetDoc, links[0].Expand, links[0].Href = target, true, "/notes/target"
		out, err := e.RenderToBytes(doc.Source, doc.AST)
		if err != nil {
			t.Fatal(err)
		}
		got := string(out)
		if !strings.Contains(got, tc.want) {
			t.Errorf("lang=%q output missing %q:\n%s", tc.lang, tc.want, got)
		}
		if strings.Contains(got, tc.absent) {
			t.Errorf("lang=%q output still contains %q", tc.lang, tc.absent)
		}
		if !strings.Contains(got, `<h1 class="markdown-embed-title">Target Title</h1>`) {
			t.Errorf("lang=%q transclusion lost the embedded note title:\n%s", tc.lang, got)
		}
	}
}

func TestDefaultCalloutTitlesLocalized(t *testing.T) {
	zh := renderFixture(t, "zh-CN", "> [!warning]\n> body\n", nil)
	if !strings.Contains(zh, `<div class="callout-title-inner">警告</div>`) {
		t.Errorf("zh callout title not localized: %s", zh)
	}
	if !strings.Contains(zh, `data-callout="warning"`) {
		t.Errorf("canonical callout type must stay in data-callout: %s", zh)
	}
	en := renderFixture(t, "en", "> [!warning]\n> body\n", nil)
	if !strings.Contains(en, `<div class="callout-title-inner">Warning</div>`) {
		t.Errorf("en callout title changed: %s", en)
	}
	custom := renderFixture(t, "zh-CN", "> [!my-type]\n> body\n", nil)
	if !strings.Contains(custom, `<div class="callout-title-inner">My type</div>`) {
		t.Errorf("unknown callout should keep English fallback: %s", custom)
	}
	alias := renderFixture(t, "zh-CN", "> [!tldr]\n> body\n", nil)
	if !strings.Contains(alias, `<div class="callout-title-inner">摘要</div>`) {
		t.Errorf("alias should use canonical zh label: %s", alias)
	}
}
