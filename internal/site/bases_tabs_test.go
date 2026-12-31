package site

import (
	"regexp"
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
	tabsAt := strings.Index(out, `<div class="bases-tabs" role="tablist" aria-orientation="horizontal" aria-label="Views">`)
	containerAt := strings.Index(out, `<div class="bases-view-container">`)
	if pageAt < 0 || tabsAt < 0 || containerAt < 0 {
		t.Fatalf("missing shell markers: page=%d tabs=%d container=%d\n%s", pageAt, tabsAt, containerAt, out)
	}
	if !(pageAt < tabsAt && tabsAt < containerAt) {
		t.Errorf("tabs must render inside .bases-page before .bases-view-container: page=%d tabs=%d container=%d", pageAt, tabsAt, containerAt)
	}

	for _, want := range []string{
		`role="tab"`, `aria-controls="bases-panel-`, `aria-selected="true"`, `aria-selected="false"`,
		`tabindex="0"`, `tabindex="-1"`, `data-bases-tab="0">Alpha &amp; &lt;one&gt;</button>`,
		`data-bases-tab="1">Beta &#34;two&#34;</button>`, `data-bases-tab="2">Gamma</button>`,
		`role="tabpanel"`, `aria-labelledby="bases-tab-`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("tab/panel markup missing %q", want)
		}
	}
	// Tab ids must match the aria-controls/aria-labelledby of their panels.
	for _, m := range regexp.MustCompile(`id="(bases-tab-\d+-\d+)"[^>]*aria-controls="(bases-panel-\d+-\d+)"`).FindAllStringSubmatch(out, -1) {
		suffix := strings.TrimPrefix(m[1], "bases-tab-")
		if m[2] != "bases-panel-"+suffix {
			t.Errorf("tab %s controls %s", m[1], m[2])
		}
		if !strings.Contains(out, `id="`+m[2]+`" aria-labelledby="`+m[1]+`"`) {
			t.Errorf("panel %s not labelled by %s", m[2], m[1])
		}
	}
	if n := strings.Count(out, `id="bases-tab-`); n != 3 {
		t.Errorf("tab ids = %d, want 3", n)
	}
	// Two renders on the same page must not share ids.
	first, err := s.renderBaseHTML(ep, []byte(basesTabsMultiYAML))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`id="(bases-(?:tab|panel)-\d+-\d+)"`).FindAllStringSubmatch(first+out, -1) {
		if seen[m[1]] {
			t.Errorf("duplicate base id %s across two renders", m[1])
		}
		seen[m[1]] = true
	}
	if n := strings.Count(out, `data-bases-tab="`); n != 3 {
		t.Errorf("tab buttons = %d, want 3", n)
	}

	for _, want := range []string{
		`data-bases-panel="0" data-view-type="table"`,
		`data-bases-panel="1" data-view-type="cards"`,
		`data-bases-panel="2" data-view-type="list"`,
		`data-bases-panel="0"`, `role="tabpanel"`,
	} {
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
	if matches := regexp.MustCompile(`<section class="bases-view"[^>]*data-bases-panel="0"[^>]*>`).FindAllString(out, -1); len(matches) != 1 || strings.Contains(matches[0], " hidden") {
		t.Errorf("first panel must not be hidden: %v", matches)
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
	if !strings.Contains(out, `data-bases-panel="0" data-view-type="table">`) {
		t.Error("single view panel markers missing")
	}
	if strings.Contains(out, `role="tabpanel"`) || strings.Contains(out, "aria-labelledby") {
		t.Error("single view must not claim tabpanel semantics (no tab exists)")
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
	if got := baseViewTabLabel(uiEnglish, baseView{Name: "Alpha"}, 0); got != "Alpha" {
		t.Errorf("named label = %q, want Alpha", got)
	}
	if got := baseViewTabLabel(uiEnglish, baseView{}, 1); got != "View 2" {
		t.Errorf("empty-name label = %q, want View 2", got)
	}
	if got := baseViewTabLabel(uiEnglish, baseView{Name: "   "}, 0); got != "View 1" {
		t.Errorf("blank-name label = %q, want View 1", got)
	}
	// Implicit names (derived from the view type) localize in Chinese; an
	// explicit name stays verbatim even if it matches a type word.
	if got := baseViewTabLabel(uiChinese, baseView{Type: "table", Name: "table", NameImplicit: true}, 0); got != "表格" {
		t.Errorf("zh implicit table label = %q", got)
	}
	if got := baseViewTabLabel(uiChinese, baseView{Name: "table"}, 0); got != "table" {
		t.Errorf("zh explicit label must stay verbatim, got %q", got)
	}
	if got := baseViewTabLabel(uiChinese, baseView{Type: "cards", Name: "cards", NameImplicit: true}, 1); got != "卡片" {
		t.Errorf("zh implicit cards label = %q", got)
	}
	if got := baseViewTabLabel(uiEnglish, baseView{Type: "table", Name: "table", NameImplicit: true}, 0); got != "table" {
		t.Errorf("en implicit label = %q, want table", got)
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
		`aria-label="Views"`,
		`data-bases-tab="1"`,
		`data-bases-panel="2" data-view-type="list"`,
		`role="tabpanel"`,
	} {
		if !strings.Contains(pageOut, want) {
			t.Errorf("base page missing %q", want)
		}
	}

	// ```base code block embed: multiple views get tabs.
	codeEmbed := s.renderEmbeddedBase("host", basesTabsMultiYAML)
	for _, want := range []string{
		`class="bases-embed"`,
		`aria-label="Views"`,
		`aria-selected="true"`, `tabindex="0"`, `data-bases-tab="0"`,
		`data-bases-panel="1" data-view-type="cards"`, `role="tabpanel"`,
	} {
		if !strings.Contains(codeEmbed, want) {
			t.Errorf("code-block embed missing %q", want)
		}
	}

	// ![[File.base]] embed: all views, with tabs.
	fileEmbed := s.renderEmbeddedBaseFile("host", &ExtraPage{Raw: []byte(basesTabsMultiYAML)}, "")
	for _, want := range []string{
		`class="bases-embed"`,
		`aria-label="Views"`,
		`data-bases-panel="0" data-view-type="table"`,
		`role="tabpanel"`,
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
