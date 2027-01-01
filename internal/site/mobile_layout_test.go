package site

import (
	"strings"
	"testing"
)

// The footer used to live inside <main class="center">, which put it before
// the right sidebar (graph) on mobile and created a second grid track on
// desktop. Quartz v5 places it as its own grid child after the sidebars.
func TestFooterIsGridChildAfterRightSidebar(t *testing.T) {
	_, out := buildZhSite(t, map[string]string{
		"index.md": "---\ntitle: Home\n---\n\n# Hi\n",
	})
	page := readOutput(t, out, "index.html")

	centerStart := strings.Index(page, `<main class="center">`)
	centerEnd := strings.Index(page, `</main>`)
	if centerStart < 0 || centerEnd < 0 {
		t.Fatal("page missing <main class=\"center\">")
	}
	footerStart := strings.Index(page, `<footer>`)
	if footerStart < 0 {
		t.Fatal("page missing <footer>")
	}
	if footerStart > centerStart && footerStart < centerEnd {
		t.Error("footer must not be nested inside <main class=\"center\">")
	}
	rightStart := strings.Index(page, `<aside class="right sidebar">`)
	if rightStart < 0 {
		t.Fatal("page missing right sidebar")
	}
	if footerStart < rightStart {
		t.Error("footer should come after the right sidebar in document order")
	}
	if strings.Contains(page, `<div class="page-footer"></div>`+"\n    <footer>") {
		t.Error("footer div and <footer> should not be adjacent inside center")
	}

	css := readOutput(t, out, "static/style.css")
	for _, want := range []string{
		`grid-template-areas: "left center right" "left footer right";`,
		`grid-template-areas: "left" "center" "right" "footer";`,
		"#quartz-body > footer {",
		"grid-area: footer;",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("style.css missing grid rule %q", want)
		}
	}
}

// The mobile Explorer drawer slides in from the left (Quartz v5) instead of
// popping in; its inner list owns the scrolling so overscroll cannot chain
// back to the page behind it.
func TestMobileExplorerDrawerAnimationAndScroll(t *testing.T) {
	_, out := buildZhSite(t, map[string]string{
		"index.md":         "---\ntitle: Home\n---\n",
		"folder/a.md":      "---\ntitle: A\n---\n",
		"folder/deep/b.md": "---\ntitle: B\n---\n",
	})
	css := readOutput(t, out, "static/style.css")
	for _, want := range []string{
		".explorer:not(.collapsed) > .explorer-content {",
		"transform: translateX(0);",
		"transform: translateX(-100vw);",
		"transition: transform 200ms ease, visibility 200ms ease;",
		".explorer-content > .explorer-ul {",
		"overscroll-behavior: contain;",
		"flex: 0 0 34px;",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("style.css missing mobile drawer rule %q", want)
		}
	}
	// The lock lives on <html>, so the sticky top bar keeps its position.
	if !strings.Contains(css, "html.explorer-open {") {
		t.Error("scroll lock must target html.explorer-open")
	}
	if strings.Contains(css, "body.explorer-open") {
		t.Error("scroll lock must not target body: it drags the sticky top bar away")
	}
	if strings.Contains(css, "html.search-open body") || strings.Contains(css, "html.global-graph-open body") {
		t.Error("modal overlays should lock the root scroller only")
	}

	js := readOutput(t, out, "static/qg-ui.js")
	for _, want := range []string{
		"document.documentElement.classList.toggle('explorer-open', locked);",
		"document.documentElement.classList.remove('explorer-open');",
		"document.documentElement.classList.contains('explorer-open')",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("qg-ui.js missing drawer state line %q", want)
		}
	}
	if strings.Contains(js, "document.body.classList.toggle('explorer-open'") {
		t.Error("explorer state should live on <html>, not <body>")
	}
	spa := readOutput(t, out, "static/qg-spa.js")
	if !strings.Contains(spa, "document.documentElement.classList.remove('explorer-open')") {
		t.Error("SPA navigation must clear the drawer state on <html>")
	}
}

// Two front-end bugs found while reviewing the JS refactor: the explorer
// drawer's inert lock used to clear reader-mode's inert on the right sidebar,
// and normalizePath compared against a 10-character suffix for the
// 11-character "/index.html".
func TestFrontendStateFixes(t *testing.T) {
	_, out := buildZhSite(t, map[string]string{
		"index.md":    "---\ntitle: Home\n---\n",
		"folder/a.md": "---\ntitle: A\n---\n",
	})
	js := readOutput(t, out, "static/qg-ui.js")
	for _, want := range []string{
		"p.slice(-11) === '/index.html'",
		"QG.theme.applyReaderInert",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("qg-ui.js missing %q", want)
		}
	}
	if strings.Contains(js, "p.slice(-10)") {
		t.Error("normalizePath still uses the off-by-one index.html suffix")
	}
	theme := readOutput(t, out, "static/qg-theme.js")
	if !strings.Contains(theme, "applyReaderInert: applyReaderInert") {
		t.Error("theme must export applyReaderInert so the explorer can restore it")
	}
}
