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

	doc.Aliases = collectAliases(doc.FrontMatter)
	doc.Tags = collectTags(doc.FrontMatter, doc.AST)
	collectStructure(doc, doc.AST, body)
	doc.Title = resolveTitle(doc.FrontMatter, relPath)
	return doc, warn
}

// collectAliases reads `aliases`/`alias` from frontmatter, trimming blanks.
func collectAliases(fm map[string]any) []string {
	var aliases []string
	for _, k := range []string{"aliases", "alias"} {
		for _, a := range frontmatter.StringsFrom(fm[k]) {
			if a = strings.TrimSpace(a); a != "" {
				aliases = append(aliases, a)
			}
		}
	}
	return aliases
}

// collectTags merges frontmatter tags with inline #tags, preserving first-seen
// order and de-duplicating case-insensitively.
func collectTags(fm map[string]any, root ast.Node) []string {
	var tags []string
	seen := map[string]bool{}
	add := func(raw string) {
		t := NormalizeTag(raw)
		key := strings.ToLower(t)
		if t != "" && !seen[key] {
			seen[key] = true
			tags = append(tags, t)
		}
	}
	for _, k := range []string{"tags", "tag"} {
		for _, t := range frontmatter.StringsFrom(fm[k]) {
			add(t)
		}
	}
	ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if tag, ok := n.(*Tag); ok {
				add(tag.Name)
			}
		}
		return ast.WalkContinue, nil
	})
	return tags
}

// collectStructure records headings, block anchors and feature flags from the
// parsed AST.
func collectStructure(doc *Doc, root ast.Node, src []byte) {
	ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch x := n.(type) {
		case *ast.Heading:
			id, _ := attrString(x, "id")
			text := PlainText(x, src)
			doc.Headings = append(doc.Headings, Heading{Level: x.Level, Text: text, ID: id})
		case *ast.Paragraph:
			if s, ok := attrString(x, "id"); ok && strings.HasPrefix(s, "^") {
				doc.Blocks[strings.TrimPrefix(s, "^")] = n
			}
		case *Math:
			doc.HasMath = true
		case *MathBlock:
			doc.HasMath = true
		case *ast.FencedCodeBlock:
			if strings.EqualFold(string(x.Language(src)), "mermaid") {
				doc.Mermaid = true
			}
		}
		return ast.WalkContinue, nil
	})
}

// resolveTitle picks the document title like Quartz's FrontMatter plugin:
// frontmatter `title`, else the file name without extension. The first H1 is
// body content and does not rename the page.
func resolveTitle(fm map[string]any, relPath string) string {
	if title := frontmatter.GetString(fm, "title"); title != "" {
		return title
	}
	base := path.Base(relPath)
	return strings.TrimSuffix(base, path.Ext(base))
}

// NormalizeTag trims "#" and whitespace from a tag.
func NormalizeTag(t string) string {
	t = strings.TrimSpace(t)
	t = strings.TrimPrefix(t, "#")
	return strings.TrimSpace(t)
}
