package ofm

import (
	stdhtml "html"
	"net/url"
	"strings"
)

// This file holds the reference predicates and the value-level rewriters used
// by the id passes in html_ids.go: which attributes refer to another element by
// id, and how to rewrite a same-document fragment, an IDREF list or a CSS
// url(#id) reference without disturbing the rest of the attribute value.

// ---- attribute predicates -------------------------------------------------

// idrefAttrs are attributes whose value is a whitespace-separated list of IDs
// referencing other elements in the same document.
var idrefAttrs = map[string]bool{
	"aria-labelledby":       true,
	"aria-describedby":      true,
	"aria-controls":         true,
	"aria-owns":             true,
	"aria-activedescendant": true,
	"aria-details":          true,
	"aria-errormessage":     true,
	"aria-flowto":           true,
	"for":                   true,
	"headers":               true,
	"list":                  true,
	"form":                  true,
	"itemref":               true,
}

func isIDREFAttr(name string) bool {
	return idrefAttrs[strings.ToLower(name)]
}

// urlRefAttrs are presentation attributes whose values may contain CSS
// url(#id) references into SVG defs.
var urlRefAttrs = map[string]bool{
	"fill": true, "stroke": true, "filter": true, "mask": true,
	"clip-path": true, "marker-start": true, "marker-mid": true,
	"marker-end": true, "cursor": true, "style": true,
}

func isURLRefAttr(name string) bool {
	return urlRefAttrs[strings.ToLower(name)]
}

func isHrefAttr(name string) bool {
	return strings.EqualFold(name, "href") || strings.EqualFold(name, "xlink:href")
}

// ---- reference value rewriting -------------------------------------------

// mapURLRefs rewrites every url(#id) reference in val with fn. The url(...)
// syntax is matched case-insensitively and CSS whitespace may surround the
// reference (url( #id ), url("#id"), ...); the whitespace is copied through
// unchanged. Text outside url(...) and references that are not "#id" are
// preserved verbatim.
func mapURLRefs(val string, fn func(string) string) (string, bool) {
	var b strings.Builder
	changed := false
	i := 0
	for {
		j := indexFold(val[i:], "url(")
		if j < 0 {
			b.WriteString(val[i:])
			break
		}
		start := i + j + 4
		b.WriteString(val[i:start])
		k := start
		for k < len(val) && isHTMLSpace(val[k]) {
			k++
		}
		b.WriteString(val[start:k])
		quote := byte(0)
		if k < len(val) && (val[k] == '"' || val[k] == '\'') {
			quote = val[k]
			b.WriteByte(quote)
			k++
		}
		ps := k
		for k < len(val) && val[k] != ')' && (quote == 0 || val[k] != quote) {
			k++
		}
		ref := val[ps:k]
		// CSS allows whitespace between the parentheses and the URL, so the
		// reference is trimmed for the "#id" test while the original
		// whitespace bytes are preserved in the output.
		lead := 0
		for lead < len(ref) && isHTMLSpace(ref[lead]) {
			lead++
		}
		trail := len(ref)
		for trail > lead && isHTMLSpace(ref[trail-1]) {
			trail--
		}
		core := ref[lead:trail]
		b.WriteString(ref[:lead])
		if strings.HasPrefix(core, "#") && len(core) > 1 {
			if nv := fn(core[1:]); nv != core[1:] {
				b.WriteByte('#')
				b.WriteString(nv)
				changed = true
			} else {
				b.WriteString(core)
			}
		} else {
			b.WriteString(core)
		}
		b.WriteString(ref[trail:])
		if k < len(val) && quote != 0 && val[k] == quote {
			b.WriteByte(quote)
			k++
		}
		// Copy the ')' (or whatever terminator we stopped at). The copy is
		// bounded so end-of-input does not index past the string.
		end := k + 1
		if end > len(val) {
			end = len(val)
		}
		b.WriteString(val[k:end])
		i = end
	}
	if !changed {
		return val, false
	}
	return b.String(), true
}

// mapIDREFTokens transforms every non-empty token of a whitespace-separated
// IDREF list, preserving the original separators. It reports whether any token
// changed.
func mapIDREFTokens(val string, fn func(string) string) (string, bool) {
	var b strings.Builder
	changed := false
	i := 0
	for i < len(val) {
		if isHTMLSpace(val[i]) {
			b.WriteByte(val[i])
			i++
			continue
		}
		j := i
		for j < len(val) && !isHTMLSpace(val[j]) {
			j++
		}
		tok := val[i:j]
		if nt := fn(tok); nt != tok {
			b.WriteString(nt)
			changed = true
		} else {
			b.WriteString(tok)
		}
		i = j
	}
	if !changed {
		return val, false
	}
	return b.String(), true
}

// decodeFragment decodes a same-document fragment the way a browser resolves
// it: HTML entities first, then percent-encoding. This is why dedupe treats
// id="a&amp;b" and id="a&b" (and href="#a%20b" vs id="a b") as the same id.
func decodeFragment(frag string) string {
	s := stdhtml.UnescapeString(frag)
	if dec, err := url.PathUnescape(s); err == nil {
		s = dec
	}
	return s
}
