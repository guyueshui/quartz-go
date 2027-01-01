package ofm

import (
	stdhtml "html"
	"strconv"
	"strings"
)

// This file keeps the HTML ids of transcluded note content unique inside the
// host page. Everything lives in package ofm (the site package depends on ofm,
// not the other way round) and works on rendered HTML, so ids produced by
// goldmark extensions (footnotes), by our own renderers (headings, block
// paragraphs) and by raw HTML inside the note are handled the same way.
//
// Two operations use the attribute scanner in html_scan.go:
//
//   - prefixFragmentIDs namespaces one fragment (and its internal references)
//     under a prefix derived from the enclosing transclusion;
//   - dedupeHTMLIDsSeen renames ids that are already taken by an earlier
//     fragment of the same page and points references inside the renamed
//     element's subtree at the new id.
//
// Both passes only touch values that actually change; every other byte of the
// input, including attribute quoting and spacing, is copied through verbatim.

// ---- prefixing ------------------------------------------------------------

// prefixFragmentIDs namespaces every id in one transcluded fragment and every
// reference that points into it: same-document fragment links (href="#...") and
// IDREF lists (aria-labelledby/describedby/controls/owns, for, headers, ...).
// Attributes such as data-slug, data-url and class are left untouched.
//
// A reference is prefixed unconditionally, even when the target id is not in
// the fragment: raw HTML in a note may reference ids outside the fragment and
// the caller only needs the namespace to be consistent.
func prefixFragmentIDs(html, prefix string) string {
	if prefix == "" {
		return html
	}
	return rewriteHTMLAttrs(html, func(_, attr, val string) (string, bool) {
		if val == "" {
			return "", false
		}
		switch {
		case strings.EqualFold(attr, "id"):
			return prefix + val, true
		case isHrefAttr(attr):
			// Only a same-document fragment link points at an id; a bare "#"
			// (an empty fragment) and URLs are left out.
			if len(val) > 1 && val[0] == '#' {
				return "#" + prefix + val[1:], true
			}
		case isIDREFAttr(attr):
			return mapIDREFTokens(val, func(tok string) string { return prefix + tok })
		case isURLRefAttr(attr):
			return mapURLRefs(val, func(id string) string {
				if id == "" {
					return id
				}
				return prefix + id
			})
		}
		return "", false
	})
}

// ---- de-duplication -------------------------------------------------------

// dedupeElem is one start tag the de-duplication pass visits, in document
// order. A self-closing start tag still occupies one entry.
type dedupeElem struct {
	tag     string
	idAttr  string // raw value of the element's first id attribute
	hasID   bool   // the element carried an id attribute (even an empty one)
	final   string // raw id attribute value to emit (equal to idAttr unless renamed)
	finalID string // decoded id to resolve references to (equal to oldKey unless renamed)
	oldKey  string // decoded original id
	renamed bool
}

// dedupeScan is the result of the first pass over one HTML fragment: the
// elements it visited and the id each one ended up with.
type dedupeScan struct {
	elems []dedupeElem
	// foreign maps an id that was already used by an earlier fragment (a shared
	// render session) to the decoded id this fragment's first renamed occurrence
	// got. References inside this fragment follow the renamed element instead of
	// the earlier fragment's element.
	foreign map[string]string
}

// scanDedupeHTML assigns final ids to every element of html. ids present in
// seen (from earlier fragments of the same page) are treated as taken; every
// id assigned here is added to seen. Comparison is on decoded ids because a
// browser treats id="a&amp;b" and id="a&b" as the same id.
func scanDedupeHTML(html string, seen map[string]struct{}) dedupeScan {
	prior := make(map[string]struct{}, len(seen))
	for k := range seen {
		prior[k] = struct{}{}
	}
	scan := dedupeScan{foreign: map[string]string{}}
	var stack openStack
	cur := -1
	rewriteHTMLAttrsEx(html,
		func(tag string) {
			t := strings.ToLower(tag)
			scan.elems = append(scan.elems, dedupeElem{tag: t})
			cur = len(scan.elems) - 1
			stack = stack.openForStartTag(scan.elems, cur, t)
		},
		func(tag string) { stack = stack.closeTag(scan.elems, tag) },
		func(_, attr, val string) (string, bool) {
			if cur < 0 || !strings.EqualFold(attr, "id") {
				return "", false
			}
			el := &scan.elems[cur]
			if el.hasID {
				// A browser only honours the first id attribute of an element,
				// even when its value is empty.
				return "", false
			}
			el.hasID = true
			el.idAttr = val
			el.final = val
			if val == "" {
				return "", false
			}
			el.oldKey = stdhtml.UnescapeString(val)
			el.finalID = el.oldKey
			if _, ok := seen[el.oldKey]; !ok {
				seen[el.oldKey] = struct{}{}
				return "", false
			}
			cand := firstFreeID(val, seen)
			el.final = cand
			el.finalID = stdhtml.UnescapeString(cand)
			el.renamed = true
			if _, ok := prior[el.oldKey]; ok {
				if _, has := scan.foreign[el.oldKey]; !has {
					scan.foreign[el.oldKey] = el.finalID
				}
			}
			return "", false
		})
	return scan
}

// firstFreeID returns the first candidate val+"-2", val+"-3", ... whose decoded
// form is not in seen and records it there.
func firstFreeID(val string, seen map[string]struct{}) string {
	for n := 2; ; n++ {
		cand := val + "-" + strconv.Itoa(n)
		candKey := stdhtml.UnescapeString(cand)
		if _, ok := seen[candKey]; ok {
			continue
		}
		seen[candKey] = struct{}{}
		return cand
	}
}

// scopedRename returns the decoded id a reference to key should resolve to:
// the id of the innermost renamed element enclosing the reference, else the
// renamed element of this fragment when the original id belonged to an earlier
// fragment. key and the returned id are both decoded (HTML entities resolved,
// for href the percent-encoding too); callers re-encode for the attribute they
// are writing. References that cannot be attributed stay untouched.
func scopedRename(scan dedupeScan, stack openStack, key string) (string, bool) {
	for i := len(stack) - 1; i >= 0; i-- {
		idx := stack[i]
		if idx < 0 || idx >= len(scan.elems) {
			continue
		}
		el := scan.elems[idx]
		if el.renamed && el.oldKey == key {
			return el.finalID, true
		}
	}
	if final, ok := scan.foreign[key]; ok {
		return final, true
	}
	return "", false
}

// dedupeHTMLIDs appends -2, -3, ... to every id that has already appeared in
// the document and rewrites references that belong to the renamed element:
// fragment links and IDREF lists inside its subtree follow the new id.
// Ambiguous references outside it keep the original target (the element that
// still owns the unsuffixed id).
func dedupeHTMLIDs(html string) string {
	return dedupeHTMLIDsSeen(html, map[string]struct{}{})
}

// dedupeHTMLIDsSeen is dedupeHTMLIDs with a seen-id set shared across several
// fragments of one page. The ids assigned here are added to seen.
func dedupeHTMLIDsSeen(html string, seen map[string]struct{}) string {
	scan := scanDedupeHTML(html, seen)
	if len(scan.elems) == 0 {
		return html
	}
	// The second pass replays the same element walk as the scan, so the
	// index of a visited element in scan.elems gives us the element again.
	var stack openStack
	cur := -1
	return rewriteHTMLAttrsEx(html,
		func(tag string) {
			cur++
			stack = stack.openForStartTag(scan.elems, cur, strings.ToLower(tag))
		},
		func(tag string) { stack = stack.closeTag(scan.elems, tag) },
		func(_, attr, val string) (string, bool) {
			if cur < 0 || cur >= len(scan.elems) || val == "" {
				return "", false
			}
			el := scan.elems[cur]
			switch {
			case strings.EqualFold(attr, "id"):
				if el.renamed && val == el.idAttr {
					return el.final, true
				}
			case isHrefAttr(attr):
				return rewriteFragmentHref(scan, stack, val)
			case isURLRefAttr(attr):
				return mapURLRefs(val, func(id string) string {
					if nf, ok := scopedRename(scan, stack, stdhtml.UnescapeString(id)); ok {
						return stdhtml.EscapeString(nf)
					}
					return id
				})
			case isIDREFAttr(attr):
				if nv, changed := mapIDREFTokens(val, func(tok string) string {
					if nf, ok := scopedRename(scan, stack, stdhtml.UnescapeString(tok)); ok {
						return stdhtml.EscapeString(nf)
					}
					return tok
				}); changed {
					return nv, true
				}
			}
			return "", false
		})
}

// rewriteFragmentHref rewrites an href="#..." value to the renamed id of its
// target. The fragment is decoded exactly the way the browser resolves it
// (decodeFragment: HTML entities, then percent-encoding) so it compares equal
// to the decoded element id, and the resolved id is HTML-escaped once for the
// attribute; unresolved references are left alone so the surviving id stays the
// target.
func rewriteFragmentHref(scan dedupeScan, stack openStack, val string) (string, bool) {
	if len(val) < 2 || val[0] != '#' {
		return "", false
	}
	nf, ok := scopedRename(scan, stack, decodeFragment(val[1:]))
	if !ok {
		return "", false
	}
	return "#" + stdhtml.EscapeString(nf), true
}
