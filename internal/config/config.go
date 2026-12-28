// Package config loads quartz-go.yaml and exposes the resolved build settings.
package config

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/yychi/quartz-go/internal/glob"
)

// DefaultIgnore is always excluded from scanning in addition to user patterns.
var DefaultIgnore = []string{
	".git", ".obsidian", ".trash", "node_modules", ".quartz-go-cache",
	".DS_Store", "__pycache__",
}

type Site struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	BaseURL     string `yaml:"baseUrl"`
	Lang        string `yaml:"lang"`
	Author      string `yaml:"author"`
}

// PublishRule decides publish status from one frontmatter field.
// The first matching rule wins. Action is "include" or "exclude".
type PublishRule struct {
	Field  string `yaml:"field"`
	Equals any    `yaml:"equals"`
	Action string `yaml:"action"`
}

// Publish controls which notes end up on the website.
type Publish struct {
	Default string        `yaml:"default"` // include | exclude
	Include []string      `yaml:"include"` // if non-empty, path must match one
	Exclude []string      `yaml:"exclude"`
	Rules   []PublishRule `yaml:"rules"`
}

type Markdown struct {
	// StrictLineBreaks overrides Obsidian's setting when non-nil.
	// true  = CommonMark: a single newline is a space
	// false = a single newline renders as <br>
	StrictLineBreaks *bool `yaml:"strictLineBreaks"`
	// RawHTML: "allow" (default, like Obsidian) or "escape".
	RawHTML string `yaml:"rawHtml"`
}

type Features struct {
	Search  *bool `yaml:"search"`
	Graph   *bool `yaml:"graph"`
	SPA     *bool `yaml:"spa"`
	Math    *bool `yaml:"math"`
	Mermaid *bool `yaml:"mermaid"`
	Canvas  *bool `yaml:"canvas"`
	Bases   *bool `yaml:"bases"`
}

// Graph controls graph-specific options, mirroring Quartz's Graph component
// options showTags / removeTags.
type Graph struct {
	ShowTags   *bool    `yaml:"showTags"`
	RemoveTags []string `yaml:"removeTags"`
}

// Explorer filters the explorer sidebar only (Quartz Explorer filterFn). Pages,
// search, graph and attachments are unaffected. Patterns follow the same glob
// dialect as publish: a pattern containing "/" matches the vault-relative path,
// otherwise it matches the base name at any depth.
type Explorer struct {
	Include []string `yaml:"include"` // if non-empty, path must match one
	Exclude []string `yaml:"exclude"`
}

func boolPtr(v bool) *bool { return &v }

type Dev struct {
	Port int    `yaml:"port"`
	Host string `yaml:"host"`
}

type Config struct {
	Site  Site   `yaml:"site"`
	Vault string `yaml:"vault"`
	Out   string `yaml:"out"`
	// CustomSCSS is the user SCSS file compiled together with the built-in
	// styles. It is a fixed convention (custom.scss next to the config file, or
	// in the working directory when no config file is used) and is not set from
	// YAML.
	CustomSCSS string `yaml:"-"`
	// CustomHead is an optional HTML fragment (custom-head.html next to the
	// config file, or in the working directory when no config file is used)
	// injected verbatim into every page's <head>. It is not set from YAML.
	CustomHead string `yaml:"-"`
	// UserStatic is an optional directory (static/ next to the config file, or
	// in the working directory without a config) copied into public/static after
	// the built-in assets. It is not set from YAML.
	UserStatic string   `yaml:"-"`
	Ignore     []string `yaml:"ignore"`
	Publish    Publish  `yaml:"publish"`
	Markdown   Markdown `yaml:"markdown"`
	Features   Features `yaml:"features"`
	Graph      Graph    `yaml:"graph"`
	Explorer   Explorer `yaml:"explorer"`
	Footer     Footer   `yaml:"footer"`
	Dev        Dev      `yaml:"dev"`
}

// Footer controls the site footer rendered at the bottom of every page.
type Footer struct {
	// Since is the site's start year. When zero it is treated as unset.
	Since int `yaml:"since"`
	// Content is an optional HTML fragment (placeholders: {since}, {year},
	// {years}). When empty, a footer showing "© since - year" is used if
	// Since is set; otherwise the built-in quartz-go footer is kept.
	Content string `yaml:"content"`
}

// Default returns the built-in configuration.
func Default() *Config {
	return &Config{
		Site: Site{
			Title: "Notes",
			Lang:  "en",
		},
		Vault:      ".",
		Out:        "public",
		CustomSCSS: "custom.scss",
		CustomHead: "custom-head.html",
		UserStatic: "static",
		Publish: Publish{
			Default: "include",
		},
		Markdown: Markdown{
			RawHTML: "allow",
		},
		Features: Features{
			Search:  boolPtr(true),
			Graph:   boolPtr(true),
			SPA:     boolPtr(true),
			Math:    boolPtr(true),
			Mermaid: boolPtr(true),
		},
		Graph: Graph{ShowTags: boolPtr(true)},
		Dev:   Dev{Port: 8080, Host: "127.0.0.1"},
	}
}

// Load reads a YAML config on top of Default(). Unknown fields are errors.
func Load(file string) (*Config, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	cfg := Default()
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate %s: %w", file, err)
	}
	cfg.resolvePaths(filepath.Dir(file))
	return cfg, nil
}

func (c *Config) resolvePaths(base string) {
	if c.Vault != "" && !filepath.IsAbs(c.Vault) {
		c.Vault = filepath.Clean(filepath.Join(base, c.Vault))
	}
	if c.Out != "" && !filepath.IsAbs(c.Out) {
		c.Out = filepath.Clean(filepath.Join(base, c.Out))
	}
	if c.CustomSCSS != "" && !filepath.IsAbs(c.CustomSCSS) {
		c.CustomSCSS = filepath.Clean(filepath.Join(base, c.CustomSCSS))
	}
	if c.CustomHead != "" && !filepath.IsAbs(c.CustomHead) {
		c.CustomHead = filepath.Clean(filepath.Join(base, c.CustomHead))
	}
	if c.UserStatic != "" && !filepath.IsAbs(c.UserStatic) {
		c.UserStatic = filepath.Clean(filepath.Join(base, c.UserStatic))
	}
	if c.Vault == "" {
		c.Vault = base
	}
}

// Validate checks enum-like fields and basic consistency.
func (c *Config) Validate() error {
	switch c.Publish.Default {
	case "", "include", "exclude":
	default:
		return fmt.Errorf("publish.default must be include or exclude, got %q", c.Publish.Default)
	}
	if c.Publish.Default == "" {
		c.Publish.Default = "include"
	}
	for i, r := range c.Publish.Rules {
		switch r.Action {
		case "include", "exclude":
		default:
			return fmt.Errorf("publish.rules[%d].action must be include or exclude, got %q", i, r.Action)
		}
		if r.Field == "" {
			return fmt.Errorf("publish.rules[%d].field is empty", i)
		}
	}
	switch c.Markdown.RawHTML {
	case "", "allow", "escape":
	default:
		return fmt.Errorf("markdown.rawHtml must be allow or escape, got %q", c.Markdown.RawHTML)
	}
	if c.Markdown.RawHTML == "" {
		c.Markdown.RawHTML = "allow"
	}
	if c.Footer.Since < 0 || c.Footer.Since > time.Now().Year() {
		return fmt.Errorf("footer.since must be between 0 and %d, got %d", time.Now().Year(), c.Footer.Since)
	}
	return nil
}

// Feature accessors with defaults.
func (f Features) SearchOn() bool  { return f.Search == nil || *f.Search }
func (f Features) GraphOn() bool   { return f.Graph == nil || *f.Graph }
func (f Features) SPAOn() bool     { return f.SPA == nil || *f.SPA }
func (f Features) MathOn() bool    { return f.Math == nil || *f.Math }
func (f Features) MermaidOn() bool { return f.Mermaid == nil || *f.Mermaid }
func (f Features) CanvasOn() bool  { return f.Canvas != nil && *f.Canvas }
func (f Features) BasesOn() bool   { return f.Bases != nil && *f.Bases }

// ShowTagsOn reports whether tags become nodes in the graph (Quartz default: true).
func (g Graph) ShowTagsOn() bool { return g.ShowTags == nil || *g.ShowTags }

// ShouldPublish evaluates path globs then frontmatter rules.
// Order: include globs (whitelist) -> exclude globs -> frontmatter rules (first match) -> default.
func (p Publish) ShouldPublish(rel string, fm map[string]any) bool {
	rel = strings.TrimPrefix(path.Clean(rel), "./")
	if len(p.Include) > 0 && !matchAny(p.Include, rel) {
		return false
	}
	if matchAny(p.Exclude, rel) {
		return false
	}
	for _, r := range p.Rules {
		if v, ok := lookupFM(fm, r.Field); ok && valuesEqual(v, r.Equals) {
			return r.Action == "include"
		}
	}
	return p.Default != "exclude"
}

// ShouldShow reports whether a vault-relative path (a note/extra page path or a
// folder directory path) should appear in the explorer sidebar.
func (e Explorer) ShouldShow(rel string) bool {
	rel = strings.TrimPrefix(path.Clean(rel), "./")
	if len(e.Include) > 0 && !matchAny(e.Include, rel) {
		return false
	}
	return !matchAny(e.Exclude, rel)
}

func matchAny(patterns []string, rel string) bool {
	base := path.Base(rel)
	for _, raw := range patterns {
		p := strings.TrimSuffix(strings.TrimSpace(raw), "/")
		if p == "" {
			continue
		}
		if strings.Contains(p, "/") {
			if glob.Match(p, rel) {
				return true
			}
		} else if glob.Match(p, base) {
			return true
		}
	}
	return false
}

func lookupFM(fm map[string]any, field string) (any, bool) {
	if fm == nil {
		return nil, false
	}
	if v, ok := fm[field]; ok {
		return v, true
	}
	// Property names are matched case-insensitively, like Obsidian does.
	for k, v := range fm {
		if strings.EqualFold(k, field) {
			return v, true
		}
	}
	return nil, false
}

func valuesEqual(a, b any) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	na, nb := normalize(a), normalize(b)
	return na == nb
}

func normalize(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case string:
		return x
	case []any:
		parts := make([]string, 0, len(x))
		for _, e := range x {
			parts = append(parts, normalize(e))
		}
		return strings.Join(parts, ",")
	default:
		return fmt.Sprint(x)
	}
}
