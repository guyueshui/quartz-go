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
	embed := false
	var start int
	switch {
	case len(line) >= 2 && line[0] == '[' && line[1] == '[':
		start = 2
	case len(line) >= 3 && line[0] == '!' && line[1] == '[' && line[2] == '[':
		start = 3
		embed = true
	default:
		return nil
	}
	end := bytes.Index(line[start:], []byte("]]"))
	if end < 0 {
		return nil
	}
	raw := string(line[start : start+end])
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	target, anchor, alias := splitWikiContent(raw)
	if target == "" && anchor == "" {
		return nil
	}
	block.Advance(start + end + 2)
	return &WikiLink{Target: target, Anchor: anchor, Alias: alias, Embed: embed, Raw: raw}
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
	for n := parent; n != nil; n = n.Parent() {
		switch n.Kind() {
		case ast.KindHeading, ast.KindLink, ast.KindImage, ast.KindAutoLink:
			return nil
		}
	}
	if !tagBoundary(block.PrecendingCharacter()) {
		return nil
	}
	rest := line[1:]
	i := 0
	for i < len(rest) {
		r, w := utf8.DecodeRune(rest[i:])
		if !isTagRune(r) {
			break
		}
		i += w
	}
	if i == 0 {
		return nil
	}
	name := strings.TrimRight(string(rest[:i]), "/")
	if name == "" || !hasNonDigit(name) {
		return nil
	}
	block.Advance(1 + len(name))
	return &Tag{Name: name}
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
	end := bytes.Index(line[2:], []byte("=="))
	if end < 0 {
		return nil
	}
	content := string(line[2 : 2+end])
	if strings.TrimSpace(content) == "" {
		return nil
	}
	block.Advance(2 + end + 2)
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
	for i := 0; i+len(needle) <= len(b); i++ {
		if b[i] == '\\' {
			i++
			continue
		}
		if string(b[i:i+len(needle)]) == needle {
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
