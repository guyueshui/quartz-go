package site

import (
	"bytes"
	"fmt"
	stdhtml "html"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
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
	Breadcrumbs  []CrumbView
	Headings     []TOCItem
	Backlinks    []BacklinkGroupView
	Properties   []PropertyRow
	DateISO      string
	DateText     string
	ReadingTime  int
	HasMeta      bool
	TreeHTML     template.HTML
	StaticURL    string
	RootURL      string
	HomeHref     string
	ExtraHead    template.HTML
	Footer       template.HTML
	UseMath      bool
	UseMermaid   bool
	SPA          bool
	GraphOn      bool
	SearchOn     bool
}

type pageJob struct {
	slug string
	data *PageData
}

func (s *Site) renderAndEmit(outDir string) error {
	tpl, err := template.New("quartz-go").ParseFS(assets.FS, "templates/*.html")
	if err != nil {
		return err
	}
	s.extraHead = ""
	if s.Cfg.CustomHead != "" {
		if b, err := os.ReadFile(s.Cfg.CustomHead); err != nil {
			if !os.IsNotExist(err) {
				return fmt.Errorf("read custom head: %w", err)
			}
		} else {
			s.extraHead = string(b)
		}
	}
	s.footerHTML = s.renderFooter()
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
	styles, err := s.compileStyles()
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(outDir, "static", "style.css"), []byte(styles)); err != nil {
		return err
	}
	css, err := ofm.CodeCSS()
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(outDir, "static", "chroma.css"), []byte(css)); err != nil {
		return err
	}
	// Useful when hosting on GitHub Pages so Jekyll does not touch the output.
	_ = writeFile(filepath.Join(outDir, ".nojekyll"), nil)

	if s.Cfg.Features.GraphOn() {
		if err := s.writeGraph(outDir); err != nil {
			return err
		}
	}
	if s.Cfg.Features.SearchOn() {
		if err := s.writeSearchIndex(outDir); err != nil {
			return err
		}
	}

	tRender := time.Now()
	var jobs []pageJob

	// Every folder gets a page, like Quartz's FolderPage emitter.
	var synthFolders []*TreeNode
	var synthPaths []string
	var walkFolders func(n *TreeNode, prefix string)
	walkFolders = func(n *TreeNode, prefix string) {
		for _, c := range n.Children {
			if !c.IsFolder {
				continue
			}
			path := c.Name
			if prefix != "" {
				path = prefix + "/" + c.Name
			}
			if c.Slug == "" {
				c.Slug = folderSlug(path)
				synthFolders = append(synthFolders, c)
				synthPaths = append(synthPaths, path)
			}
			walkFolders(c, path)
		}
	}
	walkFolders(s.Root, "")

	for _, doc := range s.Published {
		content, err := s.renderDocContent(doc, doc.Slug)
		if err != nil {
			s.warnf("render %s: %v", doc.RelPath, err)
			continue
		}
		htmlContent := string(content)
		if strings.HasSuffix(doc.Slug, "/index") {
			if folder := findFolderNode(s.Root, doc.Slug); folder != nil {
				parentPath := strings.TrimSuffix(doc.Slug, "/index")
				htmlContent += "\n" + s.listingHTML(doc.Slug, parentPath, folder.Children)
			}
		}
		jobs = append(jobs, pageJob{
			slug: doc.Slug,
			data: s.makePageData(doc.Slug, doc.Title, htmlContent, doc),
		})
	}

	for i, node := range synthFolders {
		path := synthPaths[i]
		title := "Folder: " + path
		data := s.makePageData(node.Slug, title, s.listingHTML(node.Slug, path, node.Children), nil)
		data.ArticleTitle = title
		data.Breadcrumbs = s.breadcrumbs(node.Slug, title, nil)
		jobs = append(jobs, pageJob{slug: node.Slug, data: data})
	}

	// Optional canvas/base pages.
	for _, ep := range s.ExtraPages {
		var content string
		var err error
		switch ep.Kind {
		case vault.KindCanvas:
			content, err = s.renderCanvasPage(ep)
		case vault.KindBase:
			content, err = s.renderBasePage(ep)
		default:
			continue
		}
		if err != nil {
			s.warnf("render %s: %v", ep.RelPath, err)
			continue
		}
		data := s.makePageData(ep.Slug, ep.Title, content, nil)
		data.ArticleTitle = ep.Title
		data.Breadcrumbs = s.breadcrumbs(ep.Slug, ep.Title, nil)
		jobs = append(jobs, pageJob{slug: ep.Slug, data: data})
	}

	// Tag pages.
	for _, key := range s.TagOrder {
		g := s.Tags[key]
		content := s.docsListingHTML(g.Slug, g.Docs)
		data := s.makePageData(g.Slug, "Tag: "+g.Name, content, nil)
		data.ArticleTitle = "Tag: " + g.Name
		data.Breadcrumbs = []CrumbView{
			{Name: "Home", Href: slug.PageHref(g.Slug, "index")},
			{Name: g.Name, Last: true},
		}
		jobs = append(jobs, pageJob{slug: g.Slug, data: data})
	}

	// Home page when there is no index.md yet.
	if s.RootIndex == nil {
		content := s.listingHTML("index", "", s.Root.Children)
		jobs = append(jobs, pageJob{
			slug: "index",
			data: s.makePageData("index", s.Cfg.Site.Title, content, nil),
		})
	}

	// 404 page.
	jobs = append(jobs, pageJob{
		slug: "404",
		data: s.makePageData("404", "404", "<h1>404</h1>\n<p>Page not found.</p>\n", nil),
	})

	// Render pages in parallel.
	results := make([][]byte, len(jobs))
	errs := make([]error, len(jobs))
	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	sem := make(chan struct{}, workers)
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
			return err
		}
	}
	s.Stats.RenderDuration = time.Since(tRender)

	tEmit := time.Now()
	for i, j := range jobs {
		outFile := filepath.Join(outDir, filepath.FromSlash(j.slug+".html"))
		if err := writeFile(outFile, results[i]); err != nil {
			return err
		}
	}
	s.Stats.Pages = len(jobs)

	// Copy referenced attachments.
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
	s.Stats.EmitDuration = time.Since(tEmit)
	return nil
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
	var articleTitle string
	var crumbs []CrumbView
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
		if s.Cfg.Features.SearchOn() {
			// search index is written separately
		}
	}
	if strings.HasPrefix(pageSlug, "tags/") {
		articleTitle = pageTitle
	}
	crumbs = s.breadcrumbs(pageSlug, articleTitle, doc)
	iso, dateText, minutes, hasMeta := contentMeta(doc)
	graphOn := s.Cfg.Features.GraphOn() && doc != nil
	return &PageData{
		SiteTitle:    s.Cfg.Site.Title,
		Description:  desc,
		Lang:         s.Cfg.Site.Lang,
		Title:        s.pageTitle(pageTitle),
		ArticleTitle: articleTitle,
		CurrentSlug:  pageSlug,
		Content:      template.HTML(htmlContent),
		Breadcrumbs:  crumbs,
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
				path := c.Name
				if prefix != "" {
					path = prefix + "/" + c.Name
				}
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
	title string
	slug  string
	doc   *ofm.Doc
}

func (s *Site) listingHTML(currentSlug, parentPath string, children []*TreeNode) string {
	if len(children) == 0 {
		return ""
	}
	var entries []listEntry
	for _, c := range children {
		if c.IsFolder {
			path := c.Name
			if parentPath != "" {
				path = parentPath + "/" + c.Name
			}
			es := c.Slug
			if es == "" {
				es = folderSlug(path)
			}
			title := c.Name
			if c.IndexDoc != nil && c.IndexDoc.Title != "" {
				title = c.IndexDoc.Title
			}
			entries = append(entries, listEntry{title: title, slug: es, doc: c.IndexDoc})
			continue
		}
		if c.Doc != nil {
			entries = append(entries, listEntry{title: c.Doc.Title, slug: c.Doc.Slug, doc: c.Doc})
		} else if c.Extra != nil {
			entries = append(entries, listEntry{title: c.Extra.Title, slug: c.Extra.Slug})
		}
	}
	n := len(entries)
	label := fmt.Sprintf("%d items under this folder.", n)
	if n == 1 {
		label = "1 item under this folder."
	}
	var b strings.Builder
	b.WriteString(`<div class="page-listing"><p>`)
	b.WriteString(label)
	b.WriteString(`</p><div><ul class="section-ul">`)
	for _, e := range entries {
		writeListingDoc(&b, currentSlug, e.title, e.slug, e.doc)
	}
	b.WriteString(`</ul></div></div>`)
	return b.String()
}

func (s *Site) docsListingHTML(currentSlug string, docs []*ofm.Doc) string {
	if len(docs) == 0 {
		return ""
	}
	n := len(docs)
	label := fmt.Sprintf("%d items with this tag.", n)
	if n == 1 {
		label = "1 item with this tag."
	}
	var b strings.Builder
	b.WriteString(`<div class="page-listing"><p>`)
	b.WriteString(label)
	b.WriteString(`</p><div><ul class="section-ul">`)
	for _, d := range docs {
		writeListingDoc(&b, currentSlug, d.Title, d.Slug, d)
	}
	b.WriteString(`</ul></div></div>`)
	return b.String()
}

func writeListingDoc(b *strings.Builder, currentSlug, title, targetSlug string, doc *ofm.Doc) {
	b.WriteString(`<li class="section-li"><div class="section"><p class="meta">`)
	if doc != nil {
		if t, ok := noteDate(doc); ok {
			b.WriteString(`<time datetime="`)
			b.WriteString(t.UTC().Format("2006-01-02T15:04:05.000Z"))
			b.WriteString(`">`)
			b.WriteString(t.Format("Jan 02, 2006"))
			b.WriteString(`</time>`)
		}
	}
	b.WriteString(`</p><div class="desc"><h3><a class="internal internal-link" href="`)
	b.WriteString(stdhtml.EscapeString(slug.PageHref(currentSlug, targetSlug)))
	b.WriteString(`">`)
	b.WriteString(stdhtml.EscapeString(title))
	b.WriteString(`</a></h3></div>`)
	if doc != nil && len(doc.Tags) > 0 {
		b.WriteString(`<ul class="tags">`)
		for _, t := range doc.Tags {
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
