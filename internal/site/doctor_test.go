package site

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yychi/quartz-go/internal/config"
)

// buildVault builds a fixture vault with the given markdown files and returns
// the site plus its output directory.
func buildVault(t *testing.T, files map[string]string) (*Site, string) {
	t.Helper()
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, files)
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	s, err := Build(cfg, out)
	if err != nil {
		t.Fatal(err)
	}
	return s, out
}

func hasIssue(issues []LinkIssue, source, target, reason string) bool {
	for _, is := range issues {
		if is.Source == source && is.Target == target && (reason == "" || is.Reason == reason) {
			return true
		}
	}
	return false
}

func TestAuditReportsBrokenImages(t *testing.T) {
	s, _ := buildVault(t, map[string]string{
		"index.md": "# Home\n",
		"note.md": "---\ntitle: Note\n---\n" +
			"![ok](pic.png)\n\n![字](missing.png)\n\n![图](../outside.png)\n\n![标题](note.md)\n",
		"assets/pic.png": "PNGDATA",
	})
	rep := Audit(s)
	if len(rep.BrokenLinks) != 0 {
		t.Errorf("markdown image syntax must not count as a broken link: %+v", rep.BrokenLinks)
	}
	if !hasIssue(rep.BrokenImages, "note.md", "missing.png", ImageIssueMissingAsset) {
		t.Errorf("missing image not reported: %+v", rep.BrokenImages)
	}
	if !hasIssue(rep.BrokenImages, "note.md", "../outside.png", ImageIssueEscapesVault) {
		t.Errorf("escaping image not reported: %+v", rep.BrokenImages)
	}
	if !hasIssue(rep.BrokenImages, "note.md", "note.md", ImageIssueTargetsNote) {
		t.Errorf("note-targeting image not reported: %+v", rep.BrokenImages)
	}
	if len(rep.BrokenImages) != 3 {
		t.Errorf("want 3 broken images, got %d: %+v", len(rep.BrokenImages), rep.BrokenImages)
	}
	if len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "image syntax targets a markdown note") {
		t.Errorf("legacy warning should stay for the note-targeting image only: %v", rep.Warnings)
	}
	if rep.Broken != 0 {
		t.Errorf("broken image references must not change the legacy broken link count: %d", rep.Broken)
	}
}

func TestAuditMissingImageKeepsImg(t *testing.T) {
	s, out := buildVault(t, map[string]string{
		"index.md": "# Home\n",
		"note.md":  "![字](missing.png)\n",
	})
	page := readOutput(t, out, "note.html")
	if !strings.Contains(page, `<img src="missing.png" alt="字"`) {
		t.Errorf("missing image should keep the authored <img> (alt text still shows):\n%s", page)
	}
	if len(Audit(s).BrokenImages) != 1 {
		t.Errorf("doctor should report the missing image: %+v", Audit(s).BrokenImages)
	}
}

func TestImageTargetingNoteBecomesInternalLink(t *testing.T) {
	s, out := buildVault(t, map[string]string{
		"index.md": "# Home\n",
		"note.md": "---\ntitle: Note\n---\n" +
			"![loose](other.md)\n\n![连](other.md)\n\n![](other.md)\n\n![锚](other.md#Section%20A)\n\n![坏](other.md#nope)\n\n![来](other.md)\n",
		"other.md": "---\ntitle: Other\n---\n## Section A\n\nbody\n",
	})
	page := readOutput(t, out, "note.html")
	if strings.Contains(page, `src="other.md`) || strings.Contains(page, `<img`) {
		t.Errorf("note-targeting image syntax must not render as an image:\n%s", page)
	}
	for _, want := range []string{
		`href="./other" class="internal-link internal">连</a>`,
		`href="./other" class="internal-link internal">Other</a>`,
		`href="./other#section-a" class="internal-link internal">锚</a>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q in:\n%s", want, page)
		}
	}
	// A broken anchor keeps a deterministic fragment and is reported.
	if !strings.Contains(page, `href="./other#nope"`) {
		t.Errorf("broken anchor should keep a deterministic fragment:\n%s", page)
	}
	rep := Audit(s)
	if !hasIssue(rep.BrokenHeadingAnchors, "note.md", "other.md#nope", AnchorIssueMissingHeading) {
		t.Errorf("broken heading anchor not reported: %+v", rep.BrokenHeadingAnchors)
	}
	if len(rep.BrokenImages) == 0 || !hasIssue(rep.BrokenImages, "note.md", "other.md", ImageIssueTargetsNote) {
		t.Errorf("note-targeting images should be listed as broken images: %+v", rep.BrokenImages)
	}
}

func TestImageTargetingMissingNoteBecomesBrokenLink(t *testing.T) {
	_, out := buildVault(t, map[string]string{
		"index.md": "# Home\n",
		"note.md":  "![字](gone.md)\n",
	})
	page := readOutput(t, out, "note.html")
	if strings.Contains(page, `<img`) {
		t.Errorf("missing note target must not stay an <img>:\n%s", page)
	}
	if !strings.Contains(page, `href="#" class="internal-link broken internal">字</a>`) {
		t.Errorf("missing note target should be a broken internal link labelled by alt text:\n%s", page)
	}
}

func TestAuditReportsBrokenHeadingAnchors(t *testing.T) {
	s, _ := buildVault(t, map[string]string{
		"index.md": "# Home\n\n[bad](note.md#nope)\n\n## Here\n\n[dangling](#gone)\n",
		"note.md":  "# Note\n\n## Section\n\n[[index#nope2]]\n",
	})
	rep := Audit(s)
	want := [][3]string{
		{"index.md", "note.md#nope"},
		{"index.md", "index.md#gone"},
		{"note.md", "index.md#nope2"},
	}
	for _, w := range want {
		if !hasIssue(rep.BrokenHeadingAnchors, w[0], w[1], AnchorIssueMissingHeading) {
			t.Errorf("missing broken anchor %v: %+v", w, rep.BrokenHeadingAnchors)
		}
	}
	// The legacy warnings are still emitted for each one.
	warns := 0
	for _, w := range rep.Warnings {
		if strings.Contains(w, "broken heading reference") {
			warns++
		}
	}
	if warns != len(want) {
		t.Errorf("want %d legacy heading warnings, got %d: %v", len(want), warns, rep.Warnings)
	}
}

func TestAuditDeduplicatesCanvasDiagnostics(t *testing.T) {
	s, _ := buildVault(t, map[string]string{
		"index.md":     "# Home\n\n![[board]]\n",
		"board.canvas": `{"nodes":[{"id":"t","type":"text","text":"![x](missing.png)\n","x":0,"y":0,"width":200,"height":100}],"edges":[]}`,
	})
	rep := Audit(s)
	n := 0
	for _, is := range rep.BrokenImages {
		if is.Source == "board.canvas" && is.Target == "missing.png" {
			n++
		}
	}
	if n > 1 {
		t.Errorf("canvas embeds rendered repeatedly must not duplicate doctor entries: %+v", rep.BrokenImages)
	}
}

func TestAuditKeepsLegacyLists(t *testing.T) {
	files := map[string]string{
		"index.md": "# Home\n\n[[missing-entry]]\n\n[draft](draft.md)\n",
		"draft.md": "---\ndraft: true\n---\n# Draft\n",
	}
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, files)
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	cfg.Publish.Rules = []config.PublishRule{{Field: "draft", Equals: true, Action: "exclude"}}
	s, err := Build(cfg, out)
	if err != nil {
		t.Fatal(err)
	}
	rep := Audit(s)
	if len(rep.BrokenLinks) != 1 || rep.Broken != 1 {
		t.Errorf("broken links changed: %+v", rep)
	}
	if len(rep.UnpublishedLinks) != 1 || rep.Unpublished != 1 {
		t.Errorf("unpublished links changed: %+v", rep)
	}
	if rep.Notes != 2 || rep.Published != 1 {
		t.Errorf("counts changed: %+v", rep)
	}
}

func TestImageTargetingNoteWithoutExtBecomesLink(t *testing.T) {
	_, out := buildVault(t, map[string]string{
		"index.md": "# Home\n\n![ref](other)\n\n![blk](other#^blk1)\n",
		"other.md": "# Other\n\n## Section\n\nTarget paragraph ^blk1\n",
	})
	page := readOutput(t, out, "index.html")
	if strings.Contains(page, `<img`) {
		t.Errorf("note reference without .md must render as a link:\n%s", page)
	}
	if !strings.Contains(page, `href="./other" class="internal-link internal">ref</a>`) {
		t.Errorf("missing link for extensionless note reference:\n%s", page)
	}
	// The markdown-link renderer URL-escapes "^" exactly as it does for a
	// hand-written [text](other#^blk1) link.
	if !strings.Contains(page, `href="./other#%5Eblk1" class="internal-link internal">blk</a>`) {
		t.Errorf("missing block link for extensionless note reference:\n%s", page)
	}
}

func TestImageTargetingNoteInsideLinkStaysSingleAnchor(t *testing.T) {
	s, out := buildVault(t, map[string]string{
		"index.md": "[![inner](other.md)](https://example.com)\n",
		"other.md": "# Other\n",
	})
	page := readOutput(t, out, "index.html")
	if n := strings.Count(page, "<a "); n < 1 {
		t.Fatalf("expected the outer link:\n%s", page)
	}
	// The outer anchor must not contain a second anchor.
	start := strings.Index(page, `href="https://example.com"`)
	if start < 0 {
		t.Fatalf("outer link missing:\n%s", page)
	}
	seg := page[start:]
	if end := strings.Index(seg, "</a>"); end >= 0 {
		if strings.Contains(seg[:end], "<a ") {
			t.Errorf("nested anchor emitted:\n%s", seg[:end])
		}
	}
	rep := Audit(s)
	if !hasIssue(rep.BrokenImages, "index.md", "other.md", ImageIssueNestedLink) {
		t.Errorf("nested note image should be reported: %+v", rep.BrokenImages)
	}
}
