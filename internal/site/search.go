package site

import (
	"bytes"
	"encoding/json"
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

const maxSearchContent = 20000

// buildSearchIndex assembles the search index keyed by page slug, like
// Quartz's ContentIndex emitter.
func (s *Site) buildSearchIndex() map[string]searchEntry {
	index := make(map[string]searchEntry, len(s.Published))
	for _, doc := range s.Published {
		index[doc.Slug] = newSearchEntry(doc.Slug, doc.Title, ofm.PlainText(doc.AST, doc.Source), doc.Tags)
	}
	for _, ep := range s.ExtraPages {
		index[ep.Slug] = newSearchEntry(ep.Slug, ep.Title, ep.Title+" "+extraSearchText(ep), nil)
	}
	return index
}

// searchIndexJSON encodes static/contentIndex.json for emission. Building it
// before the output directory is touched keeps a failed build from destroying
// the last output.
func (s *Site) searchIndexJSON() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s.buildSearchIndex()); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func newSearchEntry(pageSlug, title, raw string, tags []string) searchEntry {
	text := strings.Join(strings.Fields(raw), " ")
	if runes := []rune(text); len(runes) > maxSearchContent {
		text = string(runes[:maxSearchContent])
	}
	if tags == nil {
		tags = []string{}
	}
	return searchEntry{
		Slug:    pageSlug,
		URL:     strings.TrimPrefix(slug.PageHref("index", pageSlug), "./"),
		Title:   title,
		Tags:    tags,
		Content: text,
	}
}
