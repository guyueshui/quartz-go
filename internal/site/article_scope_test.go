package site

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yychi/quartz-go/internal/config"
)

// Article markup must only wrap notes (and notes with folder listings in a
// separate container), never folder/tag listings or canvas/base widgets.
func TestArticleScopePerPageType(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md":         "# Home\n",
		"note.md":          "# Note\n\nBody text.\n",
		"tagged.md":        "---\ntags: [alpha]\n---\n# Tagged\n",
		"folder/_index.md": "# Folder\n\nFolder intro.\n",
		"folder/child.md":  "# Child\n",
		"board.canvas":     `{"nodes":[{"id":"n","type":"text","text":"Hi","x":0,"y":0,"width":100,"height":50}],"edges":[]}`,
		"data.base":        "filters:\n  and:\n    - 'file.hasTag(\"alpha\")'\nviews:\n  - type: table\n    name: All\n    order:\n      - file.name\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	on := true
	cfg.Features.Canvas = &on
	cfg.Features.Bases = &on
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string { return readOutput(t, out, rel) }

	note := read("note.html")
	if !strings.Contains(note, `<article class="popover-hint">`) || !strings.Contains(note, "Body text.") {
		t.Error("note page should wrap its markdown in article.popover-hint")
	}

	tag := read("tags/alpha.html")
	if strings.Contains(tag, `<article class="popover-hint">`) {
		t.Error("tag page must not wrap the listing in article.popover-hint")
	}
	if !strings.Contains(tag, `<article>`) || !strings.Contains(tag, `class="page-listing"`) {
		t.Error("tag page should use an empty article plus a sibling page-listing")
	}

	folder := read("folder/index.html")
	if strings.Contains(folder, `<article class="popover-hint">`) {
		t.Error("folder page must not wrap its listing in article.popover-hint")
	}
	if strings.Contains(folder, "Folder intro.") && !strings.Contains(folder, `<div class="markdown-preview-view markdown-rendered">`) {
		t.Error("folder index note content should remain in markdown-rendered")
	}

	index := read("tags/index.html")
	if strings.Contains(index, `<article class="popover-hint">`) {
		t.Error("tag index must not wrap listings in article.popover-hint")
	}

	for _, rel := range []string{"board.html", "data.html"} {
		page := read(rel)
		if strings.Contains(page, "<article") {
			t.Errorf("%s page should not contain any article element", rel)
		}
	}
}
