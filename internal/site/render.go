package site

import (
	"bytes"
	"fmt"
	stdhtml "html"
	"html/template"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yychi/quartz-go/internal/assets"
	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
	"github.com/yychi/quartz-go/internal/vault"
)

type LinkView struct {
	Title string
	Href  string
}

type BacklinkGroupView struct {
	Title string
	Href  string
	Items []string
}

type PageData struct {
	SiteTitle    string
	Description  string
	Lang         string
	Title        string
	ArticleTitle string
	CurrentSlug  string
	Content      template.HTML
	// Listing is folder/tag listing markup rendered after the article.
	Listing template.HTML
	// Layout selects the body wrapper used by the page template:
	// "" (article) is a markdown note, "listing" is a folder/tag page, and
	// "widget" is a non-article page such as Canvas or Bases.
	Layout      string
	Breadcrumbs []CrumbView
	Headings    []TOCItem
	Backlinks   []BacklinkGroupView
	Properties  []PropertyRow
	DateISO     string
	DateText    string
	ReadingTime int
	HasMeta     bool
	TreeHTML    template.HTML
	StaticURL   string
	RootURL     string
	HomeHref    string
	BaseHref    string
	ExtraHead   template.HTML
	Footer      template.HTML
	UseMath     bool
	UseMermaid  bool
	SPA         bool
	GraphOn     bool
	SearchOn    bool
}

const (
	layoutArticle = ""
	layoutListing = "listing"
	layoutWidget  = "widget"
)

type pageJob struct {
	slug string
	data *PageData
}

const notFoundHTML = "<h1>404</h1>\n<p>Page not found.</p>\n"

// renderedSite is the fully computed build output held in memory until every
// page, stylesheet and index has been produced successfully. Only then is the
// output directory touched, so a failed build keeps the previous site intact.
type renderedSite struct {
	jobs      []pageJob
	pages     [][]byte
	styles    string
	chromaCSS string
	graph     []byte
	search    []byte
}

func (s *Site) renderAndEmit(outDir string) error {
	tpl, err := template.New("quartz-go").ParseFS(assets.FS, "templates/*.html")
	if err != nil {
		return err
	}
	out, err := s.renderSite(tpl)
	if err != nil {
		return err
	}
	tEmit := time.Now()
	if err := s.emitSite(outDir, out); err != nil {
		return err
	}
	s.Stats.EmitDuration = time.Since(tEmit)
	return nil
}

// renderSite performs every fallible render/compile step without touching the
// output directory. Custom head/footer are loaded first because page data
// embeds them.
func (s *Site) renderSite(tpl *template.Template) (*renderedSite, error) {
	if err := s.loadSiteChrome(); err != nil {
		return nil, err
	}
	out := &renderedSite{}
	// The graph must be built before pages are rendered: canvas rendering
	// resolves links and appends extra edges as a side effect, which the
	// original pipeline did not include in graph.json.
	if s.Cfg.Features.GraphOn() {
		graph, err := s.graphJSON()
		if err != nil {
			return nil, err
		}
		out.graph = graph
	}
	if s.Cfg.Features.SearchOn() {
		search, err := s.searchIndexJSON()
		if err != nil {
			return nil, err
		}
		out.search = search
	}

	tRender := time.Now()
	jobs, err := s.pageJobs()
	if err != nil {
		return nil, err
	}
	pages, err := renderPageJobs(tpl, jobs)
	if err != nil {
		return nil, err
	}
	s.Stats.RenderDuration = time.Since(tRender)

	styles, err := s.compileStyles()
	if err != nil {
		return nil, err
	}
	chromaCSS, err := ofm.CodeCSS()
	if err != nil {
		return nil, err
	}
	out.jobs = jobs
	out.pages = pages
	out.styles = styles
	out.chromaCSS = chromaCSS
	return out, nil
}

// loadSiteChrome loads the optional custom head and builds the footer HTML.
func (s *Site) loadSiteChrome() error {
	s.extraHead = ""
	if s.Cfg.CustomHead != "" {
		head, err := readFileIfExists(s.Cfg.CustomHead)
		if err != nil {
			return fmt.Errorf("read custom head: %w", err)
		}
		s.extraHead = head
	}
	s.footerHTML = s.renderFooter()
	return nil
}

// emitSite replaces the output directory with the rendered site. It runs only
// after renderSite succeeded.
func (s *Site) emitSite(outDir string, out *renderedSite) error {
	if err := cleanOutDir(outDir, s.Cfg.Vault); err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	if err := writeStatic(outDir); err != nil {
		return err
	}
	if err := s.copyUserStatic(outDir); err != nil {
		return err
	}
	if err := writeStyles(outDir, out.styles, out.chromaCSS); err != nil {
		return err
	}
	// Useful when hosting on GitHub Pages so Jekyll does not touch the output.
	_ = writeFile(filepath.Join(outDir, ".nojekyll"), nil)
	if out.graph != nil {
		if err := writeFile(filepath.Join(outDir, "graph.json"), out.graph); err != nil {
			return err
		}
	}
	if out.search != nil {
		if err := writeFile(filepath.Join(outDir, "static", "contentIndex.json"), out.search); err != nil {
			return err
		}
	}
	if err := writePageJobs(outDir, out.jobs, out.pages); err != nil {
		return err
	}
	s.Stats.Pages = len(out.jobs)
	s.copyReferencedAssets(outDir)
	return nil
}

// readFileIfExists returns the file contents, or "" when the file is absent.
func readFileIfExists(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return string(b), nil
}

// writeStyles emits the compiled stylesheet next to the code theme.
func writeStyles(outDir, styles, chromaCSS string) error {
	if err := writeFile(filepath.Join(outDir, "static", "style.css"), []byte(styles)); err != nil {
		return err
	}
	return writeFile(filepath.Join(outDir, "static", "chroma.css"), []byte(chromaCSS))
}

// renderPageJobs executes the note template for every job in parallel and
// returns the rendered pages in job order.
func renderPageJobs(tpl *template.Template, jobs []pageJob) ([][]byte, error) {
	results := make([][]byte, len(jobs))
	errs := make([]error, len(jobs))
	sem := make(chan struct{}, workerCount())
	var wg sync.WaitGroup
	for i := range jobs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			var buf bytes.Buffer
			if err := tpl.ExecuteTemplate(&buf, "note.html", jobs[i].data); err != nil {
				errs[i] = err
				return
			}
			results[i] = buf.Bytes()
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return results, nil
}

func writePageJobs(outDir string, jobs []pageJob, results [][]byte) error {
	for i, j := range jobs {
		outFile := filepath.Join(outDir, filepath.FromSlash(j.slug+".html"))
		if err := writeFile(outFile, results[i]); err != nil {
			return err
		}
	}
	return nil
}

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
		data := s.makePageData("index", s.Cfg.Site.Title, "", nil)
		data.Layout = layoutListing
		data.Listing = template.HTML(s.listingHTML("index", "", s.Root.Children))
		jobs = append(jobs, pageJob{
			slug: "index",
			data: data,
		})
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
	data := s.makePageData("404", "404", notFoundHTML, nil)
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
		title := "Folder: " + f.path
		data := s.makePageData(f.node.Slug, title, "", nil)
		data.Layout = layoutListing
		data.Listing = template.HTML(s.listingHTML(f.node.Slug, f.path, f.node.Children))
		jobs = append(jobs, pageJob{slug: f.node.Slug, data: s.withPageTitle(data, title)})
	}
	return jobs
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
		title := "Tag: " + g.Name
		data := s.makePageData(g.Slug, title, "", nil)
		data.Layout = layoutListing
		data.Listing = template.HTML(s.docsListingHTML(g.Slug, g.Docs))
		data.ArticleTitle = title
		data.Breadcrumbs = []CrumbView{
			{Name: "Home", Href: slug.PageHref(g.Slug, "index")},
			{Name: g.Name, Last: true},
		}
		jobs = append(jobs, pageJob{slug: g.Slug, data: data})
	}
	if data := s.tagIndexPageData(); data != nil {
		jobs = append(jobs, pageJob{slug: tagIndexSlug, data: data})
	}
	return jobs
}

// copyReferencedAssets copies every attachment referenced by a page into the
// output tree.
func (s *Site) copyReferencedAssets(outDir string) {
	rels := make([]string, 0, len(s.ReferencedAssets))
	for rel := range s.ReferencedAssets {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	copied := 0
	for _, rel := range rels {
		f, ok := s.Assets[rel]
		if !ok {
			continue
		}
		if err := copyFile(f.AbsPath, filepath.Join(outDir, filepath.FromSlash(rel))); err != nil {
			s.warnf("copy asset %s: %v", rel, err)
			continue
		}
		copied++
	}
	s.Stats.AssetsCopied = copied
}

// renderDocContent renders a note's markdown for the page at pageSlug. When the
// bases feature is enabled, ```base code blocks embedded in the note render as
// live base views; otherwise they stay ordinary code blocks.
func (s *Site) renderDocContent(doc *ofm.Doc, pageSlug string) ([]byte, error) {
	if !s.Cfg.Features.BasesOn() {
		return s.Engine.RenderToBytes(doc.Source, doc.AST)
	}
	return s.Engine.RenderToBytesWithBaseHook(doc.Source, doc.AST, func(source string) string {
		return s.renderEmbeddedBase(pageSlug, source)
	})
}

// ------------------------------------------------------------- page data

func (s *Site) makePageData(pageSlug, pageTitle, htmlContent string, doc *ofm.Doc) *PageData {
	var headings []TOCItem
	var bl []BacklinkGroupView
	var props []PropertyRow
	articleTitle := ""
	useMath, useMermaid := false, false
	desc := s.Cfg.Site.Description
	if doc != nil {
		headings = tocItems(doc)
		useMath = s.useMath[doc]
		useMermaid = s.useMermaid[doc]
		bl = s.backlinksView(pageSlug, doc)
		props = s.properties(pageSlug, doc)
		articleTitle = frontmatterTitle(doc)
		if d := frontmatterDescription(doc); d != "" {
			desc = d
		}
	}
	if strings.HasPrefix(pageSlug, "tags/") {
		articleTitle = pageTitle
	}
	iso, dateText, minutes, hasMeta := s.contentMeta(doc)
	graphOn := s.Cfg.Features.GraphOn() && doc != nil
	return &PageData{
		SiteTitle:    s.Cfg.Site.Title,
		Description:  desc,
		Lang:         s.Cfg.Site.Lang,
		Title:        s.pageTitle(pageTitle),
		ArticleTitle: articleTitle,
		CurrentSlug:  pageSlug,
		Content:      template.HTML(htmlContent),
		Breadcrumbs:  s.breadcrumbs(pageSlug, articleTitle, doc),
		Headings:     headings,
		Backlinks:    bl,
		Properties:   props,
		DateISO:      iso,
		DateText:     dateText,
		ReadingTime:  minutes,
		HasMeta:      hasMeta,
		TreeHTML:     template.HTML(s.treeHTML(pageSlug)),
		StaticURL:    rootURL(pageSlug) + "static/",
		RootURL:      rootURL(pageSlug),
		HomeHref:     slug.PageHref(pageSlug, "index"),
		ExtraHead:    template.HTML(s.extraHead),
		Footer:       template.HTML(s.footerHTML),
		UseMath:      useMath,
		UseMermaid:   useMermaid,
		SPA:          s.Cfg.Features.SPAOn(),
		GraphOn:      graphOn,
		SearchOn:     s.Cfg.Features.SearchOn(),
	}
}

// frontmatterTitle returns the explicit frontmatter title (Quartz only shows
// the .article-title heading when frontmatter provides a title).
func frontmatterTitle(doc *ofm.Doc) string {
	if doc == nil || doc.FrontMatter == nil {
		return ""
	}
	if v, ok := doc.FrontMatter["title"]; ok {
		if s, ok := v.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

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

func (s *Site) backlinksView(currentSlug string, doc *ofm.Doc) []BacklinkGroupView {
	entries := s.Backlinks[doc]
	if len(entries) == 0 {
		return nil
	}
	type grp struct {
		src   *ofm.Doc
		items []string
		seen  map[string]bool
	}
	bySrc := map[*ofm.Doc]*grp{}
	var order []*grp
	for _, e := range entries {
		g := bySrc[e.Source]
		if g == nil {
			g = &grp{src: e.Source, seen: map[string]bool{}}
			bySrc[e.Source] = g
			order = append(order, g)
		}
		sn := strings.TrimSpace(e.Snippet)
		if sn == "" {
			sn = "(no context)"
		}
		if !g.seen[sn] {
			g.seen[sn] = true
			g.items = append(g.items, sn)
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		li, lj := strings.ToLower(order[i].src.Title), strings.ToLower(order[j].src.Title)
		if li != lj {
			return li < lj
		}
		return order[i].src.RelPath < order[j].src.RelPath
	})
	out := make([]BacklinkGroupView, 0, len(order))
	for _, g := range order {
		out = append(out, BacklinkGroupView{
			Title: g.src.Title,
			Href:  slug.PageHref(currentSlug, g.src.Slug),
			Items: g.items,
		})
	}
	return out
}

// treeHTML renders the explorer once per page depth; pages at the same depth
// share identical relative links (the active item is marked by app.js).
func (s *Site) treeHTML(pageSlug string) string {
	key := slug.PathToRoot(pageSlug)
	if s.treeCache == nil {
		s.treeCache = map[string]string{}
	}
	if h, ok := s.treeCache[key]; ok {
		return h
	}
	h := buildTreeHTML(s.explorerRoot, pageSlug)
	if s.explorerRoot == nil {
		h = buildTreeHTML(s.Root, pageSlug)
	}
	s.treeCache[key] = h
	return h
}

const folderChevronSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="12" height="12" viewBox="5 8 14 8" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="svg-icon right-triangle"><polyline points="6 9 12 15 18 9"></polyline></svg>`

// joinFolderPath joins a folder prefix and child name into a slash-separated
// folder path.
func joinFolderPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "/" + name
}

// folderSlug returns the index slug for a folder path.
func folderSlug(path string) string {
	if path == "" {
		return "index"
	}
	return path + "/index"
}

func buildTreeHTML(root *TreeNode, currentSlug string) string {
	if root == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<ul class="explorer-ul nav-files-container overflow">`)
	var walk func(n *TreeNode, prefix string)
	walk = func(n *TreeNode, prefix string) {
		for _, c := range n.Children {
			if c.IsFolder {
				path := joinFolderPath(prefix, c.Name)
				slugTarget := c.Slug
				if slugTarget == "" {
					slugTarget = folderSlug(path)
				}
				b.WriteString(`<li class="tree-item nav-folder">`)
				b.WriteString(`<div class="folder-container nav-folder-title tree-item-self is-clickable mod-collapsible" data-folderpath="`)
				b.WriteString(stdhtml.EscapeString(path))
				b.WriteString(`"><div class="folder-icon tree-item-icon collapse-icon">`)
				b.WriteString(folderChevronSVG)
				b.WriteString(`</div><div><a class="folder-title" data-for="`)
				b.WriteString(stdhtml.EscapeString(slugTarget))
				b.WriteString(`" href="`)
				b.WriteString(stdhtml.EscapeString(slug.PageHref(currentSlug, slugTarget)))
				b.WriteString(`">`)
				b.WriteString(stdhtml.EscapeString(c.Name))
				b.WriteString(`</a></div></div><div class="folder-outer"><ul class="content tree-item-children nav-folder-children">`)
				walk(c, path)
				b.WriteString(`</ul></div></li>`)
				continue
			}
			b.WriteString(`<li class="tree-item nav-file"><a class="nav-file-title tree-item-self tappable is-clickable" data-for="`)
			b.WriteString(stdhtml.EscapeString(c.Slug))
			b.WriteString(`" href="`)
			b.WriteString(stdhtml.EscapeString(slug.PageHref(currentSlug, c.Slug)))
			b.WriteString(`"><span class="tree-item-inner nav-file-title-content">`)
			b.WriteString(stdhtml.EscapeString(c.Name))
			b.WriteString(`</span></a></li>`)
		}
	}
	walk(root, "")
	b.WriteString(`</ul>`)
	return b.String()
}

// allFolders returns every folder node (path, node) in tree order.
type folderInfo struct {
	Path string
	Node *TreeNode
}

func findFolderNode(root *TreeNode, pageSlug string) *TreeNode {
	var found *TreeNode
	var walk func(n *TreeNode)
	walk = func(n *TreeNode) {
		if found != nil {
			return
		}
		if n.IsFolder && n.Slug != "" && n.Slug == pageSlug {
			found = n
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	if root != nil {
		walk(root)
	}
	return found
}

// ------------------------------------------------------------- listings

type listEntry struct {
	title    string
	slug     string
	doc      *ofm.Doc
	relPath  string // vault-relative path (folder path or extra page path)
	isFolder bool
}

func (s *Site) listingHTML(currentSlug, parentPath string, children []*TreeNode) string {
	if len(children) == 0 {
		return ""
	}
	var entries []listEntry
	for _, c := range children {
		if c.IsFolder {
			path := joinFolderPath(parentPath, c.Name)
			slugTarget := c.Slug
			if slugTarget == "" {
				slugTarget = folderSlug(path)
			}
			title := c.Name
			if c.IndexDoc != nil && c.IndexDoc.Title != "" {
				title = c.IndexDoc.Title
			}
			entries = append(entries, listEntry{title: title, slug: slugTarget, doc: c.IndexDoc, relPath: path, isFolder: true})
			continue
		}
		if c.Doc != nil {
			entries = append(entries, listEntry{title: c.Doc.Title, slug: c.Doc.Slug, doc: c.Doc})
		} else if c.Extra != nil {
			entries = append(entries, listEntry{title: c.Extra.Title, slug: c.Extra.Slug, relPath: c.RelPath})
		}
	}
	n := len(entries)
	label := fmt.Sprintf("%d items under this folder.", n)
	if n == 1 {
		label = "1 item under this folder."
	}
	return s.renderListing(currentSlug, label, entries)
}

func (s *Site) docsListingHTML(currentSlug string, docs []*ofm.Doc) string {
	if len(docs) == 0 {
		return ""
	}
	entries := make([]listEntry, len(docs))
	for i, d := range docs {
		entries[i] = listEntry{title: d.Title, slug: d.Slug, doc: d, relPath: d.RelPath}
	}
	label := fmt.Sprintf("%d items with this tag.", len(entries))
	if len(entries) == 1 {
		label = "1 item with this tag."
	}
	return s.renderListing(currentSlug, label, entries)
}

// renderListing wraps the shared listing markup around a count label and its
// entries.
func (s *Site) renderListing(currentSlug, label string, entries []listEntry) string {
	var b strings.Builder
	b.WriteString(`<div class="page-listing"><p>`)
	b.WriteString(label)
	b.WriteString(`</p><div><ul class="section-ul">`)
	for _, e := range entries {
		s.writeListingDoc(&b, currentSlug, e)
	}
	b.WriteString(`</ul></div></div>`)
	return b.String()
}

func (s *Site) writeListingDoc(b *strings.Builder, currentSlug string, e listEntry) {
	b.WriteString(`<li class="section-li"><div class="section"><p class="meta">`)
	if t, ok := s.listingDate(e); ok {
		iso, display := noteDateStrings(t)
		b.WriteString(`<time datetime="`)
		b.WriteString(iso)
		b.WriteString(`">`)
		b.WriteString(display)
		b.WriteString(`</time>`)
	}
	b.WriteString(`</p><div class="desc"><h3><a class="internal internal-link" href="`)
	b.WriteString(stdhtml.EscapeString(slug.PageHref(currentSlug, e.slug)))
	b.WriteString(`">`)
	b.WriteString(stdhtml.EscapeString(e.title))
	b.WriteString(`</a></h3></div>`)
	if e.doc != nil && len(e.doc.Tags) > 0 {
		b.WriteString(`<ul class="tags">`)
		for _, t := range e.doc.Tags {
			b.WriteString(`<li><a class="internal internal-link tag-link" href="`)
			b.WriteString(stdhtml.EscapeString(slug.PageHref(currentSlug, "tags/"+slug.TagSlug(t))))
			b.WriteString(`">`)
			b.WriteString(stdhtml.EscapeString(t))
			b.WriteString(`</a></li>`)
		}
		b.WriteString(`</ul>`)
	}
	b.WriteString(`</div></li>`)
}

// listingDate returns the date for a listing entry. Folder entries without an
// index note have no document of their own; matching Quartz's folder pages,
// they take the most recent date of the notes inside them.
func (s *Site) listingDate(e listEntry) (time.Time, bool) {
	if e.doc != nil {
		return s.noteDate(e.doc)
	}
	if e.isFolder && e.relPath != "" {
		return s.latestFolderDate(e.relPath)
	}
	if e.relPath != "" {
		if t, ok := s.GitTimes[e.relPath]; ok {
			return t, true
		}
		if t, ok := s.FileTimes[e.relPath]; ok {
			return t, true
		}
	}
	return time.Time{}, false
}

func (s *Site) latestFolderDate(folder string) (time.Time, bool) {
	prefix := strings.TrimSuffix(filepath.ToSlash(folder), "/") + "/"
	var latest time.Time
	for _, doc := range s.Published {
		if !strings.HasPrefix(doc.RelPath, prefix) {
			continue
		}
		if t, ok := s.noteDate(doc); ok && t.After(latest) {
			latest = t
		}
	}
	if latest.IsZero() {
		for rel, t := range s.GitTimes {
			if strings.HasPrefix(rel, prefix) && t.After(latest) {
				latest = t
			}
		}
	}
	if latest.IsZero() {
		for rel, t := range s.FileTimes {
			if strings.HasPrefix(rel, prefix) && t.After(latest) {
				latest = t
			}
		}
	}
	if latest.IsZero() {
		return time.Time{}, false
	}
	return latest, true
}

// ------------------------------------------------------------- filesystem

func cleanOutDir(outDir, vaultRoot string) error {
	oa, err := filepath.Abs(outDir)
	if err != nil {
		return err
	}
	va, err := filepath.Abs(vaultRoot)
	if err != nil {
		return err
	}
	if oa == "/" || oa == va {
		return errOutDir(oa)
	}
	if strings.HasPrefix(va, oa+string(filepath.Separator)) {
		return errOutDir(oa)
	}
	if err := os.RemoveAll(oa); err != nil {
		return err
	}
	return nil
}

type outDirError string

func (e outDirError) Error() string { return "refusing to use unsafe output directory: " + string(e) }

func errOutDir(p string) error { return outDirError(p) }

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func writeStatic(outDir string) error {
	return fs.WalkDir(assets.FS, "static", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := assets.FS.ReadFile(p)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(p, "static/")
		return writeFile(filepath.Join(outDir, "static", filepath.FromSlash(rel)), b)
	})
}
