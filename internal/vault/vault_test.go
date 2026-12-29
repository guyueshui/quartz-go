package vault

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanFiltersAndClassifies(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "notes/a.md", "hello")
	writeFile(t, root, "notes/deep/b.MD", "upper")
	writeFile(t, root, "boards/c.canvas", "{}")
	writeFile(t, root, "bases/d.base", "filters: {}")
	writeFile(t, root, "img/photo.png", "png")
	writeFile(t, root, ".git/config", "git")
	writeFile(t, root, "node_modules/pkg/index.js", "js")
	writeFile(t, root, "secret/hidden.md", "hidden")
	writeFile(t, root, ".hidden/dot.md", "dot")
	writeFile(t, root, "__pycache__/x.pyc", "pyc")
	writeFile(t, root, ".DS_Store", "ds")
	writeFile(t, root, ".obsidian/app.json", `{
		"useMarkdownLinks": true,
		"strictLineBreaks": true,
		"attachmentFolderPath": "attachments",
		"newLinkFormat": "relative"
	}`)
	if err := os.Symlink(filepath.Join(root, "notes", "a.md"), filepath.Join(root, "link.md")); err != nil {
		t.Logf("symlink not supported, skipping symlink assertion: %v", err)
	}

	res, err := Scan(root, []string{"secret/**", ".hidden/**"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Kind{}
	for _, f := range res.Files {
		got[f.RelPath] = f.Kind
	}
	want := map[string]Kind{
		"notes/a.md":      KindMarkdown,
		"notes/deep/b.MD": KindMarkdown,
		"boards/c.canvas": KindCanvas,
		"bases/d.base":    KindBase,
		"img/photo.png":   KindAttachment,
	}
	if len(got) != len(want) {
		t.Errorf("scanned %d files (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for rel, kind := range want {
		if got[rel] != kind {
			t.Errorf("%s kind = %v, want %v", rel, got[rel], kind)
		}
	}
	for _, f := range res.Files {
		if _, ok := want[f.RelPath]; !ok {
			t.Errorf("unexpected scanned file %q", f.RelPath)
		}
		if f.AbsPath == "" || f.Size == 0 || f.ModTime.IsZero() {
			t.Errorf("file %q metadata incomplete: %+v", f.RelPath, f)
		}
	}
	app := res.App
	if !app.Found || !app.UseMarkdownLinks || !app.StrictLineBreaks ||
		app.AttachmentFolderPath != "attachments" || app.NewLinkFormat != "relative" {
		t.Errorf("app = %+v", app)
	}
}

func TestLoadObsidianAppDefaults(t *testing.T) {
	app := LoadObsidianApp(t.TempDir())
	if app.Found {
		t.Error("missing app.json should not be reported as Found")
	}
	if app.NewLinkFormat != "shortest" {
		t.Errorf("NewLinkFormat = %q, want shortest", app.NewLinkFormat)
	}
	if app.UseMarkdownLinks || app.StrictLineBreaks || app.AttachmentFolderPath != "" {
		t.Errorf("unexpected defaults: %+v", app)
	}
}

func TestLoadObsidianAppInvalidJSON(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".obsidian/app.json", "{not json")
	app := LoadObsidianApp(root)
	if app.Found || app.NewLinkFormat != "shortest" {
		t.Errorf("invalid app.json should fall back to defaults: %+v", app)
	}
}

func TestScanRejectsFileAndMissingRoot(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "note.md")
	writeFile(t, root, "note.md", "x")
	if _, err := Scan(file, nil); err == nil {
		t.Error("Scan on a file should fail")
	}
	if _, err := Scan(filepath.Join(root, "missing"), nil); err == nil {
		t.Error("Scan on a missing directory should fail")
	}
}

func TestIgnoredWhitespaceAroundDoubleStar(t *testing.T) {
	// " folder/** " is normalized like any other pattern; the folder itself must
	// be pruned so the walker never descends into it.
	if !ignored([]string{" notes/** "}, "notes", true) {
		t.Error("dir should be pruned by a whitespace-padded folder/** pattern")
	}
	if !ignored([]string{" notes/** "}, "notes/a.md", false) {
		t.Error("file should be ignored by a whitespace-padded folder/** pattern")
	}
	if ignored([]string{" notes/** "}, "notes", false) {
		t.Error("a note named notes should not be ignored")
	}
}

func TestScanPrunesWhitespacePaddedDoubleStar(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "scratch/deep/x.md", "x")
	writeFile(t, root, "scratch/keep.md", "y")
	writeFile(t, root, "keep.md", "keep")
	userIgnore := []string{"  scratch/**  "}

	res, err := Scan(root, userIgnore)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 || res.Files[0].RelPath != "keep.md" {
		t.Fatalf("scanned files = %v, want only keep.md", relPaths(res.Files))
	}
	for _, f := range res.Files {
		if f.RelPath == "scratch" || strings.HasPrefix(f.RelPath, "scratch/") {
			t.Errorf("scratch path leaked into results: %q", f.RelPath)
		}
	}

	// Confirm pruning at the walk level: scratch and scratch/deep must never be
	// entered, not merely have their files filtered out afterwards.
	var visitedDirs []string
	err = walkVault(root, ignorePatterns(userIgnore), func(rel, _ string, d fs.DirEntry) {
		if d.IsDir() {
			visitedDirs = append(visitedDirs, rel)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range visitedDirs {
		if rel == "scratch" || strings.HasPrefix(rel, "scratch/") {
			t.Errorf("walker entered ignored directory %q", rel)
		}
	}
}

func relPaths(files []File) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.RelPath)
	}
	return out
}
