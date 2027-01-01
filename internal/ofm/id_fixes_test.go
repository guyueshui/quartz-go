package ofm

import (
	stdhtml "html"
	"strings"
	"testing"
)

// These tests pin the fixes for the id/reference rewriting bugs found during
// the ofm refactor review. Each one reproduces a case the pre-fix code got
// wrong: the generated reference no longer pointed at the renamed element.

// decodeAttrValue resolves an HTML attribute value the way the browser does
// after parsing (entities are decoded).
func decodeAttrValue(t *testing.T, htmlText, fragment string) string {
	t.Helper()
	attr := `href="` + fragment + `"`
	i := strings.Index(htmlText, attr)
	if i < 0 {
		t.Fatalf("attribute %s not found in %s", attr, htmlText)
	}
	val := htmlText[i+len(`href="`) : i+len(`href="`)+len(fragment)]
	return stdhtml.UnescapeString(val)
}

// A1: a renamed element whose id contains an entity must keep the id and the
// reference byte-identical once decoded; no double-escaping or double-decoding.
func TestDedupeRenamedEntityIDStaysConsistent(t *testing.T) {
	in := `<div id="a&amp;b">1</div><div id="a&amp;b"><a href="#a&amp;b">go</a></div>`
	got := dedupeHTMLIDs(in)
	if !strings.Contains(got, `<div id="a&amp;b-2">`) {
		t.Fatalf("duplicate id not renamed: %s", got)
	}
	if !strings.Contains(got, `<a href="#a&amp;b-2">go</a>`) {
		t.Fatalf("reference does not follow the renamed id once decoded: %s", got)
	}
	if strings.Contains(got, "&amp;amp;") {
		t.Fatalf("reference was escaped twice: %s", got)
	}
}

func TestDedupeIDREFEntityIDStaysConsistent(t *testing.T) {
	in := `<div id="a&amp;b">1</div><div id="a&amp;b"><button aria-labelledby="a&amp;b"></button></div>`
	got := dedupeHTMLIDs(in)
	if !strings.Contains(got, `<button aria-labelledby="a&amp;b-2"></button>`) {
		t.Fatalf("IDREF does not follow the renamed id: %s", got)
	}
}

func TestDedupePercentEncodedFragmentMatchesPlainID(t *testing.T) {
	in := `<div id="a b">1</div><div id="a b"><a href="#a%20b">go</a></div>`
	got := dedupeHTMLIDs(in)
	if !strings.Contains(got, `<a href="#a b-2">go</a>`) {
		t.Fatalf("percent-encoded fragment should resolve to the renamed decoded id: %s", got)
	}
}

// A2: xlink:href is a same-document reference in SVG and must follow the rename
// exactly like href.
func TestDedupeRewritesXlinkHref(t *testing.T) {
	in := `<svg id="g">a</svg><svg id="g"><use xlink:href="#g"></use></svg>`
	got := dedupeHTMLIDs(in)
	if !strings.Contains(got, `<use xlink:href="#g-2"></use>`) {
		t.Fatalf("xlink:href did not follow the renamed id: %s", got)
	}
}

// A3: CSS allows whitespace between url( and the fragment. The reference is
// still rewritten and the surrounding whitespace bytes are preserved.
func TestMapURLRefsTrimsCSSWhitespace(t *testing.T) {
	in := `fill:url( #a )`
	got, changed := mapURLRefs(in, func(id string) string { return "P-" + id })
	if !changed || got != `fill:url( #P-a )` {
		t.Fatalf("mapURLRefs(%q) = %q, %v; want %q, true", in, got, changed, `fill:url( #P-a )`)
	}
	quoted := `url(" #a ")`
	got, changed = mapURLRefs(quoted, func(id string) string { return "P-" + id })
	if !changed || got != `url(" #P-a ")` {
		t.Fatalf("mapURLRefs(%q) = %q, %v; want %q, true", quoted, got, changed, `url(" #P-a ")`)
	}
}

func TestDedupeRewritesSpacedURLRef(t *testing.T) {
	in := `<svg id="g">a</svg><svg id="g"><rect style="fill:url( #g )"></rect></svg>`
	got := dedupeHTMLIDs(in)
	if !strings.Contains(got, `fill:url( #g-2 )`) {
		t.Fatalf("url( #id ) reference did not follow the renamed id: %s", got)
	}
}

// A4: `</scriptx>` does not close a <script> element, so the markup up to the
// real `</script>` is script text and must not be rewritten as tags.
func TestRawTextEndTagRequiresNameBoundary(t *testing.T) {
	// Everything up to the real </script> is script text, so both <p> tags are
	// untouched; scanning resumes after the closing tag.
	in := `<script>a</scriptx><p id="x">inside</p></script><p id="x">normal</p><p id="x">dup</p>`
	got := dedupeHTMLIDs(in)
	if strings.Contains(got, `id="x-2">inside`) {
		t.Fatalf("markup between </scriptx> and the real </script> was rewritten: %s", got)
	}
	if !strings.Contains(got, `<p id="x">normal</p><p id="x-2">dup</p>`) {
		t.Fatalf("markup after the real closing tag was not processed: %s", got)
	}
}

func TestHeadingElementsRawTextEndTagBoundary(t *testing.T) {
	in := `<script></scriptx><h2 id="inside">Inside</h2></script><h2 id="after">After</h2>`
	got := HeadingElements(in)
	if len(got) != 1 || got[0].ID != "after" || got[0].Text != "After" {
		t.Fatalf("HeadingElements = %+v, want only the heading after the real </script>", got)
	}
}

// A5: <li>/<dd>/<dt>/<summary>/<center> close an open <p> in HTML; the dedupe
// scope must not consider the <li> to be inside the renamed <p>.
func TestDedupeClosesParagraphBeforeListItem(t *testing.T) {
	tests := []struct {
		name string
		open string
	}{
		{"li", "<li>"},
		{"dd", "<dd>"},
		{"dt", "<dt>"},
		{"summary", "<details><summary>"},
		{"center", "<center>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := `<p id="a">dup` + tt.open + `<a href="#a">L</a></li></p>`
			got := dedupeHTMLIDs(in)
			if !strings.Contains(got, `<a href="#a">L</a>`) {
				t.Errorf("%s must close the <p>, so the reference keeps the surviving id: %s", tt.open, got)
			}
		})
	}
}

// A6: an empty first id attribute still wins; a later id attribute is ignored
// by the browser and must not be treated as the element's id.
func TestDedupeEmptyFirstIDAttributeWins(t *testing.T) {
	in := `<div id="" id="a">x</div><div id="a">y</div>`
	got := dedupeHTMLIDs(in)
	if strings.Contains(got, `id="a-2"`) {
		t.Fatalf("second id attribute must be ignored, not renamed: %s", got)
	}
	if !strings.Contains(got, `<div id="" id="a">x</div>`) {
		t.Fatalf("first id attribute was rewritten: %s", got)
	}
}
