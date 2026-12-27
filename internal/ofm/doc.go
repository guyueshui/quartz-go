package ofm

import (
	"path"
	"strings"

	"github.com/yuin/goldmark/ast"

	"github.com/yychi/quartz-go/internal/frontmatter"
	"github.com/yychi/quartz-go/internal/slug"
)

// ParseDoc parses original note bytes. The second return value is a non-fatal
// warning (for example malformed frontmatter).
func (e *Engine) ParseDoc(relPath string, raw []byte) (*Doc, string) {
	doc := &Doc{
		RelPath:     relPath,
		Slug:        slug.FilePath(relPath),
		Original:    raw,
		FrontMatter: map[string]any{},
		Blocks:      map[string]ast.Node{},
	}
	fm, err := frontmatter.Split(raw)
	warn := ""
	if err != nil {
		warn = "frontmatter: " + err.Error()
	} else {
		doc.FrontMatter = fm.Data
	}
	body := StripComments(fm.Body)
	doc.Source = body
	doc.AST = e.Parse(body)

	seenTags := map[string]bool{}
	for _, k := range []string{"tags", "tag"} {
		for _, t := range frontmatter.StringsFrom(doc.FrontMatter[k]) {
			t = NormalizeTag(t)
			if t != "" && !seenTags[strings.ToLower(t)] {
				seenTags[strings.ToLower(t)] = true
				doc.Tags = append(doc.Tags, t)
			}
		}
	}
	for _, k := range []string{"aliases", "alias"} {
		for _, a := range frontmatter.StringsFrom(doc.FrontMatter[k]) {
			if a = strings.TrimSpace(a); a != "" {
				doc.Aliases = append(doc.Aliases, a)
			}
		}
	}

	var firstH1 string
	ast.Walk(doc.AST, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch x := n.(type) {
		case *ast.Heading:
			id, _ := attrToString(x.AttributeString("id"))
			text := PlainText(x, body)
			doc.Headings = append(doc.Headings, Heading{Level: x.Level, Text: text, ID: id})
			if x.Level == 1 && firstH1 == "" {
				firstH1 = text
			}
		case *ast.Paragraph:
			if v, ok := x.AttributeString("id"); ok {
				if s, _ := attrToString(v, true); strings.HasPrefix(s, "^") {
					doc.Blocks[strings.TrimPrefix(s, "^")] = n
				}
			}
		case *Tag:
			t := NormalizeTag(x.Name)
			if t != "" && !seenTags[strings.ToLower(t)] {
				seenTags[strings.ToLower(t)] = true
				doc.Tags = append(doc.Tags, t)
			}
		case *Math:
			doc.HasMath = true
		case *MathBlock:
			doc.HasMath = true
		case *ast.FencedCodeBlock:
			if strings.EqualFold(string(x.Language(body)), "mermaid") {
				doc.Mermaid = true
			}
		}
		return ast.WalkContinue, nil
	})

	title := frontmatter.GetString(doc.FrontMatter, "title")
	if title == "" {
		title = firstH1
	}
	if title == "" {
		base := path.Base(relPath)
		title = strings.TrimSuffix(base, path.Ext(base))
	}
	doc.Title = title
	return doc, warn
}

// NormalizeTag trims "#" and whitespace from a tag.
func NormalizeTag(t string) string {
	t = strings.TrimSpace(t)
	t = strings.TrimPrefix(t, "#")
	return strings.TrimSpace(t)
}

func attrToString(v any, ok bool) (string, bool) {
	if !ok || v == nil {
		return "", false
	}
	switch x := v.(type) {
	case []byte:
		return string(x), true
	case string:
		return x, true
	}
	return "", false
}
