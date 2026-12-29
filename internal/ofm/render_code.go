package ofm

import (
	"fmt"
	stdhtml "html"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/util"
)

var (
	chromaFormatter = newChromaFormatter()
	codeStyle       = styles.Get("github")
)

func (r *nodeRenderer) renderFencedCodeBlock(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.FencedCodeBlock)
	lang := string(n.Language(src))
	code := n.Lines().Value(src)
	switch {
	case strings.EqualFold(lang, "base") && r.baseHook != nil:
		w.WriteString(r.baseHook(string(code)))
		w.WriteByte('\n')
	case strings.EqualFold(lang, "mermaid"):
		fmt.Fprintf(w, `<pre><code class="mermaid">%s</code></pre>`+"\n", stdhtml.EscapeString(string(code)))
	default:
		writeHighlightedCode(w, lang, string(code))
	}
	return ast.WalkContinue, nil
}

// writeHighlightedCode writes a chroma-highlighted block, falling back to a
// plain <pre><code> element when highlighting fails.
func writeHighlightedCode(w util.BufWriter, lang, code string) {
	if err := highlightTo(w, lang, code); err == nil {
		return
	}
	fmt.Fprintf(w, `<pre><code class="language-%s">%s</code></pre>`+"\n",
		stdhtml.EscapeString(lang), stdhtml.EscapeString(code))
}

func highlightTo(w util.BufWriter, lang, code string) error {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if isPlainCodeLang(lang) {
		writePlainCode(w, code)
		return nil
	}
	lexer := cachedLexer(lang)
	it, err := lexer.Tokenise(nil, code)
	if err != nil {
		return err
	}
	style := codeStyle
	if style == nil {
		style = styles.Fallback
	}
	return chromaFormatter.Format(w, style, it)
}

func isPlainCodeLang(lang string) bool {
	switch lang {
	case "", "text", "txt", "plaintext", "plain":
		return true
	}
	return false
}

// writePlainCode still emits the chroma wrapper + per-line spans so plain text
// shares the Quartz line-number look and light/dark class toggling.
func writePlainCode(w util.BufWriter, code string) {
	w.WriteString(`<pre class="chroma light"><code>`)
	body := strings.TrimSuffix(code, "\n")
	for _, ln := range strings.Split(body, "\n") {
		w.WriteString(`<span class="line"><span class="cl">`)
		w.WriteString(stdhtml.EscapeString(ln))
		w.WriteString(`</span></span>`)
	}
	w.WriteString("</code></pre>\n")
}

var lexerCache sync.Map // lang -> chroma.Lexer

func cachedLexer(lang string) chroma.Lexer {
	if v, ok := lexerCache.Load(lang); ok {
		return v.(chroma.Lexer)
	}
	lexer := lexers.Get(lang)
	if lexer == nil {
		lexer = lexers.Fallback
	}
	lexer = chroma.Coalesce(lexer)
	lexerCache.Store(lang, lexer)
	return lexer
}
