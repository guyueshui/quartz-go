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

// ------------------------------------------------------------- block IDs

type blockIDTransformer struct{}

func (t *blockIDTransformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	src := reader.Source()
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || n.Kind() != ast.KindParagraph {
			return ast.WalkContinue, nil
		}
		txt, ok := n.LastChild().(*ast.Text)
		if !ok {
			return ast.WalkContinue, nil
		}
		val := txt.Value(src)
		loc := blockIDRe.FindSubmatchIndex(val)
		if loc == nil {
			return ast.WalkContinue, nil
		}
		id := string(val[loc[2]:loc[3]])
		txt.Segment.Stop = txt.Segment.Start + loc[0]
		if txt.Segment.Stop <= txt.Segment.Start {
			n.RemoveChild(n, txt)
		}
		n.SetAttributeString("id", []byte("^"+id))
		return ast.WalkContinue, nil
	})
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
			switch {
			case x.Alias != "":
				b.WriteString(x.Alias)
			case x.Target != "":
				b.WriteString(x.Target)
			default:
				b.WriteString(x.Anchor)
			}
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
	var bqs []*ast.Blockquote
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if bq, ok := n.(*ast.Blockquote); ok {
				bqs = append(bqs, bq)
			}
		}
		return ast.WalkContinue, nil
	})
	for _, bq := range bqs {
		para, ok := bq.FirstChild().(*ast.Paragraph)
		if !ok {
			continue
		}
		lines := para.Lines()
		if lines.Len() == 0 {
			continue
		}
		first := lines.At(0)
		lineBytes := first.Value(src)
		loc := calloutRe.FindSubmatchIndex(lineBytes)
		if loc == nil || loc[0] != 0 {
			continue
		}
		typ := strings.ToLower(string(lineBytes[loc[2]:loc[3]]))
		fold := string(lineBytes[loc[4]:loc[5]])
		title := strings.TrimSpace(string(lineBytes[loc[1]:]))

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
		if para.ChildCount() == 0 {
			bq.RemoveChild(bq, para)
		}
		bq.SetAttributeString("data-callout", []byte(typ))
		bq.SetAttributeString("data-callout-title", []byte(title))
		bq.SetAttributeString("data-callout-fold", []byte(fold))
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
	var paras []*ast.Paragraph
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if p, ok := n.(*ast.Paragraph); ok {
				paras = append(paras, p)
			}
		}
		return ast.WalkContinue, nil
	})
	for _, p := range paras {
		var emb *WikiLink
		only := true
		for c := p.FirstChild(); c != nil; c = c.NextSibling() {
			switch x := c.(type) {
			case *ast.Text:
				if strings.TrimSpace(string(x.Segment.Value(src))) != "" {
					only = false
				}
			case *WikiLink:
				if !x.Embed || emb != nil {
					only = false
				} else {
					emb = x
				}
			default:
				only = false
			}
		}
		if only && emb != nil {
			if parent := p.Parent(); parent != nil {
				parent.ReplaceChild(parent, p, emb)
			}
		}
	}
}
