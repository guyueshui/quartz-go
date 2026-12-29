package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestShouldPublish(t *testing.T) {
	p := Publish{
		Default: "include",
		Exclude: []string{"__obex/**", "secret.md"},
		Rules: []PublishRule{
			{Field: "draft", Equals: true, Action: "exclude"},
			{Field: "dg-publish", Equals: true, Action: "include"},
		},
	}
	cases := []struct {
		rel  string
		fm   map[string]any
		want bool
	}{
		{"notes/a.md", nil, true},
		{"notes/b.md", map[string]any{"draft": true}, false},
		{"notes/c.md", map[string]any{"draft": false}, true},
		{"__obex/templater/x.md", nil, false},
		{"secret.md", nil, false},
		{"notes/d.md", map[string]any{"Draft": true}, false},
		{"notes/e.md", map[string]any{"dg-publish": true}, true},
		{"notes/f.md", map[string]any{"draft": true, "dg-publish": true}, false},
	}
	for _, c := range cases {
		if got := p.ShouldPublish(c.rel, c.fm); got != c.want {
			t.Errorf("ShouldPublish(%q,%v) = %v, want %v", c.rel, c.fm, got, c.want)
		}
	}
}

func TestShouldPublishWhitelist(t *testing.T) {
	p := Publish{Default: "include", Include: []string{"notes/**"}}
	if !p.ShouldPublish("notes/a.md", nil) {
		t.Error("notes/a.md should be included")
	}
	if p.ShouldPublish("other/a.md", nil) {
		t.Error("other/a.md should be excluded by whitelist")
	}
}

func TestExplorerShouldShow(t *testing.T) {
	e := Explorer{
		Include: []string{"notes/**", "assets/**"},
		Exclude: []string{"notes/private/**", "**/secret.md"},
	}
	cases := []struct {
		rel  string
		want bool
	}{
		{"notes/a.md", true},
		{"notes/private/x.md", false},
		{"notes/secret.md", false},
		{"assets/excalidraw/draw.md", true},
		{"other/a.md", false},
	}
	for _, c := range cases {
		if got := e.ShouldShow(c.rel); got != c.want {
			t.Errorf("ShouldShow(%q) = %v, want %v", c.rel, got, c.want)
		}
	}
	// A bare name matches the folder path itself; the site tree filter then
	// prunes the whole folder subtree.
	e2 := Explorer{Exclude: []string{"assets"}}
	if e2.ShouldShow("assets") {
		t.Error("assets folder should be hidden")
	}
	if !e2.ShouldShow("notes/a.md") {
		t.Error("unrelated notes should stay visible")
	}
	e3 := Explorer{Exclude: []string{"life/亲子"}}
	if e3.ShouldShow("life/亲子") {
		t.Error("Chinese folder pattern should match")
	}
}

func TestLoadCustomSCSSPath(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "quartz-go.yaml")
	if err := os.WriteFile(cfgPath, []byte("vault: ./vault\nout: ./public\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "custom.scss"); cfg.CustomSCSS != want {
		t.Errorf("CustomSCSS = %q, want %q", cfg.CustomSCSS, want)
	}
	if want := filepath.Join(dir, "static"); cfg.UserStatic != want {
		t.Errorf("UserStatic = %q, want %q", cfg.UserStatic, want)
	}
	if want := filepath.Join(dir, "custom-head.html"); cfg.CustomHead != want {
		t.Errorf("CustomHead = %q, want %q", cfg.CustomHead, want)
	}
}

func TestValidate(t *testing.T) {
	c := Default()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c.Publish.Rules = []PublishRule{{Field: "x", Equals: true, Action: "maybe"}}
	if err := c.Validate(); err == nil {
		t.Error("expected error for invalid action")
	}
}

func TestFooterSinceValidate(t *testing.T) {
	c := Default()
	c.Footer.Since = -1
	if err := c.Validate(); err == nil {
		t.Error("negative footer.since should be rejected")
	}
	c = Default()
	c.Footer.Since = time.Now().Year() + 1
	if err := c.Validate(); err == nil {
		t.Error("future footer.since should be rejected")
	}
	c = Default()
	c.Footer.Since = time.Now().Year()
	if err := c.Validate(); err != nil {
		t.Errorf("current year footer.since should be accepted: %v", err)
	}
}

func TestLoadResolvesPathsAgainstConfigDir(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "quartz-go.yaml")
	content := "vault: ./vault\nout: ../out\n"
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "vault"); cfg.Vault != want {
		t.Errorf("Vault = %q, want %q", cfg.Vault, want)
	}
	if want := filepath.Clean(filepath.Join(dir, "..", "out")); cfg.Out != want {
		t.Errorf("Out = %q, want %q", cfg.Out, want)
	}
}

func TestLoadEmptyVaultDefaultsToConfigDir(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "quartz-go.yaml")
	if err := os.WriteFile(cfgPath, []byte("vault: \"\"\nout: public\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Vault != dir {
		t.Errorf("Vault = %q, want config dir %q", cfg.Vault, dir)
	}
}

func TestLoadKeepsAbsolutePaths(t *testing.T) {
	dir := t.TempDir()
	absVault := filepath.Join(dir, "elsewhere", "vault")
	cfgPath := filepath.Join(dir, "quartz-go.yaml")
	content := "vault: " + absVault + "\nout: " + filepath.Join(dir, "elsewhere", "out") + "\n"
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Vault != absVault {
		t.Errorf("Vault = %q, want %q", cfg.Vault, absVault)
	}
}

func TestLoadRejectsUnknownField(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "quartz-go.yaml")
	if err := os.WriteFile(cfgPath, []byte("bogus: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(cfgPath); err == nil {
		t.Error("unknown YAML field should be rejected")
	}
}

func TestDefaultInvariants(t *testing.T) {
	c := Default()
	if c.Vault != "." || c.Out != "public" {
		t.Errorf("default Vault/Out = %q/%q", c.Vault, c.Out)
	}
	if c.CustomSCSS != "custom.scss" || c.CustomHead != "custom-head.html" || c.UserStatic != "static" {
		t.Errorf("default custom inputs = %q/%q/%q", c.CustomSCSS, c.CustomHead, c.UserStatic)
	}
	if c.Publish.Default != "include" || c.Markdown.RawHTML != "allow" {
		t.Errorf("default Publish.Default/Markdown.RawHTML = %q/%q", c.Publish.Default, c.Markdown.RawHTML)
	}
	if c.Dev.Port != 8080 || c.Dev.Host != "127.0.0.1" {
		t.Errorf("default Dev = %+v", c.Dev)
	}
	for name, on := range map[string]bool{
		"search": c.Features.SearchOn(), "graph": c.Features.GraphOn(),
		"spa": c.Features.SPAOn(), "math": c.Features.MathOn(),
		"mermaid": c.Features.MermaidOn(), "canvas": c.Features.CanvasOn(),
		"bases": c.Features.BasesOn(), "showTags": c.Graph.ShowTagsOn(),
	} {
		want := name != "canvas" && name != "bases"
		if on != want {
			t.Errorf("default feature %s = %v, want %v", name, on, want)
		}
	}
}

func TestValidateFillsEmptyDefaults(t *testing.T) {
	c := Default()
	c.Publish.Default = ""
	c.Markdown.RawHTML = ""
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Publish.Default != "include" {
		t.Errorf("Publish.Default = %q, want include", c.Publish.Default)
	}
	if c.Markdown.RawHTML != "allow" {
		t.Errorf("Markdown.RawHTML = %q, want allow", c.Markdown.RawHTML)
	}
}

func TestValidateRejectsEmptyRuleField(t *testing.T) {
	c := Default()
	c.Publish.Rules = []PublishRule{{Action: "include"}}
	if err := c.Validate(); err == nil {
		t.Error("publish rule without a field should be rejected")
	}
}

func TestShouldPublishRuleValueNormalization(t *testing.T) {
	p := Publish{
		Default: "include",
		Rules: []PublishRule{
			{Field: "draft", Equals: false, Action: "exclude"},
			{Field: "tags", Equals: []any{"a", "b"}, Action: "exclude"},
		},
	}
	cases := []struct {
		rel  string
		fm   map[string]any
		want bool
	}{
		{"a.md", map[string]any{"draft": "false"}, false}, // scalar/string normalization
		{"b.md", map[string]any{"draft": nil}, true},
		{"c.md", map[string]any{"TAGS": []any{"a", "b"}}, false},
		{"d.md", map[string]any{"tags": []any{"a", "c"}}, true},
	}
	for _, c := range cases {
		if got := p.ShouldPublish(c.rel, c.fm); got != c.want {
			t.Errorf("ShouldPublish(%q, %v) = %v, want %v", c.rel, c.fm, got, c.want)
		}
	}
}
