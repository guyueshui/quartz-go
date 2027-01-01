package ofm

import "strings"

// This file is a small, tolerant scanner for the HTML produced by goldmark and
// by raw HTML inside notes. It never tries to be a spec-compliant parser: it
// only needs to find start tags and their attribute values without mistaking
// comments, declarations or raw-text element bodies for markup. Every byte of
// the input that is not rewritten is copied back verbatim, so markup survives
// a pass through these functions unchanged.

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
			end := indexRawTextEnd(s[i:], tag)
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
// A well-formed tag is copied through attribute by attribute, asking fn for a
// replacement value and falling back to the original value.
func rewriteHTMLTag(s string, i int, b *strings.Builder, onStart, onEnd htmlTagHook, fn htmlAttrFunc) (next int, tag string, rawText, selfClose, ok bool) {
	rest := s[i:]
	switch {
	case strings.HasPrefix(rest, "<!--"):
		return copyMarkup(s, i, b, len("<!--"), "-->"), "", false, false, true
	case strings.HasPrefix(rest, "<![CDATA["):
		return copyMarkup(s, i, b, len("<![CDATA["), "]]>"), "", false, false, true
	case strings.HasPrefix(rest, "<!") || strings.HasPrefix(rest, "<?"):
		return copyMarkup(s, i, b, 2, ">"), "", false, false, true
	case strings.HasPrefix(rest, "</"):
		end := strings.IndexByte(rest, '>')
		if end < 0 {
			b.WriteString(rest)
			return len(s), "", false, false, true
		}
		if onEnd != nil {
			if name := closingTagName(rest[:end+1]); name != "" {
				onEnd(name)
			}
		}
		b.WriteString(rest[:end+1])
		return i + end + 1, "", false, false, true
	}
	if len(rest) < 2 || !isASCIILetter(rest[1]) {
		return 0, "", false, false, false
	}
	j := scanTagNameEnd(s, i+1)
	tag = s[i+1 : j]
	b.WriteString(s[i:j])
	if onStart != nil {
		onStart(tag)
	}

	for j < len(s) {
		ws := j
		j = skipHTMLSpace(s, j)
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
		j = scanAttrNameEnd(s, j)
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
		j = skipHTMLSpace(s, j)
		if j >= len(s) || s[j] != '=' {
			b.WriteString(s[ws2:j])
			continue
		}
		b.WriteByte('=')
		j++
		ws3 := j
		j = skipHTMLSpace(s, j)
		b.WriteString(s[ws3:j])
		if j >= len(s) {
			return j, tag, false, selfClose, true
		}
		if s[j] == '"' || s[j] == '\'' {
			quote := s[j]
			b.WriteByte(quote)
			end := attrQuoteEnd(s, j)
			writeAttrValue(b, fn, tag, name, s[j+1:end])
			j = end
			if j < len(s) {
				b.WriteByte(quote)
				j++
			}
			continue
		}
		vs := j
		j = scanUnquotedAttrEnd(s, j)
		writeAttrValue(b, fn, tag, name, s[vs:j])
	}
	return j, tag, false, selfClose, true
}

// copyMarkup copies the non-start-tag markup construct at s[i] (comment, CDATA
// section, declaration or processing instruction) through its terminator and
// returns the next offset. openerLen is the length of its opening delimiter and
// closer its terminator. An unterminated construct is copied to the end of s.
func copyMarkup(s string, i int, b *strings.Builder, openerLen int, closer string) int {
	rest := s[i:]
	if k := strings.Index(rest[openerLen:], closer); k >= 0 {
		n := openerLen + k + len(closer)
		b.WriteString(rest[:n])
		return i + n
	}
	b.WriteString(rest)
	return len(s)
}

// closingTagName returns the element name of the closing tag text (starting at
// "</" and ending at ">"), skipping whitespace after "</". It returns "" when
// the tag has no name bytes.
func closingTagName(tag string) string {
	k := 2
	for k < len(tag)-1 && isHTMLSpace(tag[k]) {
		k++
	}
	ns := k
	for k < len(tag)-1 && !isHTMLSpace(tag[k]) && tag[k] != '/' && tag[k] != '>' {
		k++
	}
	return tag[ns:k]
}

// writeAttrValue asks fn for a replacement attribute value and copies either
// the replacement or the original into b.
func writeAttrValue(b *strings.Builder, fn htmlAttrFunc, tag, name, val string) {
	if nv, changed := fn(tag, name, val); changed {
		b.WriteString(nv)
		return
	}
	b.WriteString(val)
}

// scannedHTMLAttr is one attribute as written in a start tag. value carries the
// raw (still escaped) value without its quotes; an attribute written without a
// value has an empty value.
type scannedHTMLAttr struct{ name, value string }

// scanStartTag parses the start tag at s[i] the same way rewriteHTMLTag does,
// returning its attributes and end offset. ok is false for non-tags and for a
// start tag aborted by a nested '<' (the malformed-markup case).
func scanStartTag(s string, i int) (end int, tag string, attrs []scannedHTMLAttr, selfClose, ok bool) {
	if i+1 >= len(s) || s[i] != '<' || !isASCIILetter(s[i+1]) {
		return 0, "", nil, false, false
	}
	j := scanTagNameEnd(s, i+1)
	tag = s[i+1 : j]
	for j < len(s) {
		j = skipHTMLSpace(s, j)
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
		j = scanAttrNameEnd(s, j)
		if j == ns {
			j++
			selfClose = false
			continue
		}
		name := s[ns:j]
		selfClose = false
		j = skipHTMLSpace(s, j)
		if j >= len(s) || s[j] != '=' {
			attrs = append(attrs, scannedHTMLAttr{name: name})
			continue
		}
		j++
		j = skipHTMLSpace(s, j)
		if j < len(s) && (s[j] == '"' || s[j] == '\'') {
			end := attrQuoteEnd(s, j)
			attrs = append(attrs, scannedHTMLAttr{name: name, value: s[j+1 : end]})
			j = end
			if j < len(s) {
				j++
			}
			continue
		}
		vs := j
		j = scanUnquotedAttrEnd(s, j)
		attrs = append(attrs, scannedHTMLAttr{name: name, value: s[vs:j]})
	}
	return j, tag, attrs, selfClose, true
}

// scanTagNameEnd returns the index just past the element name that starts at
// s[i]. Names are ASCII letters followed by letters, digits, '-', ':' or '_'.
func scanTagNameEnd(s string, i int) int {
	for i < len(s) && (isASCIILetter(s[i]) || isASCIIDigit(s[i]) || s[i] == '-' || s[i] == ':' || s[i] == '_') {
		i++
	}
	return i
}

// skipHTMLSpace returns the first index at or after i that is not HTML space.
func skipHTMLSpace(s string, i int) int {
	for i < len(s) && isHTMLSpace(s[i]) {
		i++
	}
	return i
}

// scanAttrNameEnd returns the index just past the attribute name at s[i].
func scanAttrNameEnd(s string, i int) int {
	for i < len(s) && !isHTMLSpace(s[i]) && s[i] != '=' && s[i] != '>' && s[i] != '/' && s[i] != '<' {
		i++
	}
	return i
}

// attrQuoteEnd returns the index of the closing quote of the quoted attribute
// value whose opening quote is at s[quote], or len(s) when unterminated. The
// opening quote itself is skipped.
func attrQuoteEnd(s string, quote int) int {
	q := s[quote]
	j := quote + 1
	for j < len(s) && s[j] != q {
		j++
	}
	return j
}

// scanUnquotedAttrEnd returns the index just past the unquoted attribute value
// starting at s[i].
func scanUnquotedAttrEnd(s string, i int) int {
	for i < len(s) && !isHTMLSpace(s[i]) && s[i] != '>' && s[i] != '<' {
		i++
	}
	return i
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

// isRawTextTag reports whether the content of the element is text rather than
// markup, so a scanner must not look for tags inside it until the closing tag.
func isRawTextTag(tag string) bool {
	switch strings.ToLower(tag) {
	case "script", "style", "textarea", "title":
		return true
	}
	return false
}

// indexFold returns the byte index of the first case-insensitive occurrence of
// sub in s. It fast-paths on the first byte with ASCII folding and then defers
// to strings.EqualFold for the full comparison (so non-ASCII case pairs still
// match).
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

// indexRawTextEnd returns the byte index of the closing tag `</tag` of a
// raw-text element in s, using ASCII case folding. The name must end at a
// delimiter (whitespace, '/' or '>') so `</scriptx>` is not mistaken for the
// end of a <script> element and the remaining markup is not skipped.
func indexRawTextEnd(s, tag string) int {
	needle := "</" + tag
	for off := 0; ; {
		j := indexFold(s[off:], needle)
		if j < 0 {
			return -1
		}
		end := off + j + len(needle)
		if end >= len(s) || isHTMLSpace(s[end]) || s[end] == '/' || s[end] == '>' {
			return off + j
		}
		off = off + j + 1
	}
}

func lowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}
