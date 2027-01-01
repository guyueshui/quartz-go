package ofm

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// ---------------------------------------------------------------- wikilinks

type wikiLinkParser struct{}

func (p *wikiLinkParser) Trigger() []byte { return []byte{'[', '!'} }

func (p *wikiLinkParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.PeekLine()
	start, embed, ok := wikiLinkOpen(line)
	if !ok {
		return nil
	}
	raw, consumed, ok := scanUntilCloser(line[start:], "]]")
	if !ok || strings.TrimSpace(raw) == "" {
		return nil
	}
	target, anchor, alias := splitWikiContent(raw)
	if target == "" && anchor == "" {
		return nil
	}
	block.Advance(start + consumed)
	return &WikiLink{Target: target, Anchor: anchor, Alias: alias, Embed: embed, Raw: raw}
}

// scanUntilCloser returns the raw (untrimmed) content before the first closer
// in rest and the number of bytes consumed including that closer. ok is false
// when the closer is missing.
func scanUntilCloser(rest []byte, closer string) (content string, consumed int, ok bool) {
	i := bytes.Index(rest, []byte(closer))
	if i < 0 {
		return "", 0, false
	}
	return string(rest[:i]), i + len(closer), true
}

// wikiLinkOpen recognises the "[[" / "![[" opener and returns the index at
// which the link content starts.
func wikiLinkOpen(line []byte) (start int, embed bool, ok bool) {
	switch {
	case len(line) >= 2 && line[0] == '[' && line[1] == '[':
		return 2, false, true
	case len(line) >= 3 && line[0] == '!' && line[1] == '[' && line[2] == '[':
		return 3, true, true
	}
	return 0, false, false
}

// splitWikiContent splits "target#anchor|alias". A backslash-escaped pipe
// (`\|`, used inside tables) is treated as a separator too.
func splitWikiContent(raw string) (target, anchor, alias string) {
	left := raw
	if i := strings.IndexByte(raw, '|'); i >= 0 {
		left = raw[:i]
		left = strings.TrimSuffix(left, "\\")
		alias = strings.TrimSpace(raw[i+1:])
	}
	left = strings.TrimSpace(left)
	if i := strings.IndexByte(left, '#'); i >= 0 {
		target = strings.TrimSpace(left[:i])
		anchor = strings.TrimSpace(left[i+1:])
	} else {
		target = left
	}
	return
}

// --------------------------------------------------------------------- tags

type tagParser struct{}

func (p *tagParser) Trigger() []byte { return []byte{'#'} }

func (p *tagParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if len(line) < 2 || line[0] != '#' {
		return nil
	}
	if insideNonTagContext(parent) {
		return nil
	}
	if !tagBoundary(block.PrecendingCharacter()) {
		return nil
	}
	name, ok := scanTagName(line[1:])
	if !ok {
		return nil
	}
	block.Advance(1 + len(name))
	return &Tag{Name: name}
}

// insideNonTagContext reports whether n is nested in a node whose text must
// not be reinterpreted as tags (headings, links and images).
func insideNonTagContext(n ast.Node) bool {
	for ; n != nil; n = n.Parent() {
		switch n.Kind() {
		case ast.KindHeading, ast.KindLink, ast.KindImage, ast.KindAutoLink:
			return true
		}
	}
	return false
}

// scanTagName consumes tag characters at the start of rest and returns the
// normalised tag name. Names must contain at least one non-digit character and
// must not end in "/".
func scanTagName(rest []byte) (string, bool) {
	i := 0
	for i < len(rest) {
		r, w := utf8.DecodeRune(rest[i:])
		if !isTagRune(r) {
			break
		}
		i += w
	}
	if i == 0 {
		return "", false
	}
	name := strings.TrimRight(string(rest[:i]), "/")
	if name == "" || !hasNonDigit(name) {
		return "", false
	}
	return name, true
}

func tagBoundary(r rune) bool {
	if r == '\n' || unicode.IsSpace(r) {
		return true
	}
	return strings.ContainsRune("([{<>|,;!?'\"`~，。；：！？（）【】《》“”‘’、", r)
}

func isTagRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '/'
}

func hasNonDigit(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// ------------------------------------------------------------------- highlight

type highlightParser struct{}

func (p *highlightParser) Trigger() []byte { return []byte{'='} }

func (p *highlightParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if len(line) < 4 || line[0] != '=' || line[1] != '=' {
		return nil
	}
	content, consumed, ok := scanUntilCloser(line[2:], "==")
	if !ok || strings.TrimSpace(content) == "" {
		return nil
	}
	block.Advance(2 + consumed)
	return &Highlight{Content: content}
}

// ---------------------------------------------------------------------- math

type mathParser struct{}

func (p *mathParser) Trigger() []byte { return []byte{'$'} }

func (p *mathParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if len(line) < 2 || line[0] != '$' {
		return nil
	}
	if line[1] == '$' {
		return parseDisplayMath(block, line)
	}
	return parseInlineMath(block, line)
}

// parseDisplayMath parses single-line `$$...$$`; multi-line blocks are handled
// by mathBlockParser.
func parseDisplayMath(block text.Reader, line []byte) ast.Node {
	rest := line[2:]
	end := indexUnescaped(rest, "$$")
	if end < 0 {
		return nil
	}
	content := string(rest[:end])
	if strings.TrimSpace(content) == "" {
		return nil
	}
	block.Advance(2 + end + 2)
	return &Math{Value: content, Display: true}
}

// parseInlineMath parses `$...$` within a single line. The closing '$' must not
// follow whitespace or precede a digit, and a leading whitespace after the
// opening '$' disqualifies the span.
func parseInlineMath(block text.Reader, line []byte) ast.Node {
	first, _ := utf8.DecodeRune(line[1:])
	if unicode.IsSpace(first) {
		return nil
	}
	for i := 1; i < len(line); i++ {
		c := line[i]
		if c == '\\' {
			i++
			continue
		}
		if c == '\n' || c == '\r' {
			break
		}
		if c != '$' {
			continue
		}
		prev := line[i-1]
		if prev == ' ' || prev == '\t' {
			return nil
		}
		if i+1 < len(line) && line[i+1] >= '0' && line[i+1] <= '9' {
			continue
		}
		content := string(line[1:i])
		if strings.TrimSpace(content) == "" {
			return nil
		}
		block.Advance(i + 1)
		return &Math{Value: content}
	}
	return nil
}

func indexUnescaped(b []byte, needle string) int {
	nb := []byte(needle)
	for i := 0; i+len(nb) <= len(b); i++ {
		if b[i] == '\\' {
			i++
			continue
		}
		if bytes.HasPrefix(b[i:], nb) {
			return i
		}
	}
	return -1
}

// ------------------------------------------------------------- math blocks

type mathBlockParser struct{}

func (p *mathBlockParser) Trigger() []byte { return []byte{'$'} }

func (p *mathBlockParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, _ := reader.PeekLine()
	pos := pc.BlockOffset()
	if pos < 0 || pos+2 > len(line) || line[pos] != '$' || line[pos+1] != '$' {
		return nil, parser.NoChildren
	}
	rest := strings.TrimSpace(strings.TrimRight(string(line[pos+2:]), "\r\n"))
	if rest != "" {
		// `$$ ... $$` on one line is handled by the inline parser.
		return nil, parser.NoChildren
	}
	reader.AdvanceToEOL()
	return &MathBlock{}, parser.NoChildren
}

func (p *mathBlockParser) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	line, _ := reader.PeekLine()
	trimmed := strings.TrimSpace(strings.TrimRight(string(line), "\r\n"))
	if trimmed == "$$" {
		reader.AdvanceToEOL()
		return parser.Close
	}
	line = bytes.TrimRight(line, "\r\n")
	n := node.(*MathBlock)
	if len(line) > 0 {
		n.Value += string(line) + "\n"
	}
	reader.AdvanceToEOL()
	return parser.Continue | parser.NoChildren
}

func (p *mathBlockParser) Close(node ast.Node, reader text.Reader, pc parser.Context) {}
func (p *mathBlockParser) CanInterruptParagraph() bool                                { return true }
func (p *mathBlockParser) CanAcceptIndentedLine() bool                                { return false }
