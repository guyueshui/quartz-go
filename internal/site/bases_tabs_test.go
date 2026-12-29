package site

import (
	"strings"
	"testing"
)

const basesTabsMultiYAML = `
filters: 'file.hasTag("alpha") || file.hasTag("beta")'
views:
  - type: table
    name: Alpha & <one>
    order: [file.name, status]
  - type: cards
    name: Beta "two"
    order: [file.name, status]
  - type: list
    name: Gamma
    order: [file.name, status]
`

func TestBaseViewTabsMultiViewMarkup(t *testing.T) {
	s, _, _, ep := widgetsBaseFixture(t)
	out, err := s.renderBaseHTML(ep, []byte(basesTabsMultiYAML))
	if err != nil {
		t.Fatalf("renderBaseHTML: %v", err)
	}

	// Tab bar sits inside .bases-page and before .bases-view-container.
	pageAt := strings.Index(out, `<div class="bases-page">`)
	tabsAt := strings.Index(out, `<div class="bases-tabs" role="tablist" aria-label="Views">`)
	containerAt := strings.Index(out, `<div class="bases-view-container">`)
	if pageAt < 0 || tabsAt < 0 || containerAt < 0 {
		t.Fatalf("missing shell markers: page=%d tabs=%d container=%d\n%s", pageAt, tabsAt, containerAt, out)
	}
	if !(pageAt < tabsAt && tabsAt < containerAt) {
		t.Errorf("tabs must render inside .bases-page before .bases-view-container: page=%d tabs=%d container=%d", pageAt, tabsAt, containerAt)
	}

	wantTabs := []string{
		`<button type="button" class="bases-tab is-active" role="tab" aria-selected="true" data-bases-tab="0">Alpha &amp; &lt;one&gt;</button>`,
		`<button type="button" class="bases-tab" role="tab" aria-selected="false" data-bases-tab="1">Beta &#34;two&#34;</button>`,
		`<button type="button" class="bases-tab" role="tab" aria-selected="false" data-bases-tab="2">Gamma</button>`,
	}
	for _, want := range wantTabs {
		if !strings.Contains(out, want) {
			t.Errorf("tab markup missing %q", want)
		}
	}
	if n := strings.Count(out, `<button type="button" class="bases-tab`); n != 3 {
		t.Errorf("tab buttons = %d, want 3", n)
	}

	wantPanels := []string{
		`<section class="bases-view" data-bases-panel="0" data-view-type="table" role="tabpanel">`,
		`<section class="bases-view" data-bases-panel="1" data-view-type="cards" role="tabpanel" hidden>`,
		`<section class="bases-view" data-bases-panel="2" data-view-type="list" role="tabpanel" hidden>`,
	}
	for _, want := range wantPanels {
		if !strings.Contains(out, want) {
			t.Errorf("panel markup missing %q", want)
		}
	}
	if n := strings.Count(out, `class="bases-view"`); n != 3 {
		t.Errorf("views rendered = %d, want 3", n)
	}
	if n := strings.Count(out, ` hidden>`); n != 2 {
		t.Errorf("hidden panels = %d, want 2", n)
	}
	// Only the first panel is visible: its opening tag carries no hidden.
	if strings.Contains(out, `data-bases-panel="0" data-view-type="table" role="tabpanel" hidden`) {
		t.Error("first panel must not be hidden")
	}
}

func TestBaseViewTabsSingleViewAndSelected(t *testing.T) {
	s, _, _, ep := widgetsBaseFixture(t)

	single := `
views:
  - type: table
    name: Only
    order: [file.name]
`
	out, err := s.renderBaseHTML(ep, []byte(single))
	if err != nil {
		t.Fatalf("single view: %v", err)
	}
	for _, unwanted := range []string{"bases-tabs", `class="bases-tab "`, `class="bases-tab"`, "data-bases-tab", "hidden", "aria-selected"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("single view must not contain %q\n%s", unwanted, out)
		}
	}
	if n := strings.Count(out, `class="bases-view"`); n != 1 {
		t.Errorf("single view sections = %d, want 1", n)
	}
	if !strings.Contains(out, `data-bases-panel="0" data-view-type="table" role="tabpanel">`) {
		t.Error("single view panel markers missing")
	}

	// viewName selecting one of several views stays untabbed.
	for _, name := range []string{"Beta \"two\"", "  BETA \"TWO\" ", "Gamma"} {
		selected, err := s.renderBaseHTMLView(ep, []byte(basesTabsMultiYAML), name)
		if err != nil {
			t.Fatalf("select %q: %v", name, err)
		}
		if strings.Contains(selected, "bases-tabs") || strings.Contains(selected, "data-bases-tab") || strings.Contains(selected, " hidden") {
			t.Errorf("selected view %q must not render tabs or hidden panels\n%s", name, selected)
		}
		if n := strings.Count(selected, `class="bases-view"`); n != 1 {
			t.Errorf("selected view %q rendered %d sections, want 1", name, n)
		}
		if !strings.Contains(selected, `data-bases-panel="0"`) {
			t.Errorf("selected view %q should be panel 0\n%s", name, selected)
		}
	}

	// Unknown view name falls back to the first view only, without tabs.
	fallback, err := s.renderBaseHTMLView(ep, []byte(basesTabsMultiYAML), "nope")
	if err != nil {
		t.Fatalf("fallback: %v", err)
	}
	if strings.Contains(fallback, "bases-tabs") || strings.Contains(fallback, "data-bases-tab") || strings.Contains(fallback, " hidden") {
		t.Errorf("fallback view must not render tabs or hidden panels\n%s", fallback)
	}
	if n := strings.Count(fallback, `class="bases-view"`); n != 1 {
		t.Errorf("fallback view sections = %d, want 1", n)
	}
	if !strings.Contains(fallback, `data-view-type="table"`) {
		t.Error("fallback should select the first (table) view")
	}
}

func TestBaseViewTabsDefaultLabel(t *testing.T) {
	if got := baseViewTabLabel(baseView{Name: "Alpha"}, 0); got != "Alpha" {
		t.Errorf("named label = %q, want Alpha", got)
	}
	if got := baseViewTabLabel(baseView{}, 1); got != "View 2" {
		t.Errorf("empty-name label = %q, want View 2", got)
	}
	if got := baseViewTabLabel(baseView{Name: "   "}, 0); got != "View 1" {
		t.Errorf("blank-name label = %q, want View 1", got)
	}
}

func TestBaseViewTabsPageAndEmbeds(t *testing.T) {
	s, _, _, ep := widgetsBaseFixture(t)

	// Top-level Base page.
	page := *ep
	page.Raw = []byte(basesTabsMultiYAML)
	pageOut, err := s.renderBasePage(&page)
	if err != nil {
		t.Fatalf("renderBasePage: %v", err)
	}
	for _, want := range []string{
		`<div class="bases-tabs" role="tablist" aria-label="Views">`,
		`data-bases-tab="1"`,
		`data-bases-panel="2" data-view-type="list" role="tabpanel" hidden>`,
	} {
		if !strings.Contains(pageOut, want) {
			t.Errorf("base page missing %q", want)
		}
	}

	// ```base code block embed: multiple views get tabs.
	codeEmbed := s.renderEmbeddedBase("host", basesTabsMultiYAML)
	for _, want := range []string{
		`class="bases-embed"`,
		`<div class="bases-tabs" role="tablist" aria-label="Views">`,
		`aria-selected="true" data-bases-tab="0"`,
		`data-bases-panel="1" data-view-type="cards" role="tabpanel" hidden>`,
	} {
		if !strings.Contains(codeEmbed, want) {
			t.Errorf("code-block embed missing %q", want)
		}
	}

	// ![[File.base]] embed: all views, with tabs.
	fileEmbed := s.renderEmbeddedBaseFile("host", &ExtraPage{Raw: []byte(basesTabsMultiYAML)}, "")
	for _, want := range []string{
		`class="bases-embed"`,
		`<div class="bases-tabs" role="tablist" aria-label="Views">`,
		`data-bases-panel="0" data-view-type="table" role="tabpanel">`,
	} {
		if !strings.Contains(fileEmbed, want) {
			t.Errorf("base-file embed missing %q", want)
		}
	}
	if n := strings.Count(fileEmbed, ` hidden>`); n != 2 {
		t.Errorf("base-file embed hidden panels = %d, want 2", n)
	}

	// ![[File.base#View]] embed: single selected view, no tabs or hidden.
	viewEmbed := s.renderEmbeddedBaseFile("host", &ExtraPage{Raw: []byte(basesTabsMultiYAML)}, "Gamma")
	if strings.Contains(viewEmbed, "bases-tabs") || strings.Contains(viewEmbed, "data-bases-tab") || strings.Contains(viewEmbed, " hidden") {
		t.Errorf("view-selected embed must not render tabs or hidden panels\n%s", viewEmbed)
	}
	if n := strings.Count(viewEmbed, `class="bases-view"`); n != 1 {
		t.Errorf("view-selected embed sections = %d, want 1", n)
	}
	if !strings.Contains(viewEmbed, `data-view-type="list"`) {
		t.Error("view-selected embed should render the list view")
	}
}
