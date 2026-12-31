package ofm

import (
	stdhtml "html"
	"net/url"
	"strconv"
	"strings"
)

// This file keeps the HTML ids of transcluded note content unique inside the
// host page. Everything lives in package ofm (the site package depends on ofm,
// not the other way round) and works on rendered HTML, so ids produced by
// goldmark extensions (footnotes), by our own renderers (headings, block
// paragraphs) and by raw HTML inside the note are handled the same way.

// htmlAttrFunc may return a replacement value for one HTML attribute.
type htmlAttrFunc func(tag, attr, value string) (string, bool)

// htmlTagHook is called for start and end tags. A start hook runs before the
// tag's attributes are visited; a self-closing start tag is followed by an end
// hook for the same tag once its '>' has been copied.
type htmlTagHook func(tag string)

// rewriteHTMLAttrs rewrites attribute values in start tags of s and copies
// everything else through unchanged. It understands comments, CDATA,
// declarations, processing instructions, closing tags and raw-text elements
// (script/style/textarea/title), so markup-like text inside <code> spans or
// <script> blocks is never mistaken for a tag.
func rewriteHTMLAttrs(s string, fn htmlAttrFunc) string {
	return rewriteHTMLAttrsEx(s, nil, nil, fn)
}

// rewriteHTMLAttrsEx is rewriteHTMLAttrs with an optional hook invoked once per
// start/end tag, so callers can associate attribute callbacks with an element
// scope.
func rewriteHTMLAttrsEx(s string, onStart, onEnd htmlTagHook, fn htmlAttrFunc) string {
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		if s[i] != '<' {
			j := strings.IndexByte(s[i:], '<')
			if j < 0 {
				b.WriteString(s[i:])
				break
			}
			b.WriteString(s[i : i+j])
			i += j
			continue
		}
		next, tag, rawText, selfClose, ok := rewriteHTMLTag(s, i, &b, onStart, onEnd, fn)
		if !ok {
			b.WriteByte('<')
			i++
			continue
		}
		i = next
		if selfClose && onEnd != nil && tag != "" {
			onEnd(tag)
		}
		if rawText && !selfClose {
			end := indexFold(s[i:], "</"+tag)
			if end < 0 {
				b.WriteString(s[i:])
				break
			}
			b.WriteString(s[i : i+end])
			i += end
		}
	}
	return b.String()
}

// rewriteHTMLTag handles one markup construct starting at s[i] == '<'. When it
// returns ok == false the caller emits '<' literally and advances by one byte.
func rewriteHTMLTag(s string, i int, b *strings.Builder, onStart, onEnd htmlTagHook, fn htmlAttrFunc) (next int, tag string, rawText, selfClose, ok bool) {
	rest := s[i:]
	switch {
	case strings.HasPrefix(rest, "<!--"):
		end := strings.Index(rest[4:], "-->")
		if end < 0 {
			b.WriteString(rest)
			return len(s), "", false, false, true
		}
		n := 4 + end + 3
		b.WriteString(rest[:n])
		return i + n, "", false, false, true
	case strings.HasPrefix(rest, "<![CDATA["):
		end := strings.Index(rest[9:], "]]>")
		if end < 0 {
			b.WriteString(rest)
			return len(s), "", false, false, true
		}
		n := 9 + end + 3
		b.WriteString(rest[:n])
		return i + n, "", false, false, true
	case strings.HasPrefix(rest, "<!") || strings.HasPrefix(rest, "<?"):
		end := strings.IndexByte(rest, '>')
		if end < 0 {
			b.WriteString(rest)
			return len(s), "", false, false, true
		}
		b.WriteString(rest[:end+1])
		return i + end + 1, "", false, false, true
	case strings.HasPrefix(rest, "</"):
		end := strings.IndexByte(rest, '>')
		if end < 0 {
			b.WriteString(rest)
			return len(s), "", false, false, true
		}
		if onEnd != nil {
			k := 2
			for k < end && isHTMLSpace(rest[k]) {
				k++
			}
			ns := k
			for k < end && !isHTMLSpace(rest[k]) && rest[k] != '/' && rest[k] != '>' {
				k++
			}
			if k > ns {
				onEnd(rest[ns:k])
			}
		}
		b.WriteString(rest[:end+1])
		return i + end + 1, "", false, false, true
	}
	if len(rest) < 2 || !isASCIILetter(rest[1]) {
		return 0, "", false, false, false
	}
	j := i + 1
	for j < len(s) && (isASCIILetter(s[j]) || isASCIIDigit(s[j]) || s[j] == '-' || s[j] == ':' || s[j] == '_') {
		j++
	}
	tag = s[i+1 : j]
	b.WriteString(s[i:j])
	if onStart != nil {
		onStart(tag)
	}

	for j < len(s) {
		ws := j
		for j < len(s) && isHTMLSpace(s[j]) {
			j++
		}
		b.WriteString(s[ws:j])
		if j >= len(s) {
			return j, tag, false, selfClose, true
		}
		switch s[j] {
		case '>':
			b.WriteByte('>')
			j++
			return j, tag, isRawTextTag(tag), selfClose, true
		case '/':
			b.WriteByte('/')
			j++
			selfClose = true
			continue
		case '<':
			// Malformed markup: stop before the next tag.
			return j, tag, false, selfClose, true
		}
		ns := j
		for j < len(s) && !isHTMLSpace(s[j]) && s[j] != '=' && s[j] != '>' && s[j] != '/' && s[j] != '<' {
			j++
		}
		if j == ns {
			// A stray character such as a quote: copy it and keep going.
			b.WriteByte(s[j])
			j++
			selfClose = false
			continue
		}
		name := s[ns:j]
		b.WriteString(name)
		selfClose = false

		ws2 := j
		for j < len(s) && isHTMLSpace(s[j]) {
			j++
		}
		if j >= len(s) || s[j] != '=' {
			b.WriteString(s[ws2:j])
			continue
		}
		b.WriteByte('=')
		j++
		ws3 := j
		for j < len(s) && isHTMLSpace(s[j]) {
			j++
		}
		b.WriteString(s[ws3:j])
		if j >= len(s) {
			return j, tag, false, selfClose, true
		}
		if s[j] == '"' || s[j] == '\'' {
			quote := s[j]
			b.WriteByte(quote)
			j++
			vs := j
			for j < len(s) && s[j] != quote {
				j++
			}
			val := s[vs:j]
			if nv, changed := fn(tag, name, val); changed {
				b.WriteString(nv)
			} else {
				b.WriteString(val)
			}
			if j < len(s) {
				b.WriteByte(quote)
				j++
			}
			continue
		}
		vs := j
		for j < len(s) && !isHTMLSpace(s[j]) && s[j] != '>' && s[j] != '<' {
			j++
		}
		val := s[vs:j]
		if nv, changed := fn(tag, name, val); changed {
			b.WriteString(nv)
		} else {
			b.WriteString(val)
		}
	}
	return j, tag, false, selfClose, true
}

func isASCIILetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isASCIIDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func isHTMLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

func isRawTextTag(tag string) bool {
	switch strings.ToLower(tag) {
	case "script", "style", "textarea", "title":
		return true
	}
	return false
}

// indexFold returns the byte index of sub in s using ASCII case folding.
func indexFold(s, sub string) int {
	n := len(sub)
	if n == 0 {
		return 0
	}
	for i := 0; i+n <= len(s); i++ {
		if s[i] != sub[0] && lowerASCII(s[i]) != lowerASCII(sub[0]) {
			continue
		}
		if strings.EqualFold(s[i:i+n], sub) {
			return i
		}
	}
	return -1
}

func lowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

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

// mapURLRefs rewrites every url(#id) reference in val with fn.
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
		if strings.HasPrefix(ref, "#") && len(ref) > 1 {
			if nv := fn(ref[1:]); nv != ref[1:] {
				b.WriteByte('#')
				b.WriteString(nv)
				changed = true
			} else {
				b.WriteString(ref)
			}
		} else {
			b.WriteString(ref)
		}
		if k < len(val) && quote != 0 && val[k] == quote {
			b.WriteByte(quote)
			k++
		}
		b.WriteString(val[k:min(k+1, len(val))])
		i = min(k+1, len(val))
	}
	if !changed {
		return val, false
	}
	return b.String(), true
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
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
// it: HTML entities first, then percent-encoding.
func decodeFragment(frag string) string {
	s := stdhtml.UnescapeString(frag)
	if dec, err := url.PathUnescape(s); err == nil {
		s = dec
	}
	return s
}

// prefixFragmentIDs namespaces every id in one transcluded fragment and every
// reference that points into it: same-document fragment links (href="#...") and
// IDREF lists (aria-labelledby/describedby/controls/owns, for, headers, ...).
// Attributes such as data-slug, data-url and class are left untouched.
func prefixFragmentIDs(html, prefix string) string {
	if prefix == "" {
		return html
	}
	return rewriteHTMLAttrs(html, func(_, attr, val string) (string, bool) {
		if val == "" {
			return "", false
		}
		switch strings.ToLower(attr) {
		case "id":
			return prefix + val, true
		case "href", "xlink:href":
			if len(val) > 1 && val[0] == '#' {
				return val[:len(val)-len(val[1:])] + prefix + val[1:], true
			}
		default:
			if isIDREFAttr(attr) {
				return mapIDREFTokens(val, func(tok string) string { return prefix + tok })
			}
			if urlRefAttrs[strings.ToLower(attr)] {
				return mapURLRefs(val, func(id string) string {
					if id == "" {
						return id
					}
					return prefix + id
				})
			}
		}
		return "", false
	})
}

// dedupeElem is one start tag the de-duplication pass visits, in document
// order. A self-closing start tag still occupies one entry.
type dedupeElem struct {
	tag     string
	idAttr  string // raw value of the element's first id attribute ("" = none)
	final   string // raw replacement id (equal to idAttr unless renamed)
	oldKey  string // decoded original id
	renamed bool
}

func isVoidTag(tag string) bool {
	switch strings.ToLower(tag) {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
}

// implicitlyClosed lists, for each tag, the open elements that an HTML parser
// closes implicitly when this tag starts. This keeps the dedupe scope stack in
// line with what a browser builds for markup such as `<p>a<p>b` or `<li>a<li>b`.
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

// blockStartsCloseP lists start tags that implicitly close an open <p>.
var blockStartsCloseP = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true, "details": true,
	"div": true, "dl": true, "fieldset": true, "figcaption": true, "figure": true,
	"footer": true, "form": true, "h1": true, "h2": true, "h3": true, "h4": true,
	"h5": true, "h6": true, "header": true, "hgroup": true, "hr": true, "main": true,
	"menu": true, "nav": true, "ol": true, "p": true, "pre": true, "section": true,
	"table": true, "ul": true,
}

// pushOpen pushes idx for tag after closing elements that the HTML parsing
// rules would have closed implicitly. A void element closes an open <p> (e.g.
// <hr>) but occupies no stack slot.
func pushOpen(stack []int, elems []dedupeElem, idx int, tag string) []int {
	t := strings.ToLower(tag)
	popWhile := func(match map[string]bool) {
		for len(stack) > 0 && match[elems[stack[len(stack)-1]].tag] {
			stack = stack[:len(stack)-1]
		}
	}
	if closes, ok := implicitlyClosed[t]; ok {
		popWhile(closes)
	}
	if blockStartsCloseP[t] {
		popWhile(map[string]bool{"p": true})
	}
	if isVoidTag(t) {
		return stack
	}
	return append(stack, idx)
}

func popOpen(stack []int, elems []dedupeElem, tag string) []int {
	t := strings.ToLower(tag)
	for i := len(stack) - 1; i >= 0; i-- {
		if elems[stack[i]].tag == t {
			return stack[:i]
		}
	}
	return stack
}

// dedupeScan is the result of the first pass over one HTML fragment.
type dedupeScan struct {
	elems []dedupeElem
	// foreign maps an id that was already used by an earlier fragment (a shared
	// render session) to the id this fragment's first renamed occurrence got.
	// References inside this fragment follow the renamed element instead of the
	// earlier fragment's element.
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
	var stack []int
	cur := -1
	rewriteHTMLAttrsEx(html,
		func(tag string) {
			t := strings.ToLower(tag)
			scan.elems = append(scan.elems, dedupeElem{tag: t})
			cur = len(scan.elems) - 1
			stack = pushOpen(stack, scan.elems, cur, t)
		},
		func(tag string) { stack = popOpen(stack, scan.elems, tag) },
		func(_, attr, val string) (string, bool) {
			if cur < 0 || val == "" || !strings.EqualFold(attr, "id") {
				return "", false
			}
			el := &scan.elems[cur]
			if el.idAttr != "" {
				// A browser only honours the first id attribute of an element.
				return "", false
			}
			el.idAttr = val
			el.final = val
			el.oldKey = stdhtml.UnescapeString(val)
			if _, ok := seen[el.oldKey]; !ok {
				seen[el.oldKey] = struct{}{}
				return "", false
			}
			for n := 2; ; n++ {
				cand := val + "-" + strconv.Itoa(n)
				candKey := stdhtml.UnescapeString(cand)
				if _, ok := seen[candKey]; ok {
					continue
				}
				seen[candKey] = struct{}{}
				el.final = cand
				el.renamed = true
				if _, ok := prior[el.oldKey]; ok {
					if _, has := scan.foreign[el.oldKey]; !has {
						scan.foreign[el.oldKey] = cand
					}
				}
				return "", false
			}
		})
	return scan
}

// scopedRename returns the id a reference to key should resolve to: the id of
// the innermost renamed element enclosing the reference, else the renamed
// element of this fragment when the original id belonged to an earlier
// fragment. References that cannot be attributed stay untouched.
func scopedRename(scan dedupeScan, stack []int, key string) (string, bool) {
	for i := len(stack) - 1; i >= 0; i-- {
		idx := stack[i]
		if idx < 0 || idx >= len(scan.elems) {
			continue
		}
		el := scan.elems[idx]
		if el.renamed && el.oldKey == key {
			return el.final, true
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
	var stack []int
	cur := -1
	return rewriteHTMLAttrsEx(html,
		func(tag string) {
			cur++
			stack = pushOpen(stack, scan.elems, cur, strings.ToLower(tag))
		},
		func(tag string) { stack = popOpen(stack, scan.elems, tag) },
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
				return "", false
			case strings.EqualFold(attr, "href"):
				if len(val) < 2 || val[0] != '#' {
					return "", false
				}
				if nf, ok := scopedRename(scan, stack, stdhtml.UnescapeString(decodeFragment(val[1:]))); ok {
					return "#" + stdhtml.EscapeString(nf), true
				}
				return "", false
			case urlRefAttrs[strings.ToLower(attr)]:
				return mapURLRefs(val, func(id string) string {
					if nf, ok := scopedRename(scan, stack, stdhtml.UnescapeString(id)); ok {
						return nf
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
				return "", false
			}
			return "", false
		})
}

type scannedHTMLAttr struct{ name, value string }

// scanStartTag parses the start tag at s[i] the same way rewriteHTMLTag does,
// returning its attributes and end offset. ok is false for non-tags.
func scanStartTag(s string, i int) (end int, tag string, attrs []scannedHTMLAttr, selfClose, ok bool) {
	if i+1 >= len(s) || s[i] != '<' || !isASCIILetter(s[i+1]) {
		return 0, "", nil, false, false
	}
	j := i + 1
	for j < len(s) && (isASCIILetter(s[j]) || isASCIIDigit(s[j]) || s[j] == '-' || s[j] == ':' || s[j] == '_') {
		j++
	}
	tag = s[i+1 : j]
	for j < len(s) {
		for j < len(s) && isHTMLSpace(s[j]) {
			j++
		}
		if j >= len(s) {
			break
		}
		switch s[j] {
		case '>':
			return j + 1, tag, attrs, selfClose, true
		case '/':
			selfClose = true
			j++
			continue
		case '<':
			return j, tag, attrs, selfClose, false
		}
		ns := j
		for j < len(s) && !isHTMLSpace(s[j]) && s[j] != '=' && s[j] != '>' && s[j] != '/' && s[j] != '<' {
			j++
		}
		if j == ns {
			j++
			selfClose = false
			continue
		}
		name := s[ns:j]
		selfClose = false
		for j < len(s) && isHTMLSpace(s[j]) {
			j++
		}
		if j >= len(s) || s[j] != '=' {
			attrs = append(attrs, scannedHTMLAttr{name: name})
			continue
		}
		j++
		for j < len(s) && isHTMLSpace(s[j]) {
			j++
		}
		if j < len(s) && (s[j] == '"' || s[j] == '\'') {
			q := s[j]
			j++
			vs := j
			for j < len(s) && s[j] != q {
				j++
			}
			attrs = append(attrs, scannedHTMLAttr{name: name, value: s[vs:j]})
			if j < len(s) {
				j++
			}
			continue
		}
		vs := j
		for j < len(s) && !isHTMLSpace(s[j]) && s[j] != '>' && s[j] != '<' {
			j++
		}
		attrs = append(attrs, scannedHTMLAttr{name: name, value: s[vs:j]})
	}
	return j, tag, attrs, selfClose, true
}

// HeadingElements returns the headings present in a rendered HTML fragment in
// document order, with the ids and visible text the browser sees. Pages that
// assemble several rendered fragments (Canvas nodes) use it to build a heading
// index that matches the final DOM, including de-duplicated ids.
func HeadingElements(html string) []Heading {
	var out []Heading
	i := 0
	openTag := ""
	openLevel := 0
	id := ""
	var text strings.Builder
	inHeading := false
	finish := func() {
		out = append(out, Heading{Level: openLevel, Text: strings.TrimSpace(stdhtml.UnescapeString(text.String())), ID: id})
		inHeading = false
		text.Reset()
	}
	for i < len(html) {
		if html[i] != '<' {
			j := strings.IndexByte(html[i:], '<')
			if j < 0 {
				j = len(html) - i
			}
			if inHeading {
				text.WriteString(html[i : i+j])
			}
			i += j
			continue
		}
		rest := html[i:]
		switch {
		case strings.HasPrefix(rest, "<!--"):
			if k := strings.Index(rest[4:], "-->"); k >= 0 {
				i += 4 + k + 3
			} else {
				i = len(html)
			}
			continue
		case strings.HasPrefix(rest, "<![CDATA["):
			if k := strings.Index(rest[9:], "]]>"); k >= 0 {
				i += 9 + k + 3
			} else {
				i = len(html)
			}
			continue
		case strings.HasPrefix(rest, "<!") || strings.HasPrefix(rest, "<?"):
			if k := strings.IndexByte(rest, '>'); k >= 0 {
				i += k + 1
			} else {
				i = len(html)
			}
			continue
		case strings.HasPrefix(rest, "</"):
			j := i + 2
			for j < len(html) && isHTMLSpace(html[j]) {
				j++
			}
			ns := j
			for j < len(html) && (isASCIILetter(html[j]) || isASCIIDigit(html[j])) {
				j++
			}
			name := strings.ToLower(html[ns:j])
			if k := strings.IndexByte(html[j:], '>'); k >= 0 {
				i = j + k + 1
			} else {
				i = len(html)
			}
			if inHeading && name == openTag {
				finish()
			}
			continue
		}
		end, tag, attrs, selfClose, ok := scanStartTag(html, i)
		if !ok {
			if inHeading {
				text.WriteByte('<')
			}
			i++
			continue
		}
		name := strings.ToLower(tag)
		if !inHeading && !selfClose && len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6' {
			inHeading = true
			openTag = name
			openLevel = int(name[1] - '0')
			id = ""
			text.Reset()
			for _, a := range attrs {
				if strings.EqualFold(a.name, "id") {
					id = stdhtml.UnescapeString(a.value)
					break
				}
			}
		}
		if isRawTextTag(tag) && !selfClose {
			if k := indexFold(html[end:], "</"+tag); k >= 0 {
				i = end + k
			} else {
				i = len(html)
			}
			continue
		}
		i = end
	}
	if inHeading {
		finish()
	}
	return out
}
