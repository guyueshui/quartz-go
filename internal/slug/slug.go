// Package slug contains the URL/slug conventions. File slugs follow Quartz v4
// (quartz/util/path.ts): case is preserved, whitespace becomes "-", "&" becomes
// "-and-", "%" becomes "-percent", "?" and "#" are removed. Heading anchors
// follow a github-slugger-like algorithm.
package slug

import (
	"path"
	"strings"
	"unicode"
)

// sluggify mirrors Quartz's sluggify() for a path-like string.
func sluggify(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) {
			b.WriteByte('-')
			continue
		}
		switch r {
		case '&':
			b.WriteString("-and-")
		case '%':
			b.WriteString("-percent")
		case '?', '#':
			// dropped
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FilePath converts a vault-relative file path into a Quartz-style slug.
// "notes/About Me.md" -> "notes/About-Me"; "img/photo.png" -> "img/photo.png".
func FilePath(fp string) string {
	fp = strings.TrimPrefix(filepathToSlash(fp), "/")
	fp = strings.TrimSuffix(fp, "/")
	ext := path.Ext(fp)
	without := strings.TrimSuffix(fp, ext)
	if ext == ".md" || ext == ".html" {
		ext = ""
	}
	s := sluggify(without)
	if s == "_index" {
		s = "index"
	} else if strings.HasSuffix(s, "/_index") {
		s = strings.TrimSuffix(s, "/_index") + "/index"
	}
	return s + ext
}

func filepathToSlash(p string) string {
	return strings.ReplaceAll(p, "\\", "/")
}

// Simplify mirrors Quartz's simplifySlug: drop a trailing index segment.
func Simplify(s string) string {
	s = strings.TrimSuffix(s, "/")
	if s == "index" {
		return "/"
	}
	if strings.HasSuffix(s, "/index") {
		s = s[:len(s)-len("index")] // keep trailing "/" removed below
		s = strings.TrimSuffix(s, "/")
	}
	s = strings.Trim(s, "/")
	if s == "" {
		return "/"
	}
	return s
}

// PathToRoot returns the relative prefix from a page slug to the site root.
func PathToRoot(pageSlug string) string {
	parts := strings.Split(strings.Trim(pageSlug, "/"), "/")
	n := len(parts) - 1
	if n <= 0 {
		return "."
	}
	return strings.Repeat("../", n)[:3*n-1]
}

// IsFolderSlug reports whether target is represented by a trailing slash.
func IsFolderSlug(targetSlug string) bool {
	return targetSlug == "index" || strings.HasSuffix(targetSlug, "/index")
}

// PageHref returns the relative href from currentSlug to targetSlug, without
// the ".html" extension, with a trailing slash for folder/index pages.
func PageHref(currentSlug, targetSlug string) string {
	root := PathToRoot(currentSlug)
	simp := Simplify(targetSlug)
	var joined string
	switch {
	case simp == "/":
		joined = root
	case root == ".":
		joined = "./" + simp
	default:
		joined = root + "/" + simp
	}
	if IsFolderSlug(targetSlug) && !strings.HasSuffix(joined, "/") {
		joined += "/"
	}
	return EncodePath(joined)
}

// AssetHref returns the relative href from currentSlug to a vault-relative asset path.
func AssetHref(currentSlug, assetRel string) string {
	root := PathToRoot(currentSlug)
	if root == "." {
		return "./" + EncodePath(strings.TrimPrefix(assetRel, "/"))
	}
	return EncodePath(root + "/" + strings.TrimPrefix(assetRel, "/"))
}

// EncodePath percent-encodes each path segment so hrefs with spaces or CJK are valid.
func EncodePath(p string) string {
	segments := strings.Split(p, "/")
	for i, seg := range segments {
		switch seg {
		case ".", "..", "":
			continue
		}
		segments[i] = pathEscapeSegment(seg)
	}
	return strings.Join(segments, "/")
}

func pathEscapeSegment(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x80 && isUnreserved(c) {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0x0f])
	}
	return b.String()
}

func isUnreserved(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}
	switch c {
	case '-', '_', '.', '~', '!', '$', '&', '\'', '(', ')', '*', '+', ',', ';', '=', ':', '@':
		return true
	}
	return false
}

// TagSlug converts a tag into its URL path segment (nested tags keep "/").
func TagSlug(tag string) string {
	segments := strings.Split(strings.Trim(tag, "/"), "/")
	for i, seg := range segments {
		segments[i] = sluggify(seg)
	}
	return strings.Join(segments, "/")
}

// Anchor converts heading text to an anchor id, github-slugger style.
func Anchor(text string) string {
	lower := strings.ToLower(text)
	var b strings.Builder
	for _, r := range lower {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_':
			b.WriteRune(r)
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			b.WriteRune(r)
		default:
			// drop punctuation and symbols, like github-slugger
		}
	}
	return b.String()
}

// Slugger generates unique anchors, appending -1, -2, ... on collisions.
type Slugger struct {
	used map[string]int
}

func NewSlugger() *Slugger { return &Slugger{used: map[string]int{}} }

func (s *Slugger) Slug(text string) string {
	base := Anchor(text)
	if base == "" {
		base = "section"
	}
	if _, ok := s.used[base]; !ok {
		s.used[base] = 0
		return base
	}
	for {
		s.used[base]++
		cand := base + "-" + itoa(s.used[base])
		if _, ok := s.used[cand]; !ok {
			s.used[cand] = 0
			return cand
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
