package ofm

import (
	"bytes"
	"io"
	"sync"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type Options struct {
	// StrictLineBreaks=true: a single newline is a soft space break (CommonMark).
	// false: a single newline renders as <br> (Obsidian default).
	StrictLineBreaks bool
	// RawHTML: "escape" escapes raw HTML; any other value (including "" and
	// "allow") passes it through (Obsidian default).
	RawHTML string
}

type Engine struct {
	md   goldmark.Markdown
	nr   *nodeRenderer
	opts Options
	// renderMu serializes rendering so the optional ```base hook stored on the
	// shared nodeRenderer is race-free. Nested renders (note embeds) use the
	// unexported render method while the outermost call holds the lock.
	renderMu sync.Mutex
}

func NewEngine(opts Options) *Engine {
	e := &Engine{opts: opts}
	e.nr = &nodeRenderer{engine: e}
	e.md = goldmark.New(e.goldmarkOptions(opts)...)
	return e
}

// goldmarkOptions assembles the extensions, parsers, AST transformers and
// renderer hooks that make up Obsidian Flavored Markdown. Registration lives in
// one place so new syntax can be added without changing Engine construction.
func (e *Engine) goldmarkOptions(opts Options) []goldmark.Option {
	mdOpts := []goldmark.Option{
		goldmark.WithExtensions(extension.GFM, extension.Footnote),
		goldmark.WithParserOptions(
			parser.WithInlineParsers(
				util.Prioritized(&wikiLinkParser{}, 150),
				util.Prioritized(&highlightParser{}, 150),
				util.Prioritized(&mathParser{}, 150),
				util.Prioritized(&tagParser{}, 160),
			),
			parser.WithBlockParsers(
				util.Prioritized(&mathBlockParser{}, 500),
			),
			parser.WithASTTransformers(
				util.Prioritized(&embedBlockTransformer{}, 50),
				util.Prioritized(&blockIDTransformer{}, 100),
				util.Prioritized(&headingIDTransformer{}, 150),
				util.Prioritized(&calloutTransformer{}, 200),
			),
		),
		goldmark.WithRendererOptions(
			renderer.WithNodeRenderers(util.Prioritized(e.nr, 500)),
		),
	}
	if opts.RawHTML != "escape" {
		mdOpts = append(mdOpts, goldmark.WithRendererOptions(html.WithUnsafe()))
	}
	if !opts.StrictLineBreaks {
		mdOpts = append(mdOpts, goldmark.WithRendererOptions(html.WithHardWraps()))
	}
	return mdOpts
}

func (e *Engine) Parse(body []byte) ast.Node {
	return e.md.Parser().Parse(text.NewReader(body))
}

func (e *Engine) render(w io.Writer, source []byte, node ast.Node) error {
	return e.md.Renderer().Render(w, source, node)
}

// renderToBytes renders through the internal renderer. The caller must hold
// renderMu.
func (e *Engine) renderToBytes(source []byte, node ast.Node) ([]byte, error) {
	var b bytes.Buffer
	if err := e.render(&b, source, node); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func (e *Engine) Render(w io.Writer, source []byte, node ast.Node) error {
	e.renderMu.Lock()
	defer e.renderMu.Unlock()
	return e.render(w, source, node)
}

// RenderToBytesWithBaseHook renders an AST with a hook used for ```base fenced
// code blocks embedded in markdown. The hook receives the block's raw source and
// returns HTML.
func (e *Engine) RenderToBytesWithBaseHook(source []byte, node ast.Node, hook func(source string) string) ([]byte, error) {
	e.renderMu.Lock()
	defer e.renderMu.Unlock()
	old := e.nr.baseHook
	e.nr.baseHook = hook
	defer func() { e.nr.baseHook = old }()
	return e.renderToBytes(source, node)
}

// RenderToBytes renders an AST subtree.
func (e *Engine) RenderToBytes(source []byte, node ast.Node) ([]byte, error) {
	e.renderMu.Lock()
	defer e.renderMu.Unlock()
	return e.renderToBytes(source, node)
}

// RenderFresh parses a small markdown fragment and renders it (used by the server later).
func (e *Engine) RenderFresh(body []byte) ([]byte, error) {
	doc := e.Parse(body)
	return e.RenderToBytes(body, doc)
}
