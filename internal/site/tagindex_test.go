package site

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yychi/quartz-go/internal/config"
	"github.com/yychi/quartz-go/internal/slug"
)

func readOutput(t *testing.T, out, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func TestTagIndexPage(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md": "# Home\n",
		"a.md":     "---\ntitle: Note One\ntags: [alpha]\n---\n# Note One\n",
		"b.md":     "---\ntitle: Note Two\ntags: [alpha, beta]\n---\n# Note Two\n",
		"c.md":     "---\ntitle: Note Three\ntags: [beta, gamma]\n---\n# Note Three\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	s, err := Build(cfg, out)
	if err != nil {
		t.Fatal(err)
	}

	idx := readOutput(t, out, "tags/index.html")
	for _, want := range []string{
		"Tag index",
		"alpha", "beta", "gamma",
		`href="../tags/alpha"`,
		`href="../tags/beta"`,
		`href="../tags/gamma"`,
		"2 items with this tag.",
		"1 item with this tag.",
		"Note One", "Note Two", "Note Three",
		`href="../a"`, `href="../b"`, `href="../c"`,
	} {
		if !strings.Contains(idx, want) {
			t.Errorf("tags/index.html missing %q", want)
		}
	}

	// The index page must not be treated as a document: no graph, TOC or
	// backlinks, and its breadcrumbs are exactly Home -> Tag index.
	data := s.tagIndexPageData()
	if data == nil {
		t.Fatal("tagIndexPageData returned nil")
	}
	if data.ArticleTitle != "Tag index" {
		t.Errorf("ArticleTitle = %q, want Tag index", data.ArticleTitle)
	}
	if data.GraphOn {
		t.Error("tag index page should not enable the graph")
	}
	wantCrumbs := []CrumbView{
		{Name: "Home", Href: slug.PageHref("tags/index", "index")},
		{Name: "Tag index", Last: true},
	}
	if !reflect.DeepEqual(data.Breadcrumbs, wantCrumbs) {
		t.Errorf("breadcrumbs = %+v, want %+v", data.Breadcrumbs, wantCrumbs)
	}

	// Existing home and tag pages keep working.
	home := readOutput(t, out, "index.html")
	for _, want := range []string{`href="./a"`, `href="./b"`, `href="./c"`} {
		if !strings.Contains(home, want) {
			t.Errorf("index.html missing %q", want)
		}
	}
	alpha := readOutput(t, out, "tags/alpha.html")
	for _, want := range []string{"Tag: alpha", "Note One", "Note Two"} {
		if !strings.Contains(alpha, want) {
			t.Errorf("tags/alpha.html missing %q", want)
		}
	}
}

func TestTagIndexSkipsWhenTagNamedIndexExists(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md": "# Home\n",
		"note.md":  "---\ntitle: Index Tagged\ntags: [index]\n---\n# Index Tagged\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	s, err := Build(cfg, out)
	if err != nil {
		t.Fatal(err)
	}
	// A real tag named "index" already owns tags/index; its page must win.
	idx := readOutput(t, out, "tags/index.html")
	for _, want := range []string{"Tag: index", "Index Tagged"} {
		if !strings.Contains(idx, want) {
			t.Errorf("tag page for tag named index missing %q:\n%s", want, idx)
		}
	}
	if strings.Contains(idx, "Tag index") {
		t.Error("conflicting tag index page should have been skipped")
	}
	found := false
	for _, w := range s.Stats.Warnings {
		if strings.Contains(w, "tag index page skipped") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected a warning about the skipped tag index, warnings = %v", s.Stats.Warnings)
	}
}
