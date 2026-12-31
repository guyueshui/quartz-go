package site

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yychi/quartz-go/internal/config"
)

func buildZhSite(t *testing.T, vaultFiles map[string]string) (*Site, string) {
	t.Helper()
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, vaultFiles)
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	cfg.Site.Lang = "zh-CN"
	on := true
	cfg.Features.Canvas = &on
	cfg.Features.Bases = &on
	s, err := Build(cfg, out)
	if err != nil {
		t.Fatal(err)
	}
	return s, out
}

func TestFolderToggleIsKeyboardButton(t *testing.T) {
	_, out := buildZhSite(t, map[string]string{
		"index.md":         "---\ntitle: Home\n---\n",
		"folder/note.md":   "---\ntitle: Note\n---\n",
		"folder/deep/a.md": "---\ntitle: A\n---\n",
	})
	page := readOutput(t, out, "index.html")
	for _, want := range []string{
		`<button type="button" class="folder-icon tree-item-icon collapse-icon" aria-expanded="false" aria-label="折叠或展开文件夹: folder">`,
		`aria-expanded="false" aria-label="折叠或展开文件夹: deep"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("explorer folder toggle missing %q", want)
		}
	}
}

func TestNotFoundHasHomeLink(t *testing.T) {
	_, out := buildZhSite(t, map[string]string{"index.md": "---\ntitle: Home\n---\n"})
	page := readOutput(t, out, "404.html")
	if !strings.Contains(page, "返回首页") {
		t.Error("404 page should link back to the home page")
	}
	if !strings.Contains(page, `href="./"`) {
		t.Error("404 home link should point at the deployment root")
	}
	if !strings.Contains(page, "页面不存在。") {
		t.Error("404 page should use the Chinese message")
	}
}

func TestCanvasControlLabelsLocalized(t *testing.T) {
	_, out := buildZhSite(t, map[string]string{
		"index.md":     "---\ntitle: Home\n---\n",
		"board.canvas": `{"nodes":[{"id":"n1","type":"text","text":"hi","x":0,"y":0,"width":100,"height":50}],"edges":[]}`,
	})
	page := readOutput(t, out, "board.html")
	for _, want := range []string{
		`aria-label="放大"`, `aria-label="缩小"`,
		`aria-label="重置视图"`, `aria-label="切换全屏"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("canvas controls missing localized label %q", want)
		}
	}
	for _, bad := range []string{"Zoom in", "Zoom out", "Reset view", "Toggle fullscreen"} {
		if strings.Contains(page, bad) {
			t.Errorf("canvas controls still contain English label %q", bad)
		}
	}
}

func TestBaseEmptyLabelLocalized(t *testing.T) {
	zh := &Site{Cfg: config.Default()}
	zh.Cfg.Site.Lang = "zh-CN"
	if got := baseEmptyHTML(zh.ui()); got != `<div class="bases-empty">没有结果。</div>` {
		t.Errorf("zh empty base = %q", got)
	}
	en := &Site{Cfg: config.Default()}
	if got := baseEmptyHTML(en.ui()); got != `<div class="bases-empty">No results.</div>` {
		t.Errorf("en empty base = %q", got)
	}
}

func TestSearchComboboxMarkup(t *testing.T) {
	_, out := buildZhSite(t, map[string]string{"index.md": "---\ntitle: Home\n---\n"})
	page := readOutput(t, out, "index.html")
	for _, want := range []string{
		`role="combobox"`, `aria-autocomplete="list"`,
		`aria-expanded="false"`,
		`aria-label="搜索些什么"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("search markup missing %q", want)
		}
	}
	// aria-controls is attached by qg-search.js only while a results listbox
	// exists, so the static markup must not point at a missing id.
	if strings.Contains(page, `aria-controls="search-results"`) {
		t.Error("static search markup should not reference search-results")
	}
	// The listbox is rendered with the results so its options are direct
	// children; the static layout must not carry a stale listbox role.
	if strings.Contains(page, `class="search-layout" data-preview="true" role="listbox"`) {
		t.Error("search-layout should not be the listbox")
	}
}

func TestGlobalGraphDialogMarkup(t *testing.T) {
	_, out := buildZhSite(t, map[string]string{
		"index.md": "---\ntitle: Home\n---\n",
		"a.md":     "---\ntitle: A\n---\n\n[[b]]\n",
		"b.md":     "---\ntitle: B\n---\n",
	})
	page := readOutput(t, out, "index.html")
	for _, want := range []string{
		`class="global-graph-outer" role="dialog" aria-modal="true"`,
		`class="global-graph-close" type="button" aria-label="关闭"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("global graph markup missing %q", want)
		}
	}
}

func TestGraphZoomControlsLocalized(t *testing.T) {
	_, out := buildZhSite(t, map[string]string{
		"index.md": "---\ntitle: Home\n---\n",
		"a.md":     "---\ntitle: A\n---\n\n[[b]]\n",
		"b.md":     "---\ntitle: B\n---\n",
	})
	page := readOutput(t, out, "index.html")
	for _, want := range []string{
		`class="graph-zoom-in" type="button" aria-label="放大"`,
		`class="graph-zoom-out" type="button" aria-label="缩小"`,
		`class="graph-reset" type="button" aria-label="重置视图"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("graph controls missing %q", want)
		}
	}
	// Both the local sidebar graph and the global overlay carry the controls.
	if n := strings.Count(page, `class="graph-controls"`); n != 2 {
		t.Errorf("graph controls groups = %d, want 2 (local + global)", n)
	}
}

// Each graph canvas has a unique id, a localized accessible name, and its
// control buttons point at that canvas through aria-controls.
func TestGraphControlsReferenceCanvas(t *testing.T) {
	_, out := buildZhSite(t, map[string]string{
		"index.md": "---\ntitle: Home\n---\n",
		"a.md":     "---\ntitle: A\n---\n\n[[b]]\n",
		"b.md":     "---\ntitle: B\n---\n",
	})
	page := readOutput(t, out, "index.html")
	for _, want := range []string{
		`<canvas id="qg-local-graph" class="graph-canvas local-graph-canvas" aria-label="关系图谱"></canvas>`,
		`<canvas id="qg-global-graph" class="graph-canvas global-graph-canvas" aria-label="全局关系图谱"></canvas>`,
		`class="graph-zoom-in" type="button" aria-label="放大" aria-controls="qg-local-graph"`,
		`class="graph-zoom-out" type="button" aria-label="缩小" aria-controls="qg-local-graph"`,
		`class="graph-reset" type="button" aria-label="重置视图" aria-controls="qg-local-graph"`,
		`class="graph-zoom-in" type="button" aria-label="放大" aria-controls="qg-global-graph"`,
		`class="graph-zoom-out" type="button" aria-label="缩小" aria-controls="qg-global-graph"`,
		`class="graph-reset" type="button" aria-label="重置视图" aria-controls="qg-global-graph"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("graph markup missing %q", want)
		}
	}
	for _, id := range []string{`id="qg-local-graph"`, `id="qg-global-graph"`} {
		if n := strings.Count(page, id); n != 1 {
			t.Errorf("canvas %s count = %d, want 1", id, n)
		}
	}
	if n := strings.Count(page, `aria-controls="qg-local-graph"`); n != 3 {
		t.Errorf("local aria-controls count = %d, want 3", n)
	}
	if n := strings.Count(page, `aria-controls="qg-global-graph"`); n != 3 {
		t.Errorf("global aria-controls count = %d, want 3", n)
	}
}

func TestGraphCanvasLabelsEnglish(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md": "---\ntitle: Home\n---\n",
		"a.md":     "---\ntitle: A\n---\n\n[[b]]\n",
		"b.md":     "---\ntitle: B\n---\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	page := readOutput(t, out, "index.html")
	for _, want := range []string{
		`id="qg-local-graph" class="graph-canvas local-graph-canvas" aria-label="Graph View"`,
		`id="qg-global-graph" class="graph-canvas global-graph-canvas" aria-label="Global Graph"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("en graph canvas missing %q", want)
		}
	}
}

// The canvas container is a keyboard focus target (tabindex="0"); the
// compiled stylesheet must give it a visible focus ring.
func TestCanvasFocusVisibleStyle(t *testing.T) {
	_, out := buildZhSite(t, map[string]string{
		"index.md":     "---\ntitle: Home\n---\n",
		"board.canvas": `{"nodes":[{"id":"n1","type":"text","text":"hi","x":0,"y":0,"width":100,"height":50}],"edges":[]}`,
	})
	css := readOutput(t, out, "static/style.css")
	for _, want := range []string{
		".canvas-container:focus-visible",
		"outline: 2px solid var(--secondary)",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("style.css missing %q", want)
		}
	}
	page := readOutput(t, out, "board.html")
	if !strings.Contains(page, `class="canvas-container"`) || !strings.Contains(page, `tabindex="0"`) {
		t.Error("canvas container should be keyboard focusable")
	}
}

func TestGraphZoomControlsEnglish(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md": "---\ntitle: Home\n---\n",
		"a.md":     "---\ntitle: A\n---\n\n[[b]]\n",
		"b.md":     "---\ntitle: B\n---\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	page := readOutput(t, out, "index.html")
	for _, want := range []string{
		`class="graph-zoom-in" type="button" aria-label="Zoom in"`,
		`class="graph-zoom-out" type="button" aria-label="Zoom out"`,
		`class="graph-reset" type="button" aria-label="Reset view"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("en graph controls missing %q", want)
		}
	}
}
