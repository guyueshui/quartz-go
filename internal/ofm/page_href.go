package ofm

import (
	"path"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	ghtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"

	"github.com/yychi/quartz-go/internal/slug"
)

// Hrefs of internal targets are resolved relative to the note that declares
// them (the "source" slug). When that note is rendered inside another page (a
// transclusion, a Canvas file node, ...) the hosting page can sit at a
// different folder depth, so the renderer has to express the same target
// relative to the page the HTML is finally served on (the "host" slug).
//
// Resolution records two node attributes:
//
//   - attrHrefSource: the slug of the note the href was resolved against;
//   - attrHrefRoot:   the same target expressed as an href from the site root
//     page (slug "index"), e.g. "./notes/b#section" or "./img/pic.png".
//
// Both are plain (non data-*) attributes, so goldmark's HTML attribute filters
// never emit them; the custom wikilink/tag renderers do not render attributes
// either. Pages where host == source keep the node's own href untouched, which
// keeps non-embedded pages byte-for-byte identical.
const (
	attrHrefSource = "qg-href-source"
	attrHrefRoot   = "qg-href-root"
)

// SetRootHref records the resolved target of a link-like node: sourceSlug is
// the slug of the note whose href the resolver assigned, rootHref is the href
// of the same target as seen from the site root page (slug "index"). Both are
// only consulted when the node is rendered on a page whose slug differs from
// sourceSlug.
func SetRootHref(n ast.Node, sourceSlug, rootHref string) {
	if n == nil || sourceSlug == "" || rootHref == "" {
		return
	}
	n.SetAttributeString(attrHrefSource, []byte(sourceSlug))
	n.SetAttributeString(attrHrefRoot, []byte(rootHref))
}

// rebaseRootHref rewrites a root-page href ("." + path, as produced by
// slug.PageHref("index", ...) / slug.AssetHref("index", ...)) to the
// equivalent href relative to hostSlug.
func rebaseRootHref(hostSlug, rootHref string) string {
	if hostSlug == "" {
		return rootHref
	}
	// Every root href produced by slug.PageHref("index", ...) starts with "./";
	// the home page itself is "./" (slug.IsFolderSlug keeps the trailing slash)
	// so the rebased form must keep it too: "../" from notes/a, "../../" from
	// a/b/c.
	if !strings.HasPrefix(rootHref, "./") {
		return rootHref
	}
	rest := strings.TrimPrefix(rootHref, "./")
	root := slug.PathToRoot(hostSlug)
	if root == "." {
		return rootHref
	}
	if rest == "" {
		return root + "/"
	}
	return root + "/" + rest
}

// href returns the href to emit for n on the page currently being rendered.
// fallback is the node's own resolved href (relative to the declaring
// document); it is used whenever the node was resolved on the same page, or
// when no root target was recorded.
func (r *nodeRenderer) href(n ast.Node, fallback string) string {
	if r.pageSlug == "" {
		return fallback
	}
	src, ok := attrString(n, attrHrefSource)
	if !ok || src == r.pageSlug {
		return fallback
	}
	root, ok := attrString(n, attrHrefRoot)
	if !ok || root == "" {
		return fallback
	}
	return rebaseRootHref(r.pageSlug, root)
}

// rendererFuncs is a minimal NodeRendererFuncRegisterer that captures the
// functions of another NodeRenderer.
type rendererFuncs map[ast.NodeKind]renderer.NodeRendererFunc

func (m rendererFuncs) Register(kind ast.NodeKind, fn renderer.NodeRendererFunc) {
	m[kind] = fn
}

// htmlRendererOptions returns the goldmark HTML renderer options selected by
// opts. Both the markdown renderer (engine.go) and the captured image renderer
// use these predicates so the two never disagree about raw HTML or line breaks.
func htmlRendererOptions(opts Options) []ghtml.Option {
	var out []ghtml.Option
	if rawHTMLAllowed(opts) {
		out = append(out, ghtml.WithUnsafe())
	}
	if !opts.StrictLineBreaks {
		out = append(out, ghtml.WithHardWraps())
	}
	return out
}

// rawHTMLAllowed reports whether raw HTML in a note is passed through. Only the
// exact value "escape" turns it into escaped text; "" (the zero Options) and
// "allow" both allow it, matching Obsidian.
func rawHTMLAllowed(opts Options) bool {
	return opts.RawHTML != "escape"
}

// captureHTMLImageRenderer returns goldmark's own HTML image renderer configured
// like the engine. Delegating to it keeps <img> markup (alt text escaping,
// title, width/height attributes, ...) byte-identical; renderImage only
// temporarily swaps the destination when the node must be rebased.
func captureHTMLImageRenderer(opts Options) renderer.NodeRendererFunc {
	hOpts := htmlRendererOptions(opts)
	funcs := rendererFuncs{}
	ghtml.NewRenderer(hOpts...).RegisterFuncs(funcs)
	return funcs[ast.KindImage]
}

// renderImage emits a markdown image, rebasing its src to the host page when
// that page differs from the declaring note. Rendering itself is delegated to
// goldmark's HTML renderer so the generated markup stays identical.
func (r *nodeRenderer) renderImage(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if r.htmlImage == nil {
		return ast.WalkContinue, nil
	}
	if entering {
		n := node.(*ast.Image)
		if dest := r.href(n, string(n.Destination)); dest != string(n.Destination) {
			old := n.Destination
			n.Destination = []byte(dest)
			defer func() { n.Destination = old }()
			return r.htmlImage(w, source, node, entering)
		}
	}
	return r.htmlImage(w, source, node, entering)
}

// rebaseEmbedHTML rewrites page-relative href/src attributes in a pre-rendered
// HTML fragment (for example an embedded .base file) from fromSlug to toSlug.
// Links that are absolute, scheme-based or fragments are left untouched.
func rebaseEmbedHTML(html, fromSlug, toSlug string) string {
	if html == "" || fromSlug == "" || toSlug == "" || fromSlug == toSlug {
		return html
	}
	fromDir := pageDir(fromSlug)
	toDir := pageDir(toSlug)
	return rewriteHTMLAttrs(html, func(_, attr, val string) (string, bool) {
		if val == "" {
			return "", false
		}
		switch strings.ToLower(attr) {
		case "href", "src":
			if nv, ok := rebasePageRelative(val, fromDir, toDir); ok {
				return nv, true
			}
		}
		return "", false
	})
}

// pageDir returns the directory URL path of a page slug ("a/b/c/embed" ->
// "/a/b/c", "index" -> "/", "a/b/index" -> "/a/b").
func pageDir(pageSlug string) string {
	s := strings.Trim(pageSlug, "/")
	if s == "index" {
		return "/"
	}
	d := path.Dir(s)
	if d == "." {
		return "/"
	}
	return "/" + d
}

// rebasePageRelative rewrites one relative reference from fromDir to toDir.
func rebasePageRelative(val, fromDir, toDir string) (string, bool) {
	if strings.HasPrefix(val, "#") || strings.HasPrefix(val, "/") || strings.HasPrefix(val, "//") {
		return "", false
	}
	// Split off query/fragment so only the path part is rewritten.
	cut := len(val)
	if i := strings.IndexAny(val, "?#"); i >= 0 {
		cut = i
	}
	pathPart, tail := val[:cut], val[cut:]
	if pathPart == "" || strings.Contains(pathPart, ":") {
		return "", false
	}
	if fromDir == toDir {
		return "", false
	}
	joined := path.Clean(strings.TrimSuffix(fromDir, "/") + "/" + pathPart)
	trailing := strings.HasSuffix(pathPart, "/") && !strings.HasSuffix(joined, "/")
	rel := relSlashPath(toDir, joined)
	if trailing && !strings.HasSuffix(rel, "/") && rel != "." {
		rel += "/"
	}
	if rel == "." {
		rel = "./"
	} else if !strings.HasPrefix(rel, "./") && !strings.HasPrefix(rel, "../") {
		rel = "./" + rel
	}
	if rel == val {
		return "", false
	}
	return rel + tail, true
}

// relSlashPath returns the relative path from dir (absolute, slash-separated)
// to target (absolute, slash-separated).
func relSlashPath(dir, target string) string {
	from := splitSlashPath(dir)
	to := splitSlashPath(target)
	i := 0
	for i < len(from) && i < len(to) && from[i] == to[i] {
		i++
	}
	parts := make([]string, 0, len(from)-i+len(to)-i)
	for k := i; k < len(from); k++ {
		parts = append(parts, "..")
	}
	parts = append(parts, to[i:]...)
	if len(parts) == 0 {
		return "."
	}
	return strings.Join(parts, "/")
}

func splitSlashPath(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}
