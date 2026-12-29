package site

import (
	stdhtml "html"
	"html/template"
	"strconv"
	"strings"

	"github.com/yychi/quartz-go/internal/slug"
)

// tagIndexSlug is the Quartz-style URL for the list of all tags.
const tagIndexSlug = "tags/index"

// tagIndexPageData builds the "Tag index" page at tags/index. A real tag named
// "index" occupies the same slug; in that case the tag's own page wins and the
// index page is skipped with a warning.
func (s *Site) tagIndexPageData() *PageData {
	for _, g := range s.Tags {
		if g.Slug == tagIndexSlug {
			s.warnf("tag index page skipped: tag %q already uses slug %q", g.Name, g.Slug)
			return nil
		}
	}
	const title = "Tag index"
	data := s.makePageData(tagIndexSlug, title, "", nil)
	data.Layout = layoutListing
	data.Listing = template.HTML(s.tagIndexHTML())
	data.ArticleTitle = title
	data.Breadcrumbs = []CrumbView{
		{Name: "Home", Href: slug.PageHref(tagIndexSlug, "index")},
		{Name: title, Last: true},
	}
	return data
}

// tagIndexHTML lists every tag with its note count and the notes carrying it.
func (s *Site) tagIndexHTML() string {
	var b strings.Builder
	b.WriteString(`<div class="tag-index">`)
	for _, key := range s.TagOrder {
		g := s.Tags[key]
		b.WriteString(`<section class="tag-index-group">`)
		b.WriteString(`<h2 class="tag-index-title"><a class="internal internal-link tag-link" href="`)
		b.WriteString(stdhtml.EscapeString(slug.PageHref(tagIndexSlug, g.Slug)))
		b.WriteString(`">`)
		b.WriteString(stdhtml.EscapeString(g.Name))
		b.WriteString(`</a> <span class="tag-index-count">`)
		b.WriteString(tagCountLabel(len(g.Docs)))
		b.WriteString(`</span></h2>`)
		b.WriteString(s.docsListingHTML(tagIndexSlug, g.Docs))
		b.WriteString(`</section>`)
	}
	b.WriteString(`</div>`)
	return b.String()
}

func tagCountLabel(n int) string {
	if n == 1 {
		return "1 item"
	}
	return strconv.Itoa(n) + " items"
}
