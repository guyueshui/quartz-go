package site

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
)

// CrumbView is one breadcrumb segment, matching Quartz's Breadcrumbs markup.
type CrumbView struct {
	Name string
	Href string
	Last bool
}

// TOCItem is one table-of-contents entry; Depth is normalized so the topmost
// heading in the note sits at depth 0 (Quartz normalizes this way).
type TOCItem struct {
	ID    string
	Text  string
	Depth int
	Level int
}

// TagLink is a tag rendered as a link pill.
type TagLink struct {
	Name string
	Href string
}

// PropertyRow is a rendered frontmatter property in the Quartz 5 style
// "Properties" block.
type PropertyRow struct {
	Key   string
	Kind  string // "tags", "pills" or "text"
	Value string
	Pills []TagLink
}

// reservedProperties are frontmatter keys Quartz (or this site) consumes for
// other purposes and does not list in the properties panel.
var reservedProperties = map[string]bool{
	"title": true, "date": true, "created": true, "modified": true,
	"lastmod": true, "updated": true, "published": true, "draft": true,
	"publish": true, "permalink": true, "aliases": true, "alias": true,
	"cssclasses": true, "tags": true, "tag": true, "description": true,
	"mathjax": true, "dg-publish": true, "auto-heading": true, "comment": true,
}

func isHiddenProperty(key string) bool {
	k := strings.ToLower(key)
	if reservedProperties[k] {
		return true
	}
	for _, p := range hiddenPropertyPrefixes {
		if strings.HasPrefix(k, p) {
			return true
		}
	}
	return false
}

var hiddenPropertyPrefixes = []string{"excalidraw-", "kanban-"}

// tocItems mirrors Quartz's TableOfContents transformer: headings up to h3,
// only shown when there are at least two, depth normalized to the top heading.
func tocItems(doc *ofm.Doc) []TOCItem {
	if doc == nil {
		return nil
	}
	if v, ok := doc.FrontMatter["enableToc"]; ok {
		if b, ok := v.(bool); ok && !b {
			return nil
		}
	}
	var items []TOCItem
	minLevel := 7
	for _, h := range doc.Headings {
		if h.Level > 3 {
			continue
		}
		if h.Level < minLevel {
			minLevel = h.Level
		}
		items = append(items, TOCItem{ID: h.ID, Text: h.Text, Level: h.Level})
	}
	if len(items) <= 1 {
		return nil
	}
	for i := range items {
		items[i].Depth = items[i].Level - minLevel
	}
	return items
}

func (s *Site) folderIndexDoc(prefix string) *ofm.Doc {
	docs := s.ByPath[normalizeRel(prefix+"/index")]
	if len(docs) == 0 {
		return nil
	}
	for _, d := range docs {
		if s.PubSet[d] {
			return d
		}
	}
	return nil
}

// breadcrumbs builds the Home > folder > current trail. Ancestors link only
// when that folder actually has an index page.
// folderExists reports whether a folder path has a tree node (every folder
// gets a page, real or synthetic).
func (s *Site) folderExists(prefix string) bool {
	segs := strings.Split(prefix, "/")
	n := s.Root
	for _, seg := range segs {
		var next *TreeNode
		for _, c := range n.Children {
			if c.IsFolder && c.Name == seg {
				next = c
				break
			}
		}
		if next == nil {
			return false
		}
		n = next
	}
	return true
}

func (s *Site) breadcrumbs(pageSlug, currentTitle string, doc *ofm.Doc) []CrumbView {
	if pageSlug == "index" || pageSlug == "404" {
		return nil
	}
	crumbs := []CrumbView{{Name: s.ui().Home, Href: slug.PageHref(pageSlug, "index")}}
	if strings.HasPrefix(pageSlug, "tags/") {
		crumbs = append(crumbs, CrumbView{Name: currentTitle, Last: true})
		return crumbs
	}
	segs := strings.Split(pageSlug, "/")
	if len(segs) > 1 && segs[len(segs)-1] == "index" {
		segs = segs[:len(segs)-1]
	}
	for i, seg := range segs {
		prefix := strings.Join(segs[:i+1], "/")
		if i == len(segs)-1 {
			crumbs = append(crumbs, CrumbView{Name: lastCrumbName(currentTitle, doc), Last: true})
			break
		}
		crumbs = append(crumbs, s.ancestorCrumb(pageSlug, prefix, seg))
	}
	return crumbs
}

func lastCrumbName(currentTitle string, doc *ofm.Doc) string {
	if doc != nil && doc.Title != "" {
		return doc.Title
	}
	return currentTitle
}

// ancestorCrumb labels a folder crumb with its index note's title when one
// exists, and links it only when the folder has a page in the tree.
func (s *Site) ancestorCrumb(pageSlug, prefix, fallback string) CrumbView {
	name := fallback
	if fdoc := s.folderIndexDoc(prefix); fdoc != nil && fdoc.Title != "" {
		name = fdoc.Title
	}
	href := ""
	if s.folderExists(prefix) {
		href = slug.PageHref(pageSlug, folderSlug(prefix))
	}
	return CrumbView{Name: name, Href: href}
}

// contentMeta returns the ISO date, display date, reading minutes and whether
// any content meta should be shown at all.
func (s *Site) contentMeta(doc *ofm.Doc) (iso, display string, minutes int, ok bool) {
	if doc == nil {
		return "", "", 0, false
	}
	text := ofm.PlainText(doc.AST, doc.Source)
	if strings.TrimSpace(text) == "" {
		return "", "", 0, false
	}
	minutes = readingMinutes(text)
	if t, found := s.noteDate(doc); found {
		iso, display = s.noteDateStrings(t)
	}
	return iso, display, minutes, true
}

const (
	dateISOFormat = "2006-01-02T15:04:05.000Z"
)

// noteDateStrings formats a note date as the machine-readable datetime
// attribute and the human-readable listing label in the site language.
func (s *Site) noteDateStrings(t time.Time) (iso, display string) {
	return t.UTC().Format(dateISOFormat), t.Format(s.ui().DateLayout())
}

// noteDate returns the date shown for a note, mirroring Quartz's "modified"
// default date type with the priority git -> frontmatter -> filesystem.
//
// The last git commit wins when the vault is a git work tree (matching the
// reference site's CreatedModifiedDate priority git -> frontmatter ->
// filesystem). Untracked notes use their frontmatter dates
// (modified/lastmod/updated/last-modified, then date/created/published) and
// finally the file mtime.
func (s *Site) noteDate(doc *ofm.Doc) (time.Time, bool) {
	if doc == nil {
		return time.Time{}, false
	}
	if t, ok := s.GitTimes[doc.RelPath]; ok {
		return t, true
	}
	for _, key := range frontmatterDateKeys {
		if v, ok := lookupFrontMatter(doc.FrontMatter, key); ok {
			if t, ok := frontmatterTime(v); ok {
				return t, true
			}
		}
	}
	if t, ok := s.FileTimes[doc.RelPath]; ok {
		return t, true
	}
	return time.Time{}, false
}

// frontmatterDateKeys lists the date fields checked in order when a note has
// no git commit time: modification dates first, then creation/publish dates.
var frontmatterDateKeys = []string{
	"modified", "lastmod", "updated", "last-modified",
	"date", "created", "published", "publishDate",
}

// lookupFrontMatter looks up a frontmatter key, falling back to a
// case-insensitive match like Obsidian's property lookup.
func lookupFrontMatter(fm map[string]any, key string) (any, bool) {
	if fm == nil {
		return nil, false
	}
	if v, ok := fm[key]; ok {
		return v, true
	}
	for k, v := range fm {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	return nil, false
}

func frontmatterTime(v any) (time.Time, bool) {
	switch x := v.(type) {
	case time.Time:
		return x, true
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return time.Time{}, false
		}
		for _, layout := range []string{
			time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05",
			"2006-01-02 15:04", "2006-01-02",
		} {
			if t, err := time.Parse(layout, s); err == nil {
				return t, true
			}
		}
	}
	if ts, ok := v.(int); ok && ts > 0 {
		return time.Unix(int64(ts), 0), true
	}
	return time.Time{}, false
}

// readingMinutes approximates the `reading-time` npm package used by Quartz:
// 200 latin words per minute plus 500 CJK characters per minute.
func readingMinutes(text string) int {
	words, cjk := 0, 0
	inWord := false
	for _, r := range text {
		if isCJK(r) {
			cjk++
			inWord = false
			continue
		}
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			inWord = false
			continue
		}
		if !inWord {
			words++
			inWord = true
		}
	}
	m := float64(words)/200 + float64(cjk)/500
	n := int(math.Ceil(m))
	if n < 1 {
		n = 1
	}
	return n
}

func isCJK(r rune) bool {
	switch {
	case r >= 0x4E00 && r <= 0x9FFF,
		r >= 0x3400 && r <= 0x4DBF,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0x3040 && r <= 0x30FF,
		r >= 0xAC00 && r <= 0xD7AF:
		return true
	}
	return false
}

// properties builds the Quartz 5 "Properties" block: tags first, then the
// remaining frontmatter keys sorted alphabetically.
func (s *Site) properties(pageSlug string, doc *ofm.Doc) []PropertyRow {
	if doc == nil {
		return nil
	}
	var rows []PropertyRow
	if len(doc.Tags) > 0 {
		var pills []TagLink
		for _, t := range doc.Tags {
			pills = append(pills, TagLink{
				Name: t,
				Href: slug.PageHref(pageSlug, "tags/"+slug.TagSlug(t)),
			})
		}
		rows = append(rows, PropertyRow{Key: "tags", Kind: "tags", Pills: pills})
	}
	keys := make([]string, 0, len(doc.FrontMatter))
	for k := range doc.FrontMatter {
		// Tags get their own pinned row above, and reserved keys are consumed
		// by the renderer, so neither belongs in the sorted property list.
		if isHiddenProperty(k) {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if row, ok := propertyRow(k, doc.FrontMatter[k]); ok {
			rows = append(rows, row)
		}
	}
	return rows
}

// maxPillValues is the most list items still rendered as pills; longer lists
// fall back to a single comma-separated text value.
const maxPillValues = 8

// propertyRow renders one frontmatter value. ok is false when the value is
// empty and should not appear in the properties panel.
func propertyRow(key string, v any) (PropertyRow, bool) {
	switch x := v.(type) {
	case nil:
		return PropertyRow{}, false
	case []any:
		var plain []string
		for _, e := range x {
			if str := strings.TrimSpace(fmt.Sprint(e)); str != "" {
				plain = append(plain, str)
			}
		}
		if len(plain) == 0 {
			return PropertyRow{}, false
		}
		if len(plain) <= maxPillValues {
			return PropertyRow{Key: key, Kind: "pills", Pills: taglessPills(plain)}, true
		}
		return PropertyRow{Key: key, Kind: "text", Value: strings.Join(plain, ", ")}, true
	case []string:
		if len(x) == 0 {
			return PropertyRow{}, false
		}
		return PropertyRow{Key: key, Kind: "pills", Pills: taglessPills(x)}, true
	default:
		str := strings.TrimSpace(fmt.Sprint(x))
		if str == "" {
			return PropertyRow{}, false
		}
		return PropertyRow{Key: key, Kind: "text", Value: str}, true
	}
}

// taglessPills renders a generic list property value as plain pills (not tag
// links), matching Quartz's multi-select pills.
func taglessPills(vals []string) []TagLink {
	out := make([]TagLink, 0, len(vals))
	for _, v := range vals {
		out = append(out, TagLink{Name: v})
	}
	return out
}
