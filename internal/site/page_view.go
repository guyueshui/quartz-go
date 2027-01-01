package site

import (
	"net/url"
	"strings"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
)

func frontmatterDescription(doc *ofm.Doc) string {
	if doc == nil || doc.FrontMatter == nil {
		return ""
	}
	if v, ok := doc.FrontMatter["description"]; ok {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func (s *Site) pageTitle(title string) string {
	site := s.Cfg.Site.Title
	if title == "" {
		return site
	}
	if site == "" || title == site {
		return title
	}
	return title + " · " + site
}

// rootURL returns the relative URL prefix of the site root from a page
// ("./" for the root page, "../" one level down, ...).
func rootURL(pageSlug string) string {
	root := slug.PathToRoot(pageSlug)
	if root == "." {
		return "./"
	}
	if strings.HasSuffix(root, "/") {
		return root
	}
	return root + "/"
}

// baseHref returns the root-relative URL prefix of the deployed site, taken
// from the path portion of Site.BaseURL. It always starts and ends with "/";
// an empty or host-only BaseURL yields "/".
func (s *Site) baseHref() string {
	raw := strings.TrimSpace(s.Cfg.Site.BaseURL)
	if raw == "" {
		return "/"
	}
	prefix := raw
	if u, err := url.Parse(raw); err == nil {
		prefix = u.Path
	}
	prefix = strings.TrimSpace(prefix)
	if prefix == "" || prefix == "/" {
		return "/"
	}
	if !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix
}
