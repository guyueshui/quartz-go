package site

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yychi/quartz-go/internal/config"
)

func TestSamePageAnchorIsNormalized(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md": "---\ntitle: Home\n---\n",
		"note.md": "---\ntitle: Note\n---\n" +
			"## Git merge\n\nSee [merge](#Git%20merge) and [binding](#Dynamic%20binding).\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	s, err := Build(cfg, out)
	if err != nil {
		t.Fatal(err)
	}
	page := readOutput(t, out, "note.html")
	if !strings.Contains(page, `href="#git-merge"`) {
		t.Errorf("`#Git%%20merge` should be normalized to the heading id:\n%s", page)
	}
	found := false
	for _, w := range s.Stats.Warnings {
		if strings.Contains(w, "broken heading reference") && strings.Contains(w, "Dynamic") {
			found = true
		}
	}
	if !found {
		t.Errorf("unresolved same-page anchor should warn, warnings = %v", s.Stats.Warnings)
	}
}

func TestSamePageAnchorKeepsExactAnchor(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md": "---\ntitle: Home\n---\n",
		"note.md": "---\ntitle: Note\n---\n" +
			"## Git merge\n\n[ok](#git-merge)\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	s, err := Build(cfg, out)
	if err != nil {
		t.Fatal(err)
	}
	page := readOutput(t, out, "note.html")
	if !strings.Contains(page, `href="#git-merge"`) {
		t.Error("exact anchor should be kept")
	}
	for _, w := range s.Stats.Warnings {
		if strings.Contains(w, "broken heading reference") {
			t.Errorf("exact anchor should not warn: %v", w)
		}
	}
}

func TestImageTargetingMarkdownWarns(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md": "---\ntitle: Home\n---\n",
		"note.md":  "---\ntitle: Note\n---\n![图](other.md#sec)\n",
		"other.md": "---\ntitle: Other\n---\n## sec\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	s, err := Build(cfg, out)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range s.Stats.Warnings {
		if strings.Contains(w, "image syntax targets a markdown note") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a warning for ![](other.md), warnings = %v", s.Stats.Warnings)
	}
}
