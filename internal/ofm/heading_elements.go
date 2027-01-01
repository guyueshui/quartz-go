package ofm

import (
	stdhtml "html"
	"strings"
)

// HeadingElements returns the headings present in a rendered HTML fragment in
// document order, with the ids and visible text the browser sees. Pages that
// assemble several rendered fragments (Canvas nodes) use it to build a heading
// index that matches the final DOM, including de-duplicated ids.
//
// It walks the markup at the tag level rather than with a full HTML parser:
// comments, declarations, CDATA and the bodies of raw-text elements are skipped
// (so a literal "<h2>" inside a <script> is not mistaken for a heading), while
// the text of a heading is collected verbatim and unescaped at the end.
func HeadingElements(html string) []Heading {
	var out []Heading
	// State of the heading currently open; a heading cannot nest, so a single
	// open tag is enough to track. Once we see a heading start tag the walker
	// collects text until the matching closing tag (or end of input).
	var h headingState
	i := 0
	for i < len(html) {
		if html[i] != '<' {
			j := strings.IndexByte(html[i:], '<')
			if j < 0 {
				j = len(html) - i
			}
			if h.open {
				h.text.WriteString(html[i : i+j])
			}
			i += j
			continue
		}
		rest := html[i:]
		switch {
		case strings.HasPrefix(rest, "<!--"):
			i = nextMarkupEnd(html, i, "<!--", "-->")
		case strings.HasPrefix(rest, "<![CDATA["):
			i = nextMarkupEnd(html, i, "<![CDATA[", "]]>")
		case strings.HasPrefix(rest, "<!") || strings.HasPrefix(rest, "<?"):
			i = nextMarkupEnd(html, i, rest[:2], ">")
		case strings.HasPrefix(rest, "</"):
			next, name := scanEndTag(html, i)
			i = next
			if h.open && name == h.tag {
				out = append(out, h.finish())
			}
		default:
			end, tag, attrs, selfClose, ok := scanStartTag(html, i)
			if !ok {
				if h.open {
					h.text.WriteByte('<')
				}
				i++
				continue
			}
			if !h.open {
				name := strings.ToLower(tag)
				if level := headingLevel(name, selfClose); level > 0 {
					h.start(name, level, idAttrValue(attrs))
				}
			}
			if isRawTextTag(tag) && !selfClose {
				if k := indexRawTextEnd(html[end:], tag); k >= 0 {
					i = end + k
				} else {
					i = len(html)
				}
				continue
			}
			i = end
		}
	}
	if h.open {
		out = append(out, h.finish())
	}
	return out
}

// headingState tracks the heading whose text is being collected.
type headingState struct {
	open  bool
	tag   string
	level int
	id    string
	text  strings.Builder
}

func (h *headingState) start(tag string, level int, id string) {
	h.open = true
	h.tag = tag
	h.level = level
	h.id = id
	h.text.Reset()
}

// finish returns the collected heading and resets the state for the next one.
// The visible text is HTML-unescaped because the browser shows the decoded
// characters, not the entity syntax.
func (h *headingState) finish() Heading {
	out := Heading{Level: h.level, Text: strings.TrimSpace(stdhtml.UnescapeString(h.text.String())), ID: h.id}
	h.open = false
	h.tag = ""
	h.level = 0
	h.id = ""
	h.text.Reset()
	return out
}

// headingLevel returns 1..6 when tag is an h1..h6 start tag, else 0. A
// self-closing heading tag never opens a heading.
func headingLevel(name string, selfClose bool) int {
	if selfClose || len(name) != 2 || name[0] != 'h' || name[1] < '1' || name[1] > '6' {
		return 0
	}
	return int(name[1] - '0')
}

// idAttrValue returns the decoded value of the first id attribute in attrs.
func idAttrValue(attrs []scannedHTMLAttr) string {
	for _, a := range attrs {
		if strings.EqualFold(a.name, "id") {
			return stdhtml.UnescapeString(a.value)
		}
	}
	return ""
}

// nextMarkupEnd returns the offset just past the terminator of the non-tag
// markup construct (comment, CDATA section, declaration or processing
// instruction) that starts at html[i] with opener and ends with closer. It
// returns len(html) when the terminator is missing.
func nextMarkupEnd(html string, i int, opener, closer string) int {
	rest := html[i+len(opener):]
	if k := strings.Index(rest, closer); k >= 0 {
		return i + len(opener) + k + len(closer)
	}
	return len(html)
}

// scanEndTag consumes one closing tag at html[i] == '<' and returns the offset
// just past its '>' (or len(html)) and the lower-cased element name.
func scanEndTag(html string, i int) (next int, name string) {
	j := i + 2
	for j < len(html) && isHTMLSpace(html[j]) {
		j++
	}
	ns := j
	for j < len(html) && (isASCIILetter(html[j]) || isASCIIDigit(html[j])) {
		j++
	}
	name = strings.ToLower(html[ns:j])
	if k := strings.IndexByte(html[j:], '>'); k >= 0 {
		return j + k + 1, name
	}
	return len(html), name
}
