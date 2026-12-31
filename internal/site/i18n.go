package site

import (
	"fmt"
	"strings"
)

// UIText holds every user-visible string that the site generates itself, in
// the site's configured language. The English values reproduce Quartz v4's
// labels; the Chinese ones follow Quartz's zh-CN translation.
type UIText struct {
	zh bool

	Search            string
	SearchPlaceholder string
	DarkMode          string
	LightMode         string
	ReaderMode        string
	Explorer          string
	GraphView         string
	GlobalGraph       string
	TOC               string
	Backlinks         string
	Properties        string
	Home              string
	Breadcrumbs       string
	FolderPrefix      string
	TagPrefix         string
	TagIndex          string
	Views             string
	Canvas            string
	NotFound          string
	ToggleFolder      string
	ZoomIn            string
	ZoomOut           string
	ResetView         string
	ToggleFullscreen  string
	NoResults         string
	BackHome          string
	Close             string
	InvalidBase       string
}

var uiEnglish = UIText{
	Search:            "Search",
	SearchPlaceholder: "Search for something...",
	DarkMode:          "Dark mode",
	LightMode:         "Light mode",
	ReaderMode:        "Reader mode",
	Explorer:          "Explorer",
	GraphView:         "Graph View",
	GlobalGraph:       "Global Graph",
	TOC:               "Table of Contents",
	Backlinks:         "Backlinks",
	Properties:        "Properties",
	Home:              "Home",
	Breadcrumbs:       "breadcrumbs",
	FolderPrefix:      "Folder: ",
	TagPrefix:         "Tag: ",
	TagIndex:          "Tag index",
	Views:             "Views",
	Canvas:            "Canvas",
	NotFound:          "<h1>404</h1>\n<p>Page not found.</p>",
	ToggleFolder:      "Toggle folder",
	ZoomIn:            "Zoom in",
	ZoomOut:           "Zoom out",
	ResetView:         "Reset view",
	ToggleFullscreen:  "Toggle fullscreen",
	NoResults:         "No results.",
	BackHome:          "Back to home",
	Close:             "Close",
	InvalidBase:       "Invalid base: ",
}

var uiChinese = UIText{
	zh:                true,
	Search:            "搜索",
	SearchPlaceholder: "搜索些什么",
	DarkMode:          "暗色模式",
	LightMode:         "亮色模式",
	ReaderMode:        "阅读模式",
	Explorer:          "探索",
	GraphView:         "关系图谱",
	GlobalGraph:       "全局关系图谱",
	TOC:               "目录",
	Backlinks:         "反向链接",
	Properties:        "属性",
	Home:              "首页",
	Breadcrumbs:       "面包屑导航",
	FolderPrefix:      "文件夹: ",
	TagPrefix:         "标签: ",
	TagIndex:          "标签索引",
	Views:             "视图",
	Canvas:            "画布",
	NotFound:          "<h1>404</h1>\n<p>页面不存在。</p>",
	ToggleFolder:      "折叠或展开文件夹",
	ZoomIn:            "放大",
	ZoomOut:           "缩小",
	ResetView:         "重置视图",
	ToggleFullscreen:  "切换全屏",
	NoResults:         "没有结果。",
	BackHome:          "返回首页",
	Close:             "关闭",
	InvalidBase:       "无效的 Base: ",
}

// ui returns the label set for the configured site language.
func (s *Site) ui() UIText {
	lang := ""
	if s.Cfg != nil {
		lang = s.Cfg.Site.Lang
	}
	if isChineseLang(lang) {
		return uiChinese
	}
	return uiEnglish
}

// isChineseLang reports whether the configured site language selects the
// Chinese labels: any language tag starting with "zh" (zh, zh-CN, zh-TW, ...)
// is Chinese; every other value (including the empty string) is English.
func isChineseLang(lang string) bool {
	l := strings.ToLower(strings.TrimSpace(lang))
	return strings.HasPrefix(l, "zh")
}

// ItemsUnderFolder is the folder listing count label.
func (u UIText) ItemsUnderFolder(n int) string {
	if u.zh {
		return fmt.Sprintf("此文件夹下有%d条笔记。", n)
	}
	if n == 1 {
		return "1 item under this folder."
	}
	return fmt.Sprintf("%d items under this folder.", n)
}

// ItemsUnderTag is the tag listing count label.
func (u UIText) ItemsUnderTag(n int) string {
	if u.zh {
		return fmt.Sprintf("此标签下有%d条笔记。", n)
	}
	if n == 1 {
		return "1 item with this tag."
	}
	return fmt.Sprintf("%d items with this tag.", n)
}

// ReadingTime is the content-meta reading time label.
func (u UIText) ReadingTime(minutes int) string {
	if u.zh {
		return fmt.Sprintf("%d分钟阅读", minutes)
	}
	return fmt.Sprintf("%d min read", minutes)
}

// TagCount is the short count shown next to a tag in the tag index.
func (u UIText) TagCount(n int) string {
	if u.zh {
		return fmt.Sprintf("%d 条", n)
	}
	if n == 1 {
		return "1 item"
	}
	return fmt.Sprintf("%d items", n)
}

// BrokenLink is the tooltip for a link whose target was not found.
func (u UIText) BrokenLink(raw string) string {
	if u.zh {
		return "未找到链接: " + raw
	}
	return "Link not found: " + raw
}

// FolderTitle is the heading for a generated folder page.
func (u UIText) FolderTitle(path string) string {
	return u.FolderPrefix + path
}

// TagTitle is the heading for a tag page.
func (u UIText) TagTitle(name string) string {
	return u.TagPrefix + name
}

// DateLayout returns the display layout for a note date in this language.
func (u UIText) DateLayout() string {
	if u.zh {
		return "2006年1月02日"
	}
	return "Jan 02, 2006"
}

// ViewTypeName returns the localized default caption for a base view whose
// name was derived from its type (Obsidian's "Table"/"Cards"/"List"). An empty
// result means the caller should keep the original name.
func (u UIText) ViewTypeName(viewType string) string {
	if !u.zh {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(viewType)) {
	case "table":
		return "表格"
	case "cards":
		return "卡片"
	case "list":
		return "列表"
	}
	return ""
}

// ViewName is the fallback caption for an unnamed Base view.
func (u UIText) ViewName(n int) string {
	if u.zh {
		return fmt.Sprintf("视图 %d", n)
	}
	return fmt.Sprintf("View %d", n)
}
