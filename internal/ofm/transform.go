package ofm

import (
	"math"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"github.com/yychi/quartz-go/internal/slug"
)

var (
	blockIDRe = regexp.MustCompile(`(?:^|[ \t]+)\^([A-Za-z0-9-]+)[ \t]*$`)
	calloutRe = regexp.MustCompile(`^\[!([A-Za-z0-9_-]+)\]([+-]?)`)
)

// collectNodes returns every node of type T in document order.
func collectNodes[T ast.Node](root ast.Node) []T {
	var out []T
	ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if x, ok := n.(T); ok {
				out = append(out, x)
			}
		}
		return ast.WalkContinue, nil
	})
	return out
}

// ------------------------------------------------------------- block IDs

type blockIDTransformer struct{}

func (t *blockIDTransformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	src := reader.Source()
	for _, p := range collectNodes[*ast.Paragraph](doc) {
		attachBlockID(p, src)
	}
}

// attachBlockID strips a trailing `^id` marker from the paragraph's last text
// node and records the id on the paragraph itself.
func attachBlockID(p *ast.Paragraph, src []byte) {
	txt, ok := p.LastChild().(*ast.Text)
	if !ok {
		return
	}
	val := txt.Value(src)
	loc := blockIDRe.FindSubmatchIndex(val)
	if loc == nil {
		return
	}
	id := string(val[loc[2]:loc[3]])
	txt.Segment.Stop = txt.Segment.Start + loc[0]
	if txt.Segment.Stop <= txt.Segment.Start {
		p.RemoveChild(p, txt)
	}
	p.SetAttributeString("id", []byte("^"+id))
}

// ------------------------------------------------------------- heading IDs

type headingIDTransformer struct{}

func (t *headingIDTransformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	src := reader.Source()
	sl := slug.NewSlugger()
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		h, ok := n.(*ast.Heading)
		if !ok {
			return ast.WalkContinue, nil
		}
		id := sl.Slug(PlainText(h, src))
		h.SetAttributeString("id", []byte(id))
		return ast.WalkContinue, nil
	})
}

// PlainText flattens the visible text of an inline subtree.
func PlainText(n ast.Node, src []byte) string {
	var b strings.Builder
	ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch x := c.(type) {
		case *ast.Text:
			b.Write(x.Segment.Value(src))
		case *ast.String:
			b.Write(x.Value)
		case *WikiLink:
			b.WriteString(wikiDisplay(x))
			return ast.WalkSkipChildren, nil
		case *Tag:
			b.WriteByte('#')
			b.WriteString(x.Name)
			return ast.WalkSkipChildren, nil
		case *Highlight:
			b.WriteString(x.Content)
			return ast.WalkSkipChildren, nil
		case *Math:
			b.WriteString(x.Value)
			return ast.WalkSkipChildren, nil
		case *MathBlock:
			b.WriteString(x.Value)
			return ast.WalkSkipChildren, nil
		case *ast.CodeSpan:
			// children are ast.Text nodes; walk them normally
		case *ast.AutoLink:
			b.Write(x.URL(src))
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// ------------------------------------------------------------- callouts

type calloutTransformer struct{}

func (t *calloutTransformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	src := reader.Source()
	for _, bq := range collectNodes[*ast.Blockquote](doc) {
		transformCallout(bq, src)
	}
}

// transformCallout detects a `[!type]` marker at the start of the blockquote's
// first paragraph, removes that header line from the paragraph and records the
// callout metadata as blockquote attributes.
func transformCallout(bq *ast.Blockquote, src []byte) {
	para, ok := bq.FirstChild().(*ast.Paragraph)
	if !ok {
		return
	}
	lines := para.Lines()
	if lines.Len() == 0 {
		return
	}
	first := lines.At(0)
	lineBytes := first.Value(src)
	loc := calloutRe.FindSubmatchIndex(lineBytes)
	if loc == nil || loc[0] != 0 {
		return
	}
	typ := strings.ToLower(string(lineBytes[loc[2]:loc[3]]))
	fold := string(lineBytes[loc[4]:loc[5]])
	title := strings.TrimSpace(string(lineBytes[loc[1]:]))
	removeHeaderLine(para, src, first)
	if para.ChildCount() == 0 {
		bq.RemoveChild(bq, para)
	}
	bq.SetAttributeString("data-callout", []byte(typ))
	bq.SetAttributeString("data-callout-title", []byte(title))
	bq.SetAttributeString("data-callout-fold", []byte(fold))
}

// removeHeaderLine drops the inline children that belong to the first line of
// a paragraph (the callout marker and title), keeping following lines.
func removeHeaderLine(para *ast.Paragraph, src []byte, first text.Segment) {
	lineEndNext := first.Stop
	if lineEndNext < len(src) && src[lineEndNext] == '\r' {
		lineEndNext++
	}
	if lineEndNext < len(src) && src[lineEndNext] == '\n' {
		lineEndNext++
	}
	for c := para.FirstChild(); c != nil; {
		next := c.NextSibling()
		if minSourcePos(c, src) >= lineEndNext {
			break
		}
		para.RemoveChild(para, c)
		c = next
	}
}

func minSourcePos(n ast.Node, src []byte) int {
	best := math.MaxInt
	ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if t, ok := c.(*ast.Text); ok {
			if t.Segment.Start < best {
				best = t.Segment.Start
			}
		}
		if p := c.Pos(); p >= 0 && p < best {
			best = p
		}
		return ast.WalkContinue, nil
	})
	return best
}

// embedBlockTransformer promotes a paragraph that contains only an embed
// (`![[...]]`) to a direct block child, so transclusions render as block HTML
// instead of a <div> inside <p>.
type embedBlockTransformer struct{}

func (t *embedBlockTransformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	src := reader.Source()
	for _, p := range collectNodes[*ast.Paragraph](doc) {
		emb := soleEmbed(p, src)
		if emb == nil {
			continue
		}
		if parent := p.Parent(); parent != nil {
			parent.ReplaceChild(parent, p, emb)
		}
	}
}

// soleEmbed returns the paragraph's only embed when the rest of the paragraph
// is whitespace; otherwise it returns nil.
func soleEmbed(p *ast.Paragraph, src []byte) *WikiLink {
	var emb *WikiLink
	for c := p.FirstChild(); c != nil; c = c.NextSibling() {
		switch x := c.(type) {
		case *ast.Text:
			if strings.TrimSpace(string(x.Segment.Value(src))) != "" {
				return nil
			}
		case *WikiLink:
			if !x.Embed || emb != nil {
				return nil
			}
			emb = x
		default:
			return nil
		}
	}
	return emb
}
