// Package ofm parses Obsidian Flavored Markdown into a goldmark AST with a few
// custom nodes (wikilinks/embeds, tags, highlights, math).
package ofm

import (
	"github.com/yuin/goldmark/ast"
)

// Doc is one parsed note.
type Doc struct {
	RelPath     string // "notes/foo.md"
	Slug        string // "notes/foo"
	Title       string
	Source      []byte // body after frontmatter and comment stripping
	Original    []byte // full original file bytes
	AST         ast.Node
	FrontMatter map[string]any
	Aliases     []string
	Tags        []string
	Headings    []Heading
	Blocks      map[string]ast.Node // block id (without ^) -> node
	HasMath     bool
	Mermaid     bool
	// Graph/backlink stats are kept by the resolver, not here.
}

type Heading struct {
	Level int
	Text  string
	ID    string
}

// ---- custom nodes ----

var (
	KindWikiLink  = ast.NewNodeKind("WikiLink")
	KindTag       = ast.NewNodeKind("Tag")
	KindHighlight = ast.NewNodeKind("Highlight")
	KindMath      = ast.NewNodeKind("Math")
	KindMathBlock = ast.NewNodeKind("MathBlock")
)

// WikiLink covers both `[[target]]` and `![[target]]`.
type WikiLink struct {
	ast.BaseInline

	Target string
	Anchor string // text after '#', e.g. heading text or "^blockid"
	Alias  string
	Embed  bool
	Raw    string

	// Resolution results (filled by the site resolver).
	Href        string
	Broken      bool
	Unpublished bool
	Asset       bool
	AssetFile   string // vault-relative path for attachment embeds
	TargetDoc   *Doc
	Expand      bool   // expand note embed inline
	EmbedHTML   string // pre-rendered HTML for embedded extra pages (e.g. .base)
	// EmbedHTMLSlug is the page slug EmbedHTML's relative links were rendered
	// for; the renderer rebases them when the note is embedded on another page.
	EmbedHTMLSlug  string
	AnchorKind     string // "", "heading", "block"
	ResolvedAnchor string
	AnchorBroken   bool
	// SamePage marks [[#Heading]] links; Href is set to "#..." directly.
	SamePage bool
}

func (n *WikiLink) Kind() ast.NodeKind { return KindWikiLink }
func (n *WikiLink) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{
		"Target": n.Target, "Anchor": n.Anchor, "Alias": n.Alias,
	}, nil)
}

// Tag is an inline `#tag` occurrence.
type Tag struct {
	ast.BaseInline
	Name string
	Href string
}

func (n *Tag) Kind() ast.NodeKind { return KindTag }
func (n *Tag) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Name": n.Name}, nil)
}

// Highlight is `==text==`. Content is raw text for now.
type Highlight struct {
	ast.BaseInline
	Content string
}

func (n *Highlight) Kind() ast.NodeKind { return KindHighlight }
func (n *Highlight) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Content": n.Content}, nil)
}

// Math is inline math or single-line `$$...$$` display math.
type Math struct {
	ast.BaseInline
	Value   string
	Display bool
}

func (n *Math) Kind() ast.NodeKind { return KindMath }
func (n *Math) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Value": n.Value}, nil)
}

// MathBlock is a multi-line `$$ ... $$` block.
type MathBlock struct {
	ast.BaseBlock
	Value string
}

func (n *MathBlock) Kind() ast.NodeKind { return KindMathBlock }
func (n *MathBlock) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Value": n.Value}, nil)
}
