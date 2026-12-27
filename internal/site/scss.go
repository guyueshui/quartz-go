package site

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bep/golibsass/libsass"

	"github.com/yychi/quartz-go/internal/assets"
)

// compileStyles compiles the embedded SCSS (plus the optional custom.scss next
// to the config file) into the final stylesheet.
func (s *Site) compileStyles() (string, error) {
	tr, err := libsass.New(libsass.Options{
		OutputStyle:    libsass.ExpandedStyle,
		ImportResolver: s.scssImport,
	})
	if err != nil {
		return "", fmt.Errorf("init scss compiler: %w", err)
	}
	src, err := assets.FS.ReadFile("styles/main.scss")
	if err != nil {
		return "", err
	}
	entry := string(src)
	// Only import custom.scss when it exists; an empty resolved import is not
	// accepted by libsass.
	if s.Cfg.CustomSCSS == "" {
		entry = strings.Replace(entry, "@import \"custom\";\n", "", 1)
	} else if _, statErr := os.Stat(s.Cfg.CustomSCSS); statErr != nil {
		entry = strings.Replace(entry, "@import \"custom\";\n", "", 1)
	}
	res, err := tr.Execute(entry)
	if err != nil {
		return "", fmt.Errorf("compile styles: %w", err)
	}
	return hoistCSSImports(res.CSS), nil
}

// hoistCSSImports moves CSS @import rules (e.g. a web font @import written in
// custom.scss) to the top of the stylesheet, where browsers require them.
func hoistCSSImports(css string) string {
	var imports, rest []string
	for _, line := range strings.Split(css, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "@import ") {
			imports = append(imports, line)
		} else {
			rest = append(rest, line)
		}
	}
	if len(imports) == 0 {
		return css
	}
	return strings.Join(imports, "\n") + "\n" + strings.Join(rest, "\n")
}

// scssImport resolves imports for the embedded SCSS partials and custom.scss.
// It implements libsass.Options.ImportResolver.
func (s *Site) scssImport(url, prev string) (newURL, body string, resolved bool) {
	// Built-in partials (variables, mixins, base, callouts, theme).
	name := strings.TrimPrefix(strings.TrimPrefix(url, "./"), "/")
	for _, cand := range []string{name, name + ".scss", "_" + name + ".scss", "_" + name} {
		if b, err := assets.FS.ReadFile("styles/" + cand); err == nil {
			return cand, string(b), true
		}
	}

	custom := s.Cfg.CustomSCSS
	if custom == "" {
		return "", "", false
	}
	// The user entry file. A missing custom.scss resolves to an empty import so
	// the default build still works.
	if url == "custom" || url == "custom.scss" || url == "_custom.scss" {
		b, err := os.ReadFile(custom)
		if err != nil {
			if os.IsNotExist(err) {
				return "custom", "", true
			}
			return "", "", false
		}
		return custom, string(b), true
	}
	// Relative imports inside custom.scss (or files it imports).
	if filepath.IsAbs(prev) {
		dir := filepath.Dir(prev)
		for _, cand := range []string{url, url + ".scss", "_" + url + ".scss", "_" + url} {
			p := filepath.Join(dir, filepath.FromSlash(cand))
			if b, err := os.ReadFile(p); err == nil {
				return p, string(b), true
			}
		}
	}
	return "", "", false
}
