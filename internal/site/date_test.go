package site

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yychi/quartz-go/internal/config"
	"github.com/yychi/quartz-go/internal/ofm"
)

func TestNoteDatePriority(t *testing.T) {
	mtime := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	gitTime := time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)
	doc := &ofm.Doc{
		RelPath: "notes/a.md",
		FrontMatter: map[string]any{
			"date":    "2019-01-01",
			"lastmod": "2021-02-03",
		},
	}
	s := &Site{
		GitTimes:  map[string]time.Time{"notes/a.md": gitTime},
		FileTimes: map[string]time.Time{"notes/a.md": mtime},
	}
	if got, ok := s.noteDate(doc); !ok || !got.Equal(gitTime) {
		t.Errorf("git date should win: got %v ok=%v", got, ok)
	}

	delete(s.GitTimes, "notes/a.md")
	want := time.Date(2021, 2, 3, 0, 0, 0, 0, time.UTC)
	if got, ok := s.noteDate(doc); !ok || !got.Equal(want) {
		t.Errorf("frontmatter lastmod should be used: got %v ok=%v", got, ok)
	}

	doc.FrontMatter = map[string]any{"Date": "2018-04-05"}
	want = time.Date(2018, 4, 5, 0, 0, 0, 0, time.UTC)
	if got, ok := s.noteDate(doc); !ok || !got.Equal(want) {
		t.Errorf("frontmatter lookup should be case-insensitive: got %v ok=%v", got, ok)
	}

	doc.FrontMatter = nil
	if got, ok := s.noteDate(doc); !ok || !got.Equal(mtime) {
		t.Errorf("mtime fallback failed: got %v ok=%v", got, ok)
	}

	delete(s.FileTimes, "notes/a.md")
	if _, ok := s.noteDate(doc); ok {
		t.Error("no date source should report ok=false")
	}
}

func TestFolderListingDateFallsBackToContents(t *testing.T) {
	t1 := time.Date(2024, 3, 5, 6, 7, 8, 0, time.UTC)
	t2 := time.Date(2022, 1, 2, 0, 0, 0, 0, time.UTC)
	s := &Site{
		Published: []*ofm.Doc{
			{RelPath: "folder/a.md"},
			{RelPath: "folder/deep/b.md"},
			{RelPath: "other/c.md"},
		},
		GitTimes: map[string]time.Time{
			"folder/a.md":      t2,
			"folder/deep/b.md": t1,
			"other/c.md":       time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC),
		},
	}
	folder := listEntry{slug: "folder/", relPath: "folder", isFolder: true}
	got, ok := s.listingDate(folder)
	if !ok || !got.Equal(t1) {
		t.Errorf("folder date = %v ok=%v, want latest child %v", got, ok, t1)
	}
}

func TestFolderListingRendersDates(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md":         "# Home\n",
		"folder/a.md":      "# A\n",
		"folder/deep/b.md": "# B\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	page := readOutput(t, out, "folder/index.html")
	listing := page[strings.Index(page, `class="page-listing"`):]
	if !strings.Contains(listing, "<time datetime=") {
		t.Error("folder listing entry should include a date")
	}
}
