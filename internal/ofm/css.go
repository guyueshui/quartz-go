package ofm

import (
	"bytes"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/styles"
)

// newChromaFormatter returns the chroma formatter shared by code rendering and
// CSS generation: CSS classes only, scoped by the light/dark mode classes that
// the renderer emits on the wrapper.
func newChromaFormatter() *chromahtml.Formatter {
	return chromahtml.New(
		chromahtml.WithClasses(true),
		chromahtml.WithModeClasses(true),
	)
}

// CodeCSS returns CSS for both the light and dark chroma styles. Rules are
// scoped by the wrapper classes emitted by the formatter (`.chroma.light` /
// `.chroma.dark`); app.js toggles those classes with the site theme.
func CodeCSS() (string, error) {
	f := newChromaFormatter()
	var b bytes.Buffer
	for _, name := range []string{"github", "github-dark"} {
		st := styles.Get(name)
		if st == nil {
			continue
		}
		if err := f.WriteCSS(&b, st); err != nil {
			return "", err
		}
	}
	return b.String(), nil
}
