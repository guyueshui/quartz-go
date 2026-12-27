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
	used := map[string]bool{}
	for _, d := range s.Published {
		used[d.Slug] = true
	}
	sorted := append([]vault.File(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].RelPath < sorted[j].RelPath })
	for _, f := range sorted {
		if !s.Cfg.Publish.ShouldPublish(f.RelPath, nil) {
			continue
		}
		raw, err := os.ReadFile(f.AbsPath)
		if err != nil {
			s.warnf("read %s: %v", f.RelPath, err)
			continue
		}
		ext := path.Ext(f.RelPath)
		base := strings.TrimSuffix(f.RelPath, ext)
		pgSlug := slug.FilePath(base)
		if used[pgSlug] {
			// Avoid clobbering a markdown page with the same name.
			pgSlug += strings.ToLower(ext)
		}
		used[pgSlug] = true
		ep := &ExtraPage{
			RelPath: f.RelPath,
			Slug:    pgSlug,
			Title:   path.Base(base),
			Kind:    f.Kind,
			File:    f,
			Raw:     raw,
			ModTime: f.ModTime,
			Size:    f.Size,
		}
		s.ExtraPages = append(s.ExtraPages, ep)
		s.extraByPath[normalizeRel(f.RelPath)] = ep
		baseName := path.Base(f.RelPath)
		s.extraByBase[normalizeName(baseName)] = append(s.extraByBase[normalizeName(baseName)], ep)
		noExt := strings.TrimSuffix(baseName, path.Ext(baseName))
		s.extraByNoExt[normalizeName(noExt)] = append(s.extraByNoExt[normalizeName(noExt)], ep)
	}
}

func (s *Site) chooseExtra(source *ofm.Doc, list []*ExtraPage) *ExtraPage {
	if len(list) == 1 {
		return list[0]
	}
	sorted := append([]*ExtraPage(nil), list...)
	sort.SliceStable(sorted, func(i, j int) bool {
		di, dj := strings.Count(sorted[i].RelPath, "/"), strings.Count(sorted[j].RelPath, "/")
		if di != dj {
			return di < dj
		}
		if len(sorted[i].RelPath) != len(sorted[j].RelPath) {
			return len(sorted[i].RelPath) < len(sorted[j].RelPath)
		}
		return sorted[i].RelPath < sorted[j].RelPath
	})
	return sorted[0]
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
