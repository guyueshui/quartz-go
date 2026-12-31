package ofm

import (
	"bytes"
	"io"
	"strings"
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
	// Lang is the site language (BCP 47). Only a few generated labels are
	// localized; an empty or non-Chinese value yields the English defaults.
	Lang string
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
	e.nr = &nodeRenderer{engine: e, htmlImage: captureHTMLImageRenderer(opts)}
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

// renderTop renders one top-level render call (a page body or a standalone
// subtree). It buffers the output so transclusion id prefixes and the final
// document-level id de-duplication can be applied before anything is written.
// The caller must hold renderMu; nested transclusion renders call render
// directly and are folded into this buffer.
func (e *Engine) renderTop(w io.Writer, source []byte, node ast.Node, pageSlug string) error {
	nr := e.nr
	nr.sess = nil
	nr.beginRender(source, pageSlug)
	defer nr.endRender()
	var b bytes.Buffer
	if err := e.render(&b, source, node); err != nil {
		return err
	}
	if nr.sawTransclusion {
		_, err := io.WriteString(w, dedupeHTMLIDs(b.String()))
		return err
	}
	_, err := w.Write(b.Bytes())
	return err
}

// renderTopToBytesWithSession is renderTop inside an explicit RenderSession.
// The session's counter and rendered-page state outlive one top-level call so a
// page assembled from several rendered fragments (Canvas nodes) shares one
// transclusion sequence and id namespace. The caller must hold renderMu.
func (e *Engine) renderTopToBytesWithSession(sess *RenderSession, pageSlug string, source []byte, node ast.Node) ([]byte, error) {
	nr := e.nr
	nr.sess = sess
	defer func() { nr.sess = nil }()
	nr.beginRender(source, pageSlug)
	defer nr.endRender()
	var b bytes.Buffer
	if err := e.render(&b, source, node); err != nil {
		return nil, err
	}
	// A session spans the whole page, so every fragment is de-duplicated
	// against the ids used by earlier fragments (and by itself).
	return []byte(dedupeHTMLIDsSeen(b.String(), sess.seen)), nil
}

// RenderSession is a page-scoped rendering namespace. Several top-level
// render calls can share one session so transclusion id prefixes keep counting
// across fragments and document-level id de-duplication treats all fragments as
// one page. A session is used by one caller at a time; Engine serializes the
// actual rendering.
type RenderSession struct {
	seq  int
	seen map[string]struct{}
}

// NewRenderSession starts an empty page-rendering namespace.
func NewRenderSession() *RenderSession {
	return &RenderSession{seen: map[string]struct{}{}}
}

// hasIDPrefix reports whether an id already assigned on this page (by an
// earlier rendered fragment) starts with prefix. Transclusion prefixes use a
// trailing "~" that no generated id carries otherwise, so this is a cheap way
// to keep a later fragment's embed prefix away from ids a prior fragment
// happened to contain.
func (s *RenderSession) hasIDPrefix(prefix string) bool {
	if s == nil {
		return false
	}
	for id := range s.seen {
		if strings.HasPrefix(id, prefix) {
			return true
		}
	}
	return false
}

// RenderToBytes renders one fragment inside this page namespace.
func (e *Engine) RenderToBytesInSession(sess *RenderSession, source []byte, node ast.Node) ([]byte, error) {
	return e.RenderToBytesWithBaseHookInSession(sess, source, node, nil)
}

// RenderToBytesInSessionOnPage is RenderToBytesInSession with the slug of the
// page the fragment is served on. Internal links resolved for another note
// (transclusions, Canvas file nodes) are rebased to that page.
func (e *Engine) RenderToBytesInSessionOnPage(sess *RenderSession, pageSlug string, source []byte, node ast.Node) ([]byte, error) {
	return e.RenderToBytesWithBaseHookInSessionOnPage(sess, pageSlug, source, node, nil)
}

// RenderToBytesWithBaseHookInSession renders one fragment inside this page
// namespace with a ```base hook, like RenderToBytesWithBaseHook.
func (e *Engine) RenderToBytesWithBaseHookInSession(sess *RenderSession, source []byte, node ast.Node, hook func(source string) string) ([]byte, error) {
	return e.RenderToBytesWithBaseHookInSessionOnPage(sess, "", source, node, hook)
}

// RenderToBytesWithBaseHookInSessionOnPage is
// RenderToBytesWithBaseHookInSession with the slug of the page the fragment is
// served on.
func (e *Engine) RenderToBytesWithBaseHookInSessionOnPage(sess *RenderSession, pageSlug string, source []byte, node ast.Node, hook func(source string) string) ([]byte, error) {
	e.renderMu.Lock()
	defer e.renderMu.Unlock()
	if sess == nil {
		sess = NewRenderSession()
	}
	oldHook := e.nr.baseHook
	e.nr.baseHook = hook
	defer func() { e.nr.baseHook = oldHook }()
	return e.renderTopToBytesWithSession(sess, pageSlug, source, node)
}

// renderTopToBytes is renderTop with a byte slice result. The caller must hold
// renderMu.
func (e *Engine) renderTopToBytes(source []byte, node ast.Node, pageSlug string) ([]byte, error) {
	var b bytes.Buffer
	if err := e.renderTop(&b, source, node, pageSlug); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func (e *Engine) Render(w io.Writer, source []byte, node ast.Node) error {
	e.renderMu.Lock()
	defer e.renderMu.Unlock()
	return e.renderTop(w, source, node, "")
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
	return e.renderTopToBytes(source, node, "")
}

// RenderToBytes renders an AST subtree.
func (e *Engine) RenderToBytes(source []byte, node ast.Node) ([]byte, error) {
	e.renderMu.Lock()
	defer e.renderMu.Unlock()
	return e.renderTopToBytes(source, node, "")
}

// RenderToBytesWithBaseHookOnPage is RenderToBytesWithBaseHook with the slug
// of the page the fragment is served on.
func (e *Engine) RenderToBytesWithBaseHookOnPage(pageSlug string, source []byte, node ast.Node, hook func(source string) string) ([]byte, error) {
	e.renderMu.Lock()
	defer e.renderMu.Unlock()
	old := e.nr.baseHook
	e.nr.baseHook = hook
	defer func() { e.nr.baseHook = old }()
	return e.renderTopToBytes(source, node, pageSlug)
}

// RenderToBytesOnPage renders an AST subtree for the page at pageSlug so
// internal links resolved for another note are rebased to that page.
func (e *Engine) RenderToBytesOnPage(pageSlug string, source []byte, node ast.Node) ([]byte, error) {
	e.renderMu.Lock()
	defer e.renderMu.Unlock()
	return e.renderTopToBytes(source, node, pageSlug)
}

// RenderFresh parses a small markdown fragment and renders it (used by the server later).
func (e *Engine) RenderFresh(body []byte) ([]byte, error) {
	doc := e.Parse(body)
	return e.RenderToBytes(body, doc)
}
