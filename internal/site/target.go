package site

import (
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/yychi/quartz-go/internal/ofm"
)

// ------------------------------------------------------------- lookup

func (s *Site) lookupTarget(source *ofm.Doc, raw string) (*ofm.Doc, string, bool) {
	t := strings.TrimSpace(raw)
	if t == "" {
		return nil, "", false
	}
	noMD := strings.TrimSuffix(t, ".md")
	if strings.Contains(noMD, "/") {
		key := normalizeRel(noMD)
		docs := s.ByPath[key]
		if len(docs) == 0 {
			docs = s.lookupPathSuffix(key)
		}
		if len(docs) > 0 {
			return s.chooseDoc(source, docs), "", len(docs) > 1
		}
		akey := normalizeRel(t)
		if rel, ok := s.AssetByPath[akey]; ok {
			return nil, rel, false
		}
		if rels := s.lookupAssetSuffix(akey); len(rels) > 0 {
			return nil, s.chooseAsset(source, rels), len(rels) > 1
		}
		return nil, "", false
	}
	baseKey := normalizeName(noMD)
	if docs := s.ByBase[baseKey]; len(docs) > 0 {
		return s.chooseDoc(source, docs), "", len(docs) > 1
	}
	if docs := s.ByAlias[normalizeName(noMD)]; len(docs) > 0 {
		return s.chooseDoc(source, docs), "", len(docs) > 1
	}
	akey := normalizeRel(t)
	if rel, ok := s.AssetByPath[akey]; ok {
		return nil, rel, false
	}
	if rels := s.AssetByBase[normalizeName(path.Base(t))]; len(rels) > 0 {
		return nil, s.chooseAsset(source, rels), len(rels) > 1
	}
	return nil, "", false
}

func (s *Site) lookupPathSuffix(key string) []*ofm.Doc {
	var out []*ofm.Doc
	for p, docs := range s.ByPath {
		if strings.HasSuffix(p, "/"+key) {
			out = append(out, docs...)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RelPath < out[j].RelPath })
	return out
}

func (s *Site) lookupAssetSuffix(key string) []string {
	var out []string
	for p, rel := range s.AssetByPath {
		if strings.HasSuffix(p, "/"+key) {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return out
}

func (s *Site) chooseDoc(source *ofm.Doc, docs []*ofm.Doc) *ofm.Doc {
	if len(docs) == 1 {
		return docs[0]
	}
	return pickShallowest(
		preferSameDir(source.RelPath, docs, func(d *ofm.Doc) string { return d.RelPath }),
		func(d *ofm.Doc) string { return d.RelPath },
	)
}

func (s *Site) chooseAsset(source *ofm.Doc, rels []string) string {
	if len(rels) == 1 {
		return rels[0]
	}
	return pickShallowest(
		preferSameDir(source.RelPath, rels, func(r string) string { return r }),
		func(r string) string { return r },
	)
}

// preferSameDir narrows a candidate pool to the source's directory when that
// leaves a single candidate, or to the same-directory candidates when there are
// several. Otherwise the whole pool is returned.
func preferSameDir[T any](sourceRel string, items []T, pathOf func(T) string) []T {
	if len(items) <= 1 {
		return items
	}
	dir := path.Dir(sourceRel)
	var same []T
	for _, item := range items {
		if path.Dir(pathOf(item)) == dir {
			same = append(same, item)
		}
	}
	if len(same) > 0 {
		return same
	}
	return items
}

// pickShallowest returns the item with the shallowest, shortest, then
// lexicographically smallest path. Ties keep their input order.
func pickShallowest[T any](items []T, pathOf func(T) string) T {
	sorted := append([]T(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return preferPath(pathOf(sorted[i]), pathOf(sorted[j]))
	})
	return sorted[0]
}

// preferPath orders vault paths deterministically by folder depth, then path
// length, then lexicographic order.
func preferPath(a, b string) bool {
	if da, db := strings.Count(a, "/"), strings.Count(b, "/"); da != db {
		return da < db
	}
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

func internalDest(dest string) bool {
	d := strings.TrimSpace(dest)
	if d == "" || strings.HasPrefix(d, "#") || strings.HasPrefix(d, "//") {
		return false
	}
	return !schemeRe.MatchString(d)
}

func splitDest(dest string) (string, string) {
	if i := strings.IndexByte(dest, '#'); i >= 0 {
		return dest[:i], dest[i+1:]
	}
	return dest, ""
}

// localDestPath resolves an internal markdown destination to a cleaned
// vault-relative path plus its raw fragment. ok is false for external links,
// root fragment links (starting with '#') and empty paths.
func localDestPath(source *ofm.Doc, dest string) (rel, frag string, ok bool) {
	if !internalDest(dest) {
		return "", "", false
	}
	p, frag := splitDest(dest)
	if dec, err := url.PathUnescape(p); err == nil {
		p = dec
	}
	if p == "" {
		return "", "", false
	}
	if strings.HasPrefix(p, "/") {
		rel = strings.TrimPrefix(p, "/")
	} else {
		rel = path.Join(path.Dir(source.RelPath), p)
	}
	return path.Clean(rel), frag, true
}

func escapesVault(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, "../")
}
