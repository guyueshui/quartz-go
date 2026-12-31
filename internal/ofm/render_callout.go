package ofm

import (
	"fmt"
	stdhtml "html"
	"strings"

	"github.com/yuin/goldmark/ast"
	ghtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

// renderBlockquote renders ordinary blockquotes and Obsidian callouts. A
// callout is a blockquote with a `data-callout` attribute installed by
// calloutTransformer.
func (r *nodeRenderer) renderBlockquote(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	typ, isCallout := attrString(node, "data-callout")
	if !isCallout {
		return r.renderPlainBlockquote(w, node, entering)
	}
	origType := typ
	typ = canonicalCallout(typ)
	title, _ := attrString(node, "data-callout-title")
	if title == "" {
		if r.zh() {
			title = zhCalloutTitle(typ, origType)
		} else {
			title = defaultCalloutTitle(origType)
		}
	}
	fold, _ := attrString(node, "data-callout-fold")
	if entering {
		label := "Toggle callout"
		if r.zh() {
			label = "折叠或展开标注"
		}
		writeCalloutOpen(w, typ, fold, title, label)
	} else {
		w.WriteString("</div>\n</div>\n")
	}
	return ast.WalkContinue, nil
}

func (r *nodeRenderer) renderPlainBlockquote(w util.BufWriter, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		if node.Attributes() != nil {
			w.WriteString("<blockquote")
			ghtml.RenderAttributes(w, node, ghtml.BlockquoteAttributeFilter)
			w.WriteByte('>')
		} else {
			w.WriteString("<blockquote>\n")
		}
	} else {
		w.WriteString("</blockquote>\n")
	}
	return ast.WalkContinue, nil
}

// defaultCalloutTitle turns a raw callout type such as "warning" or
// "unknown-type" into its display title ("Warning", "Unknown type").
func defaultCalloutTitle(typ string) string {
	return capitalize(strings.ReplaceAll(typ, "-", " "))
}

// zhCalloutTitles mirrors Quartz's zh-CN callout labels. Types outside the
// canonical set (including aliases not folded by canonicalCallout) keep the
// English fallback so custom callouts stay recognizable.
var zhCalloutTitles = map[string]string{
	"note":     "笔记",
	"abstract": "摘要",
	"info":     "提示",
	"todo":     "待办",
	"tip":      "提示",
	"success":  "成功",
	"question": "问题",
	"warning":  "警告",
	"failure":  "失败",
	"danger":   "危险",
	"bug":      "错误",
	"example":  "示例",
	"quote":    "引用",
}

func zhCalloutTitle(canonical, raw string) string {
	if t, ok := zhCalloutTitles[canonical]; ok {
		return t
	}
	return defaultCalloutTitle(raw)
}

// writeCalloutOpen writes the callout wrapper and title bar. Fold is "" for a
// non-collapsible callout, "+" for an expanded one and "-" for a collapsed one.
func writeCalloutOpen(w util.BufWriter, typ, fold, title, foldLabel string) {
	class := "callout " + typ
	if fold != "" {
		class += " is-collapsible"
		if fold == "-" {
			class += " is-collapsed"
		}
	}
	fmt.Fprintf(w, `<div class="%s" data-callout="%s" data-callout-fold="%s"><div class="callout-title"><div class="callout-icon"></div><div class="callout-title-inner">%s</div>`,
		stdhtml.EscapeString(class), stdhtml.EscapeString(typ), stdhtml.EscapeString(fold), stdhtml.EscapeString(title))
	if fold != "" {
		// A real button so keyboard and screen-reader users can collapse the
		// callout; qg-ui.js keeps aria-expanded in sync.
		expanded := "true"
		if fold == "-" {
			expanded = "false"
		}
		fmt.Fprintf(w, `<button type="button" class="fold-callout-icon" aria-expanded="%s" aria-label="%s"></button>`,
			expanded, stdhtml.EscapeString(foldLabel))
	}
	w.WriteString(`</div><div class="callout-content">` + "\n")
}

var calloutAliases = map[string]string{
	"summary": "abstract", "tldr": "abstract",
	"hint": "tip", "important": "tip",
	"check": "success", "done": "success",
	"help": "question", "faq": "question",
	"attention": "warning", "caution": "warning",
	"missing": "failure", "fail": "failure",
	"error": "danger", "cite": "quote",
}

func canonicalCallout(t string) string {
	t = strings.ToLower(t)
	if c, ok := calloutAliases[t]; ok {
		return c
	}
	if t == "" {
		return "note"
	}
	return t
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
