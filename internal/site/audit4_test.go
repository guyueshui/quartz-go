package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yychi/quartz-go/internal/config"
)

func TestNotFoundBaseHref(t *testing.T) {
	vault := t.TempDir()
	writeFiles(t, vault, map[string]string{"index.md": "# Home\n"})
	cases := []struct {
		name string
		base string
		want string
	}{
		{"url with path", "https://example.com/learn2live", "/learn2live/"},
		{"unset", "", "/"},
		{"path only", "/learn2live", "/learn2live/"},
		{"trailing slash", "https://example.com/learn2live/", "/learn2live/"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out")
			cfg := config.Default()
			cfg.Vault = vault
			cfg.Out = out
			cfg.Site.BaseURL = tc.base
			if _, err := Build(cfg, out); err != nil {
				t.Fatal(err)
			}
			notFound, err := os.ReadFile(filepath.Join(out, "404.html"))
			if err != nil {
				t.Fatal(err)
			}
			wantTag := `<base href="` + tc.want + `">`
			if !strings.Contains(string(notFound), wantTag) {
				t.Errorf("404.html missing %q", wantTag)
			}
			index, err := os.ReadFile(filepath.Join(out, "index.html"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(index), "<base") {
				t.Error("index.html must not contain a <base> element")
			}
		})
	}
}
