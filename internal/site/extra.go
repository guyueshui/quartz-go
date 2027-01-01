package site

import (
	"encoding/json"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
	"github.com/yychi/quartz-go/internal/vault"
)

// ExtraPage is a non-markdown page rendered as an optional feature:
// Obsidian Canvas (.canvas) and Bases (.base). Both are disabled by default
// (features.canvas / features.bases).
type ExtraPage struct {
	RelPath string
	Slug    string
	Title   string
	Kind    vault.Kind
	File    vault.File
	Raw     []byte
	ModTime time.Time
	Size    int64
}

// loadExtraPages indexes the configured canvas/base files as site pages.
func (s *Site) loadExtraPages(files []vault.File) {
	s.extraByPath = map[string]*ExtraPage{}
	s.extraByBase = map[string][]*ExtraPage{}
	s.extraByNoExt = map[string][]*ExtraPage{}
	usedSlugs := s.publishedSlugs()
	for _, f := range sortedFilesByPath(files) {
		if !s.Cfg.Publish.ShouldPublish(f.RelPath, nil) {
			continue
		}
		raw, err := os.ReadFile(f.AbsPath)
		if err != nil {
			s.warnf("read %s: %v", f.RelPath, err)
			continue
		}
		ep := newExtraPage(f, raw, usedSlugs.claimExtraSlug(f.RelPath))
		s.ExtraPages = append(s.ExtraPages, ep)
		s.indexExtra(ep)
	}
}

// slugClaims tracks the slugs handed out so far. Extra pages must not clobber
// a markdown page or each other, so a taken slug falls back to its file
// extension.
type slugClaims map[string]bool

// publishedSlugs reserves the slug of every published note.
func (s *Site) publishedSlugs() slugClaims {
	used := make(slugClaims, len(s.Published))
	for _, d := range s.Published {
		used[d.Slug] = true
	}
	return used
}

// claimExtraSlug returns the page slug for an extra page at relPath. A slug
// already used by a note or an earlier extra page gets the lower-cased file
// extension appended so the two pages do not overwrite each other.
func (c slugClaims) claimExtraSlug(relPath string) string {
	ext := path.Ext(relPath)
	pageSlug := slug.FilePath(strings.TrimSuffix(relPath, ext))
	if c[pageSlug] {
		pageSlug += strings.ToLower(ext)
	}
	c[pageSlug] = true
	return pageSlug
}

func sortedFilesByPath(files []vault.File) []vault.File {
	sorted := append([]vault.File(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].RelPath < sorted[j].RelPath })
	return sorted
}

func newExtraPage(f vault.File, raw []byte, pageSlug string) *ExtraPage {
	return &ExtraPage{
		RelPath: f.RelPath,
		Slug:    pageSlug,
		Title:   path.Base(strings.TrimSuffix(f.RelPath, path.Ext(f.RelPath))),
		Kind:    f.Kind,
		File:    f,
		Raw:     raw,
		ModTime: f.ModTime,
		Size:    f.Size,
	}
}

func (s *Site) indexExtra(ep *ExtraPage) {
	s.extraByPath[normalizeRel(ep.RelPath)] = ep
	baseName := path.Base(ep.RelPath)
	s.extraByBase[normalizeName(baseName)] = append(s.extraByBase[normalizeName(baseName)], ep)
	noExt := strings.TrimSuffix(baseName, path.Ext(baseName))
	s.extraByNoExt[normalizeName(noExt)] = append(s.extraByNoExt[normalizeName(noExt)], ep)
}

func (s *Site) chooseExtra(source *ofm.Doc, list []*ExtraPage) *ExtraPage {
	if len(list) == 1 {
		return list[0]
	}
	candidates := list
	if source != nil {
		candidates = preferSameDir(source.RelPath, list, func(ep *ExtraPage) string { return ep.RelPath })
	}
	return pickShallowest(candidates, func(ep *ExtraPage) string { return ep.RelPath })
}

// findExtraTarget resolves a wikilink destination to a canvas/base page.
func (s *Site) findExtraTarget(source *ofm.Doc, raw string) *ExtraPage {
	t := strings.TrimSpace(raw)
	if t == "" {
		return nil
	}
	key := normalizeRel(t)
	if strings.Contains(key, "/") {
		if ep := s.extraByPath[key]; ep != nil {
			return ep
		}
	}
	baseName := path.Base(t)
	if list := s.extraByBase[normalizeName(baseName)]; len(list) > 0 {
		return s.chooseExtra(source, list)
	}
	noExt := strings.TrimSuffix(baseName, path.Ext(baseName))
	if list := s.extraByNoExt[normalizeName(noExt)]; len(list) > 0 {
		return s.chooseExtra(source, list)
	}
	return nil
}

func (s *Site) recordExtraEdge(sourceSlug, targetSlug string) {
	if sourceSlug == "" || targetSlug == "" || sourceSlug == targetSlug {
		return
	}
	s.extraEdges = append(s.extraEdges, [2]string{sourceSlug, targetSlug})
}

// extraTitles returns a slug -> title map for canvas/base pages (used by
// canvas file nodes and base table links).
func (s *Site) extraBySlug(slug string) *ExtraPage {
	for _, ep := range s.ExtraPages {
		if ep.Slug == slug {
			return ep
		}
	}
	return nil
}

// extraSearchText extracts searchable text from an extra page (canvas node
// text/labels; bases use their title only).
func extraSearchText(ep *ExtraPage) string {
	if ep.Kind == vault.KindCanvas {
		var cf canvasFile
		if err := json.Unmarshal(ep.Raw, &cf); err == nil {
			var b strings.Builder
			for _, n := range cf.Nodes {
				b.WriteString(n.Text)
				b.WriteByte(' ')
				b.WriteString(n.Label)
				b.WriteByte(' ')
				b.WriteString(n.File)
				b.WriteByte(' ')
			}
			return b.String()
		}
	}
	return ""
}
