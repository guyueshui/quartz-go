package site

import (
	stdhtml "html"
	"path/filepath"
	"strings"
	"time"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
)

type listEntry struct {
	title    string
	slug     string
	doc      *ofm.Doc
	relPath  string // vault-relative path (folder path or extra page path)
	isFolder bool
}

func (s *Site) listingHTML(currentSlug, parentPath string, children []*TreeNode) string {
	if len(children) == 0 {
		return ""
	}
	var entries []listEntry
	for _, c := range children {
		if e, ok := listingEntry(c, parentPath); ok {
			entries = append(entries, e)
		}
	}
	label := s.ui().ItemsUnderFolder(len(entries))
	return s.renderListing(currentSlug, label, entries)
}

// listingEntry converts one explorer tree node into a listing row. ok is false
// for nodes without a page (neither a document nor an extra page).
func listingEntry(c *TreeNode, parentPath string) (listEntry, bool) {
	switch {
	case c.IsFolder:
		path := joinFolderPath(parentPath, c.Name)
		title := c.Name
		if c.IndexDoc != nil && c.IndexDoc.Title != "" {
			title = c.IndexDoc.Title
		}
		return listEntry{
			title:    title,
			slug:     folderTargetSlug(c, path),
			doc:      c.IndexDoc,
			relPath:  path,
			isFolder: true,
		}, true
	case c.Doc != nil:
		return listEntry{title: c.Doc.Title, slug: c.Doc.Slug, doc: c.Doc}, true
	case c.Extra != nil:
		return listEntry{title: c.Extra.Title, slug: c.Extra.Slug, relPath: c.RelPath}, true
	}
	return listEntry{}, false
}

func (s *Site) docsListingHTML(currentSlug string, docs []*ofm.Doc) string {
	if len(docs) == 0 {
		return ""
	}
	entries := make([]listEntry, len(docs))
	for i, d := range docs {
		entries[i] = listEntry{title: d.Title, slug: d.Slug, doc: d, relPath: d.RelPath}
	}
	label := s.ui().ItemsUnderTag(len(entries))
	return s.renderListing(currentSlug, label, entries)
}

// renderListing wraps the shared listing markup around a count label and its
// entries.
func (s *Site) renderListing(currentSlug, label string, entries []listEntry) string {
	var b strings.Builder
	b.WriteString(`<div class="page-listing"><p>`)
	b.WriteString(label)
	b.WriteString(`</p><div><ul class="section-ul">`)
	for _, e := range entries {
		s.writeListingDoc(&b, currentSlug, e)
	}
	b.WriteString(`</ul></div></div>`)
	return b.String()
}

func (s *Site) writeListingDoc(b *strings.Builder, currentSlug string, e listEntry) {
	b.WriteString(`<li class="section-li"><div class="section"><p class="meta">`)
	if t, ok := s.listingDate(e); ok {
		iso, display := s.noteDateStrings(t)
		b.WriteString(`<time datetime="`)
		b.WriteString(iso)
		b.WriteString(`">`)
		b.WriteString(display)
		b.WriteString(`</time>`)
	}
	b.WriteString(`</p><div class="desc"><h3><a class="internal internal-link" href="`)
	b.WriteString(stdhtml.EscapeString(slug.PageHref(currentSlug, e.slug)))
	b.WriteString(`">`)
	b.WriteString(stdhtml.EscapeString(e.title))
	b.WriteString(`</a></h3></div>`)
	if e.doc != nil && len(e.doc.Tags) > 0 {
		b.WriteString(`<ul class="tags">`)
		for _, t := range e.doc.Tags {
			b.WriteString(`<li><a class="internal internal-link tag-link" href="`)
			b.WriteString(stdhtml.EscapeString(slug.PageHref(currentSlug, "tags/"+slug.TagSlug(t))))
			b.WriteString(`">`)
			b.WriteString(stdhtml.EscapeString(t))
			b.WriteString(`</a></li>`)
		}
		b.WriteString(`</ul>`)
	}
	b.WriteString(`</div></li>`)
}

// listingDate returns the date for a listing entry. Folder entries without an
// index note have no document of their own; matching Quartz's folder pages,
// they take the most recent date of the notes inside them.
func (s *Site) listingDate(e listEntry) (time.Time, bool) {
	if e.doc != nil {
		return s.noteDate(e.doc)
	}
	if e.isFolder && e.relPath != "" {
		return s.latestFolderDate(e.relPath)
	}
	if e.relPath != "" {
		if t, ok := s.GitTimes[e.relPath]; ok {
			return t, true
		}
		if t, ok := s.FileTimes[e.relPath]; ok {
			return t, true
		}
	}
	return time.Time{}, false
}

func (s *Site) latestFolderDate(folder string) (time.Time, bool) {
	prefix := strings.TrimSuffix(filepath.ToSlash(folder), "/") + "/"
	// Published notes carry their resolved date; the git and mtime maps cover
	// attachments and notes that are not published, which still show up as
	// folder contents. The git and mtime maps are only consulted when no note
	// below the folder has a date.
	latest := time.Time{}
	for _, doc := range s.Published {
		if !strings.HasPrefix(doc.RelPath, prefix) {
			continue
		}
		if t, ok := s.noteDate(doc); ok && t.After(latest) {
			latest = t
		}
	}
	if latest.IsZero() {
		latest = latestUnderPrefix(s.GitTimes, prefix)
	}
	if latest.IsZero() {
		latest = latestUnderPrefix(s.FileTimes, prefix)
	}
	if latest.IsZero() {
		return time.Time{}, false
	}
	return latest, true
}

// latestUnderPrefix returns the newest timestamp among paths below prefix.
func latestUnderPrefix(times map[string]time.Time, prefix string) time.Time {
	var latest time.Time
	for rel, t := range times {
		if strings.HasPrefix(rel, prefix) && t.After(latest) {
			latest = t
		}
	}
	return latest
}
