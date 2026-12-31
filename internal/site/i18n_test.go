package site

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yychi/quartz-go/internal/config"
)

func TestUITextLanguageSelection(t *testing.T) {
	en := &Site{Cfg: config.Default()}
	if en.ui().zh {
		t.Fatal("default config should be English")
	}
	for _, lang := range []string{"zh", "zh-CN", "zh-TW", "ZH-cn"} {
		s := &Site{Cfg: config.Default()}
		s.Cfg.Site.Lang = lang
		if !s.ui().zh {
			t.Errorf("lang %q should select Chinese labels", lang)
		}
	}
	for _, lang := range []string{"en", "en-US", "ja-JP", ""} {
		s := &Site{Cfg: config.Default()}
		s.Cfg.Site.Lang = lang
		if s.ui().zh {
			t.Errorf("lang %q should keep English labels", lang)
		}
	}
	// Only the "zh" prefix selects Chinese, matching the html lang attribute
	// and the client-side util.pick() check.
	for _, lang := range []string{"cn", "chinese", "fr-CN"} {
		s := &Site{Cfg: config.Default()}
		s.Cfg.Site.Lang = lang
		if s.ui().zh {
			t.Errorf("lang %q should keep English labels", lang)
		}
	}
	if (&Site{}).ui().zh {
		t.Error("nil config should default to English labels")
	}
}

func TestUITextLabels(t *testing.T) {
	zh := uiChinese
	if got := zh.ItemsUnderFolder(4); got != "此文件夹下有4条笔记。" {
		t.Errorf("zh folder label = %q", got)
	}
	if got := zh.ItemsUnderTag(1); got != "此标签下有1条笔记。" {
		t.Errorf("zh tag label = %q", got)
	}
	if got := zh.ReadingTime(3); got != "3分钟阅读" {
		t.Errorf("zh reading time = %q", got)
	}
	if got := zh.FolderTitle("求职"); got != "文件夹: 求职" {
		t.Errorf("zh folder title = %q", got)
	}
	if got := zh.TagTitle("math"); got != "标签: math" {
		t.Errorf("zh tag title = %q", got)
	}
	if got := zh.BrokenLink("gone"); got != "未找到链接: gone" {
		t.Errorf("zh broken link = %q", got)
	}

	if got := uiEnglish.ItemsUnderFolder(1); got != "1 item under this folder." {
		t.Errorf("en single folder label = %q", got)
	}
	if got := uiEnglish.ItemsUnderFolder(2); got != "2 items under this folder." {
		t.Errorf("en plural folder label = %q", got)
	}
	if got := uiEnglish.TagTitle("alpha"); got != "Tag: alpha" {
		t.Errorf("en tag title = %q", got)
	}
	if got := uiEnglish.ReadingTime(3); got != "3 min read" {
		t.Errorf("en reading time = %q", got)
	}
	if got := zh.ItemsUnderFolder(0); got != "此文件夹下有0条笔记。" {
		t.Errorf("zh zero folder label = %q", got)
	}
	if got := zh.ItemsUnderTag(0); got != "此标签下有0条笔记。" {
		t.Errorf("zh zero tag label = %q", got)
	}
	if got := zh.TagCount(2); got != "2 条" {
		t.Errorf("zh tag count = %q", got)
	}
	if got := uiEnglish.TagCount(1); got != "1 item" {
		t.Errorf("en single tag count = %q", got)
	}
	if got := uiEnglish.TagCount(2); got != "2 items" {
		t.Errorf("en plural tag count = %q", got)
	}
	if got := uiEnglish.TagIndex; got != "Tag index" {
		t.Errorf("en tag index = %q", got)
	}
	if got := zh.ViewName(2); got != "视图 2" {
		t.Errorf("zh view name = %q", got)
	}
	if got := uiEnglish.ViewName(2); got != "View 2" {
		t.Errorf("en view name = %q", got)
	}
	if got := zh.BrokenLink("<gone>"); got != "未找到链接: <gone>" {
		t.Errorf("zh broken link raw label = %q", got)
	}
}

func TestNoteDateStringsLocalized(t *testing.T) {
	ts := time.Date(2026, 9, 30, 7, 45, 53, 0, time.UTC)
	zh := &Site{Cfg: config.Default()}
	zh.Cfg.Site.Lang = "zh-CN"
	iso, display := zh.noteDateStrings(ts)
	if iso != "2026-09-30T07:45:53.000Z" {
		t.Errorf("iso = %q", iso)
	}
	if display != "2026年9月30日" {
		t.Errorf("zh display = %q, want 2026年9月30日", display)
	}

	en := &Site{Cfg: config.Default()}
	if _, display = en.noteDateStrings(ts); display != "Sep 30, 2026" {
		t.Errorf("en display = %q, want Sep 30, 2026", display)
	}

	// Single-digit month is not zero-padded, day keeps two digits in Chinese;
	// English keeps the month abbreviation and two-digit day.
	jan := time.Date(2026, 1, 5, 23, 30, 0, 0, time.UTC)
	iso, display = zh.noteDateStrings(jan)
	if iso != "2026-01-05T23:30:00.000Z" {
		t.Errorf("single-digit iso = %q", iso)
	}
	if display != "2026年1月05日" {
		t.Errorf("zh single-digit display = %q, want 2026年1月05日", display)
	}
	_, display = en.noteDateStrings(jan)
	if display != "Jan 05, 2026" {
		t.Errorf("en single-digit display = %q, want Jan 05, 2026", display)
	}
}

// noteDateStrings keeps the local wall clock of the time value for the display
// string while the datetime attribute stays in UTC.
func TestNoteDateDisplayUsesLocalZone(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	ts := time.Date(2026, 9, 30, 7, 45, 53, 0, loc)
	zh := &Site{Cfg: config.Default()}
	zh.Cfg.Site.Lang = "zh-CN"
	iso, display := zh.noteDateStrings(ts)
	if iso != "2026-09-29T23:45:53.000Z" {
		t.Errorf("iso should convert to UTC, got %q", iso)
	}
	if display != "2026年9月30日" {
		t.Errorf("display should keep local date, got %q", display)
	}
}

func TestChineseBuildLabels(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md":    "---\ntitle: 首页标题\n---\n正文\n",
		"笔记.md":       "---\ntitle: 笔记标题\n---\n正文\n",
		"folder/a.md": "正文\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	cfg.Site.Lang = "zh-CN"
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	page := readOutput(t, out, "folder/index.html")
	for _, want := range []string{
		`<html lang="zh-CN">`,
		"文件夹: folder",
		"此文件夹下有1条笔记。",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("zh folder page missing %q", want)
		}
	}
	note := readOutput(t, out, "笔记.html")
	if !strings.Contains(note, `<h1 class="article-title inline-title">笔记标题</h1>`) {
		t.Error("note page should render article-title h1")
	}
	if !strings.Contains(note, "分钟阅读") {
		t.Error("note page should localize reading time")
	}
	if !strings.Contains(note, `aria-label="搜索"`) {
		t.Error("search label should be localized")
	}
	if !strings.Contains(note, `aria-label="面包屑导航"`) {
		t.Error("breadcrumbs label should be localized")
	}
	if strings.Contains(note, "Table of Contents") || strings.Contains(note, "Graph View") {
		t.Error("template labels should not stay English in zh mode")
	}
	if !strings.Contains(note, `rel="icon"`) || !strings.Contains(note, "favicon.svg") {
		t.Error("head should reference favicon.svg")
	}
}

func TestArticleTitleForNotesWithoutFrontMatterTitle(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md":  "---\ntitle: Home\n---\n",
		"README.md": "# learn2live\n\nbody\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	page := readOutput(t, out, "README.html")
	if !strings.Contains(page, `<h1 class="article-title inline-title">README</h1>`) {
		t.Errorf("README should show the file stem as article title:\n%s", page)
	}
	if !strings.Contains(page, `<h1 id="learn2live">learn2live`) {
		t.Error("body h1 should still be rendered")
	}
}

func TestEnglishBuildLabelsUnchanged(t *testing.T) {
	vault := t.TempDir()
	out := filepath.Join(t.TempDir(), "out")
	writeFiles(t, vault, map[string]string{
		"index.md":    "---\ntitle: Home\n---\n",
		"folder/a.md": "body\n",
	})
	cfg := config.Default()
	cfg.Vault = vault
	cfg.Out = out
	if _, err := Build(cfg, out); err != nil {
		t.Fatal(err)
	}
	page := readOutput(t, out, "folder/index.html")
	for _, want := range []string{"Folder: folder", "1 item under this folder."} {
		if !strings.Contains(page, want) {
			t.Errorf("en folder page missing %q", want)
		}
	}
}

func TestBaseLabelsLocalized(t *testing.T) {
	s, _, _, ep := widgetsBaseFixture(t)
	// English defaults and custom view names stay untouched.
	en := s.renderEmbeddedBaseFile("notes/host", ep, "")
	if !strings.Contains(en, `<h2 class="bases-view-name">Table</h2>`) {
		t.Errorf("english default base view name changed: %s", en)
	}

	s.Cfg.Site.Lang = "zh-CN"
	zhYAML := "views:\n  - type: table\n    order: [file.name]\n  - type: cards\n    name: 我的卡片\n"
	zhHTML, err := s.renderBaseHTMLView(&ExtraPage{Slug: "host"}, []byte(zhYAML), "")
	if err != nil {
		t.Fatalf("renderBaseHTMLView: %v", err)
	}
	for _, want := range []string{
		`aria-orientation="horizontal" aria-label="视图"`,
		`data-bases-tab="0">表格</button>`,
		`data-bases-tab="1">我的卡片</button>`,
		`<h2 class="bases-view-name">表格</h2>`,
	} {
		if !strings.Contains(zhHTML, want) {
			t.Errorf("zh base output missing %q", want)
		}
	}

	bad := s.renderEmbeddedBase("notes/host", "bad: [")
	if !strings.HasPrefix(bad, `<div class="bases-error">无效的 Base: `) {
		t.Errorf("zh base error = %q", bad)
	}
}
