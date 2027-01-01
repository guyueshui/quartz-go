package site

import (
	"fmt"
	stdhtml "html"
	"html/template"
	"strings"

	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
	"github.com/yychi/quartz-go/internal/vault"
)

// pageJobs assembles PageData for every page type. Folder slugs are resolved
// first because listings and the explorer reference them. A note rendering
// failure aborts the build.
func (s *Site) pageJobs() ([]pageJob, error) {
	folders := s.synthesizeFolderSlugs()
	notes, err := s.notePageJobs()
	if err != nil {
		return nil, err
	}
	var jobs []pageJob
	jobs = append(jobs, notes...)
	jobs = append(jobs, s.folderPageJobs(folders)...)
	jobs = append(jobs, s.extraPageJobs()...)
	jobs = append(jobs, s.tagPageJobs()...)
	if s.RootIndex == nil {
		data := s.listingPageData("index", s.Cfg.Site.Title, s.listingHTML("index", "", s.Root.Children))
		jobs = append(jobs, pageJob{slug: "index", data: data})
	}
	jobs = append(jobs, pageJob{
		slug: "404",
		data: s.notFoundPageData(),
	})
	return jobs, nil
}

// notFoundPageData builds the 404 page. Its BaseHref lets the document be
// served from any URL depth while still resolving relative assets from the
// site root.
func (s *Site) notFoundPageData() *PageData {
	ui := s.ui()
	content := ui.NotFound + "\n<p><a class=\"internal internal-link\" href=\"./\">" +
		stdhtml.EscapeString(ui.BackHome) + "</a></p>\n"
	data := s.makePageData("404", "404", content, nil)
	data.BaseHref = s.baseHref()
	return data
}

// synthFolder is a folder without an index note, which gets a synthetic page.
type synthFolder struct {
	path string
	node *TreeNode
}

// synthesizeFolderSlugs assigns an index slug to every folder that has no
// index note and returns those folders in tree order.
func (s *Site) synthesizeFolderSlugs() []synthFolder {
	var synth []synthFolder
	var walk func(n *TreeNode, prefix string)
	walk = func(n *TreeNode, prefix string) {
		for _, c := range n.Children {
			if !c.IsFolder {
				continue
			}
			path := joinFolderPath(prefix, c.Name)
			if c.Slug == "" {
				c.Slug = folderSlug(path)
				synth = append(synth, synthFolder{path: path, node: c})
			}
			walk(c, path)
		}
	}
	walk(s.Root, "")
	return synth
}

// notePageJobs renders published notes, appending folder listings to index
// notes. A note rendering failure aborts the build rather than silently
// dropping the page.
func (s *Site) notePageJobs() ([]pageJob, error) {
	render := s.renderDocContent
	if s.renderNote != nil {
		render = s.renderNote
	}
	return s.buildNotePageJobs(render)
}

// buildNotePageJobs is notePageJobs with an injectable renderer so tests can
// exercise the error path.
func (s *Site) buildNotePageJobs(render func(*ofm.Doc, string) ([]byte, error)) ([]pageJob, error) {
	jobs := make([]pageJob, 0, len(s.Published))
	for _, doc := range s.Published {
		content, err := render(doc, doc.Slug)
		if err != nil {
			return nil, fmt.Errorf("render %s: %w", doc.RelPath, err)
		}
		htmlContent := string(content)
		listing := ""
		if strings.HasSuffix(doc.Slug, "/index") {
			if folder := findFolderNode(s.Root, doc.Slug); folder != nil {
				parentPath := strings.TrimSuffix(doc.Slug, "/index")
				listing = s.listingHTML(doc.Slug, parentPath, folder.Children)
			}
		}
		data := s.makePageData(doc.Slug, doc.Title, htmlContent, doc)
		if listing != "" {
			data.Layout = layoutListing
			data.Listing = template.HTML(listing)
		}
		jobs = append(jobs, pageJob{
			slug: doc.Slug,
			data: data,
		})
	}
	return jobs, nil
}

func (s *Site) folderPageJobs(folders []synthFolder) []pageJob {
	jobs := make([]pageJob, 0, len(folders))
	for _, f := range folders {
		title := s.ui().FolderTitle(f.path)
		data := s.listingPageData(f.node.Slug, title, s.listingHTML(f.node.Slug, f.path, f.node.Children))
		jobs = append(jobs, pageJob{slug: f.node.Slug, data: s.withPageTitle(data, title)})
	}
	return jobs
}

// listingPageData builds a generated page whose body is a listing. The page
// carries no markdown document, so its heading and breadcrumbs are filled in by
// withPageTitle.
func (s *Site) listingPageData(pageSlug, title, listing string) *PageData {
	data := s.makePageData(pageSlug, title, "", nil)
	data.Layout = layoutListing
	data.Listing = template.HTML(listing)
	return data
}

// withPageTitle applies the heading/breadcrumb overrides used by pages whose
// title does not come from markdown frontmatter.
func (s *Site) withPageTitle(data *PageData, title string) *PageData {
	data.ArticleTitle = title
	data.Breadcrumbs = s.breadcrumbs(data.CurrentSlug, title, nil)
	return data
}

func (s *Site) extraPageJobs() []pageJob {
	jobs := make([]pageJob, 0, len(s.ExtraPages))
	for _, ep := range s.ExtraPages {
		content, ok, err := s.renderExtraContent(ep)
		if err != nil {
			s.warnf("render %s: %v", ep.RelPath, err)
			continue
		}
		if !ok {
			continue
		}
		data := s.makePageData(ep.Slug, ep.Title, content, nil)
		data.Layout = layoutWidget
		jobs = append(jobs, pageJob{slug: ep.Slug, data: s.withPageTitle(data, ep.Title)})
	}
	return jobs
}

// renderExtraContent renders the body of a canvas/base page. ok is false for
// extra page kinds without a renderer.
func (s *Site) renderExtraContent(ep *ExtraPage) (content string, ok bool, err error) {
	switch ep.Kind {
	case vault.KindCanvas:
		content, err = s.renderCanvasPage(ep)
		return content, true, err
	case vault.KindBase:
		content, err = s.renderBasePage(ep)
		return content, true, err
	default:
		return "", false, nil
	}
}

func (s *Site) tagPageJobs() []pageJob {
	jobs := make([]pageJob, 0, len(s.TagOrder))
	for _, key := range s.TagOrder {
		g := s.Tags[key]
		ui := s.ui()
		title := ui.TagTitle(g.Name)
		data := s.listingPageData(g.Slug, title, s.docsListingHTML(g.Slug, g.Docs))
		// The heading carries the localized "Tag: x" prefix, while the last
		// breadcrumb stays the bare tag name.
		data.ArticleTitle = title
		data.Breadcrumbs = []CrumbView{
			{Name: ui.Home, Href: slug.PageHref(g.Slug, "index")},
			{Name: g.Name, Last: true},
		}
		jobs = append(jobs, pageJob{slug: g.Slug, data: data})
	}
	if data := s.tagIndexPageData(); data != nil {
		jobs = append(jobs, pageJob{slug: tagIndexSlug, data: data})
	}
	return jobs
}
