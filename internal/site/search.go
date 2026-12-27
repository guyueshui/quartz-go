package site

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
)

// searchEntry mirrors the subset of Quartz's contentIndex.json that the search
// UI consumes.
type searchEntry struct {
	Slug    string   `json:"slug"`
	URL     string   `json:"url"`
	Title   string   `json:"title"`
	Tags    []string `json:"tags"`
	Content string   `json:"content"`
}

// writeSearchIndex emits static/contentIndex.json keyed by page slug, like
// Quartz's ContentIndex emitter.
func (s *Site) writeSearchIndex(outDir string) error {
	index := make(map[string]searchEntry, len(s.Published))
	for _, doc := range s.Published {
		text := ofm.PlainText(doc.AST, doc.Source)
		text = strings.Join(strings.Fields(text), " ")
		runes := []rune(text)
		if len(runes) > 20000 {
			text = string(runes[:20000])
		}
		tags := doc.Tags
		if tags == nil {
			tags = []string{}
		}
		href := strings.TrimPrefix(slug.PageHref("index", doc.Slug), "./")
		index[doc.Slug] = searchEntry{
			Slug:    doc.Slug,
			URL:     href,
			Title:   doc.Title,
			Tags:    tags,
			Content: text,
		}
	}
	for _, ep := range s.ExtraPages {
		text := strings.Join(strings.Fields(ep.Title+" "+extraSearchText(ep)), " ")
		runes := []rune(text)
		if len(runes) > 20000 {
			text = string(runes[:20000])
		}
		href := strings.TrimPrefix(slug.PageHref("index", ep.Slug), "./")
		index[ep.Slug] = searchEntry{
			Slug:    ep.Slug,
			URL:     href,
			Title:   ep.Title,
			Tags:    []string{},
			Content: text,
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(index); err != nil {
		return err
	}
	return writeFile(filepath.Join(outDir, "static", "contentIndex.json"), buf.Bytes())
}
