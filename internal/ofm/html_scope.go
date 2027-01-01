package ofm

import "strings"

// This file models the element scope of the id de-duplication pass: which
// elements are open at a point in the document according to the HTML parsing
// rules, so a reference (`href="#id"`, IDREF list, …) can be attributed to the
// nearest enclosing renamed element instead of an unrelated one.

// scopeStack is the stack of open elements of the de-duplication pass. It is a
// slice of indices into dedupeScan.elems; an element that a browser would
// close implicitly by the start tag of a following element is popped, so the
// scope used to attribute references matches the DOM the browser builds for
// markup such as `<p>a<p>b` or `<li>a<li>b`.
type openStack []int

// implicitlyClosed lists, for each tag, the open elements that an HTML parser
// closes implicitly when this tag starts.
var implicitlyClosed = map[string]map[string]bool{
	"p":        {"p": true},
	"li":       {"li": true},
	"dt":       {"dt": true, "dd": true},
	"dd":       {"dt": true, "dd": true},
	"option":   {"option": true, "optgroup": true},
	"optgroup": {"option": true, "optgroup": true},
	"td":       {"td": true, "th": true},
	"th":       {"td": true, "th": true},
	"tr":       {"tr": true, "td": true, "th": true},
	"thead":    {"tbody": true, "tfoot": true, "thead": true, "tr": true, "td": true, "th": true},
	"tbody":    {"tbody": true, "tfoot": true, "thead": true, "tr": true, "td": true, "th": true},
	"tfoot":    {"tbody": true, "tfoot": true, "thead": true, "tr": true, "td": true, "th": true},
}

// blockStartsCloseP lists start tags that implicitly close an open <p> per the
// HTML "in body" insertion mode: the paragraph-closing block elements plus the
// list items (<li>, <dd>, <dt>) and the remaining block-ish tags that close a
// <p> in button scope.
var blockStartsCloseP = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true, "center": true,
	"dd": true, "details": true, "dialog": true, "dir": true, "div": true, "dl": true,
	"dt": true, "fieldset": true, "figcaption": true, "figure": true, "footer": true,
	"form": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"header": true, "hgroup": true, "hr": true, "li": true, "listing": true, "main": true,
	"menu": true, "nav": true, "ol": true, "p": true, "plaintext": true, "pre": true,
	"section": true, "summary": true, "table": true, "ul": true, "xmp": true,
}

// openForStartTag records the start tag of the element at elems[idx]: it first
// closes the elements that the HTML parsing rules implicitly close at this
// point, then pushes idx unless the element is void. A void element such as
// <hr> still closes an open <p> but occupies no stack slot.
func (st openStack) openForStartTag(elems []dedupeElem, idx int, tag string) openStack {
	t := strings.ToLower(tag)
	if closes, ok := implicitlyClosed[t]; ok {
		st = st.popWhile(elems, func(open string) bool { return closes[open] })
	}
	if blockStartsCloseP[t] {
		st = st.popWhile(elems, func(open string) bool { return open == "p" })
	}
	if isVoidTag(t) {
		return st
	}
	return append(st, idx)
}

// closeTag pops everything down to and including the most recent open element
// with this name.
func (st openStack) closeTag(elems []dedupeElem, tag string) openStack {
	t := strings.ToLower(tag)
	for i := len(st) - 1; i >= 0; i-- {
		if elems[st[i]].tag == t {
			return st[:i]
		}
	}
	return st
}

// popWhile drops the innermost open elements while match reports true for
// their tag name.
func (st openStack) popWhile(elems []dedupeElem, match func(string) bool) openStack {
	for len(st) > 0 && match(elems[st[len(st)-1]].tag) {
		st = st[:len(st)-1]
	}
	return st
}

// isVoidTag reports whether the element never has a closing tag; it is pushed
// on no stack and its start tag must not be treated as open markup.
func isVoidTag(tag string) bool {
	switch strings.ToLower(tag) {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
}
