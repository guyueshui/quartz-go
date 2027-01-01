// Package site orchestrates a build: scan, parse, resolve links, render, emit.
package site

import (
	"fmt"
	"os"
	"path"
	"runtime"
	"sort"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/yychi/quartz-go/internal/config"
	"github.com/yychi/quartz-go/internal/ofm"
	"github.com/yychi/quartz-go/internal/slug"
	"github.com/yychi/quartz-go/internal/vault"
)

type Backlink struct {
	Source  *ofm.Doc
	Snippet string
	Kind    string
	Anchor  string
}

type TagGroup struct {
	Name string
	Slug string // "tags/<slug>"
	Docs []*ofm.Doc
}

type TreeNode struct {
	Name     string
	Slug     string // link target slug when linkable
	RelPath  string // vault-relative path (folder dir or file path)
	IsDoc    bool
	IsFolder bool
	Doc      *ofm.Doc
	Extra    *ExtraPage
	IndexDoc *ofm.Doc
	Children []*TreeNode
}

type LinkIssue struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Reason string `json:"reason"`
}

type Stats struct {
	FilesScanned int `json:"filesScanned"`
	Notes        int `json:"notes"`
	Published    int `json:"published"`
	Attachments  int `json:"attachments"`
	Pages        int `json:"pages"`
	AssetsCopied int `json:"assetsCopied"`
	Links        int `json:"links"`
	Broken       int `json:"broken"`
	Ambiguous    int `json:"ambiguous"`
	Unpublished  int `json:"unpublished"`

	BrokenLinks      []LinkIssue `json:"brokenLinks,omitempty"`
	AmbiguousLinks   []LinkIssue `json:"ambiguousLinks,omitempty"`
	UnpublishedLinks []LinkIssue `json:"unpublishedLinks,omitempty"`
	Warnings         []string    `json:"warnings,omitempty"`

	ScanDuration    time.Duration `json:"-"`
	ParseDuration   time.Duration `json:"-"`
	ResolveDuration time.Duration `json:"-"`
	RenderDuration  time.Duration `json:"-"`
	EmitDuration    time.Duration `json:"-"`
	TotalDuration   time.Duration `json:"-"`
	Slowest         []SlowFile    `json:"-"`
}

type SlowFile struct {
	Path     string
	Duration time.Duration
}

type Site struct {
	Cfg    *config.Config
	App    vault.ObsidianApp
	Engine *ofm.Engine

	AllDocs   []*ofm.Doc
	Published []*ofm.Doc
	PubSet    map[*ofm.Doc]bool

	ByRel   map[string]*ofm.Doc
	ByPath  map[string][]*ofm.Doc
	ByBase  map[string][]*ofm.Doc
	ByAlias map[string][]*ofm.Doc

	Assets      map[string]vault.File
	AssetByPath map[string]string
	AssetByBase map[string][]string

	ExtraPages   []*ExtraPage
	extraByPath  map[string]*ExtraPage
	extraByBase  map[string][]*ExtraPage
	extraByNoExt map[string][]*ExtraPage
	extraEdges   [][2]string
	FileTimes    map[string]time.Time
	GitTimes     map[string]time.Time
	FileSizes    map[string]int64

	Backlinks    map[*ofm.Doc][]Backlink
	Tags         map[string]*TagGroup
	TagOrder     []string
	Root         *TreeNode
	explorerRoot *TreeNode
	RootIndex    *ofm.Doc

	ReferencedAssets map[string]bool
	useMath          map[*ofm.Doc]bool
	useMermaid       map[*ofm.Doc]bool
	treeCache        map[string]string
	edges            [][2]*ofm.Doc
	extraHead        string
	footerHTML       string
	// renderNote overrides note rendering in tests; nil uses renderDocContent.
	renderNote func(*ofm.Doc, string) ([]byte, error)

	Stats *Stats

	// audit holds structured diagnostics collected while resolving links
	// (markdown images that cannot render, broken heading anchors). Audit
	// exposes them through a DoctorReport.
	audit auditLog
}

// Build runs the whole pipeline and returns the site with stats populated.
func Build(cfg *config.Config, outDir string) (*Site, error) {
	start := time.Now()
	s := newSite(cfg)

	t := time.Now()
	scan, err := vault.Scan(cfg.Vault, cfg.Ignore)
	if err != nil {
		return nil, fmt.Errorf("scan vault: %w", err)
	}
	s.App = scan.App
	s.Stats.ScanDuration = time.Since(t)
	s.Stats.FilesScanned = len(scan.Files)
	s.initEngine()

	mdFiles, extraFiles := s.classifyFiles(scan.Files)

	// Parse markdown files in parallel.
	t = time.Now()
	s.parseMarkdownFiles(mdFiles)
	s.Stats.ParseDuration = time.Since(t)

	s.publishDocs()
	s.buildIndexes()
	s.loadExtraPages(extraFiles)

	t = time.Now()
	s.resolveLinks()
	s.finalizeEmbeds()
	s.buildTagIndex()
	s.buildTree()
	s.buildExplorerTree()
	s.Stats.ResolveDuration = time.Since(t)

	if err := s.renderAndEmit(outDir); err != nil {
		return nil, err
	}

	s.Stats.TotalDuration = time.Since(start)
	return s, nil
}

// newSite allocates a Site with all internal maps initialized.
func newSite(cfg *config.Config) *Site {
	return &Site{
		Cfg:              cfg,
		PubSet:           map[*ofm.Doc]bool{},
		ByRel:            map[string]*ofm.Doc{},
		ByPath:           map[string][]*ofm.Doc{},
		ByBase:           map[string][]*ofm.Doc{},
		ByAlias:          map[string][]*ofm.Doc{},
		Assets:           map[string]vault.File{},
		AssetByPath:      map[string]string{},
		AssetByBase:      map[string][]string{},
		FileTimes:        map[string]time.Time{},
		GitTimes:         map[string]time.Time{},
		FileSizes:        map[string]int64{},
		Backlinks:        map[*ofm.Doc][]Backlink{},
		ReferencedAssets: map[string]bool{},
		Stats:            &Stats{},
	}
}

// initEngine creates the markdown engine from vault settings plus config
// overrides.
func (s *Site) initEngine() {
	strict := s.App.StrictLineBreaks
	if s.Cfg.Markdown.StrictLineBreaks != nil {
		strict = *s.Cfg.Markdown.StrictLineBreaks
	}
	s.Engine = ofm.NewEngine(ofm.Options{
		StrictLineBreaks: strict,
		RawHTML:          s.Cfg.Markdown.RawHTML,
		Lang:             s.Cfg.Site.Lang,
	})
}

// classifyFiles splits scanned files into markdown notes and optional extra
// pages (canvas/base when their feature is enabled). Attachments are recorded
// in s.Assets; file metadata is recorded for every scanned file.
func (s *Site) classifyFiles(files []vault.File) (mdFiles, extraFiles []vault.File) {
	var otherFiles []vault.File
	for _, f := range files {
		s.FileTimes[f.RelPath] = f.ModTime
		s.FileSizes[f.RelPath] = f.Size
		switch {
		case f.Kind == vault.KindMarkdown:
			mdFiles = append(mdFiles, f)
		case f.Kind == vault.KindCanvas && s.Cfg.Features.CanvasOn():
			extraFiles = append(extraFiles, f)
		case f.Kind == vault.KindBase && s.Cfg.Features.BasesOn():
			extraFiles = append(extraFiles, f)
		default:
			otherFiles = append(otherFiles, f)
			s.Assets[f.RelPath] = f
		}
	}
	s.Stats.Notes = len(mdFiles)
	s.Stats.Attachments = len(otherFiles)
	return mdFiles, extraFiles
}

// parseMarkdownFiles parses notes in parallel, preserving scan order in
// AllDocs and in the warnings list.
func (s *Site) parseMarkdownFiles(mdFiles []vault.File) {
	docs := make([]*ofm.Doc, len(mdFiles))
	warns := make([]string, len(mdFiles))
	parseErrs := make([]error, len(mdFiles))
	parallelFor(len(mdFiles), func(i int) {
		f := mdFiles[i]
		raw, err := os.ReadFile(f.AbsPath)
		if err != nil {
			parseErrs[i] = err
			return
		}
		doc, warn := s.Engine.ParseDoc(f.RelPath, raw)
		docs[i] = doc
		warns[i] = warn
	})
	for i, err := range parseErrs {
		if err != nil {
			s.Stats.Warnings = append(s.Stats.Warnings, fmt.Sprintf("read %s: %v", mdFiles[i].RelPath, err))
			continue
		}
		if warns[i] != "" && docs[i] != nil {
			s.Stats.Warnings = append(s.Stats.Warnings, fmt.Sprintf("%s: %s", mdFiles[i].RelPath, warns[i]))
		}
		if docs[i] != nil {
			s.AllDocs = append(s.AllDocs, docs[i])
		}
	}
}

// publishDocs filters notes through the publish rules and records the
// published set in deterministic path order.
func (s *Site) publishDocs() {
	for _, d := range s.AllDocs {
		if s.Cfg.Publish.ShouldPublish(d.RelPath, d.FrontMatter) {
			s.Published = append(s.Published, d)
			s.PubSet[d] = true
		}
	}
	sort.SliceStable(s.Published, func(i, j int) bool { return s.Published[i].RelPath < s.Published[j].RelPath })
	s.Stats.Published = len(s.Published)
}

// workerCount returns the parallelism used by the build's fan-out stages.
func workerCount() int {
	if n := runtime.NumCPU(); n > 1 {
		return n
	}
	return 1
}

func (s *Site) buildIndexes() {
	for _, doc := range s.AllDocs {
		s.indexDoc(doc)
	}
	for rel := range s.Assets {
		s.indexAsset(rel)
	}
}

// indexDoc records a note under its full path, basename and every alias. The
// lookups are lenient, so several notes may share one key.
func (s *Site) indexDoc(doc *ofm.Doc) {
	relNoExt := strings.TrimSuffix(doc.RelPath, ".md")
	s.ByRel[doc.RelPath] = doc
	key := normalizeRel(relNoExt)
	s.ByPath[key] = append(s.ByPath[key], doc)
	s.ByBase[normalizeName(path.Base(relNoExt))] = append(s.ByBase[normalizeName(path.Base(relNoExt))], doc)
	for _, a := range doc.Aliases {
		if k := normalizeName(a); k != "" {
			s.ByAlias[k] = append(s.ByAlias[k], doc)
		}
	}
}

// indexAsset records an attachment under its full path and basename.
func (s *Site) indexAsset(rel string) {
	s.AssetByPath[normalizeRel(rel)] = rel
	base := normalizeName(path.Base(rel))
	s.AssetByBase[base] = append(s.AssetByBase[base], rel)
}

func (s *Site) buildTagIndex() {
	s.Tags = map[string]*TagGroup{}
	for _, doc := range s.Published {
		for _, t := range doc.Tags {
			k := strings.ToLower(t)
			g := s.Tags[k]
			if g == nil {
				g = &TagGroup{Name: t, Slug: "tags/" + slug.TagSlug(t)}
				s.Tags[k] = g
			}
			g.Docs = append(g.Docs, doc)
		}
	}
	s.TagOrder = sortedKeys(s.Tags)
}

// sortedKeys returns the keys of m in ascending order, giving deterministic
// iteration wherever map order must not leak into the output.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (s *Site) buildTree() {
	root := &TreeNode{IsFolder: true}
	s.Root = root
	for _, doc := range s.Published {
		noExt := strings.TrimSuffix(doc.RelPath, ".md")
		segs := strings.Split(noExt, "/")
		isIndex := doc.Slug == "index" || strings.HasSuffix(doc.Slug, "/index")
		if isIndex {
			s.attachFolderIndex(root, segs[:len(segs)-1], doc)
			continue
		}
		s.attachTreeLeaf(root, segs[:len(segs)-1], &TreeNode{
			Name:    doc.Title,
			Slug:    doc.Slug,
			RelPath: doc.RelPath,
			IsDoc:   true,
			Doc:     doc,
		})
	}
	for _, ep := range s.ExtraPages {
		noExt := strings.TrimSuffix(ep.RelPath, path.Ext(ep.RelPath))
		segs := strings.Split(noExt, "/")
		s.attachTreeLeaf(root, segs[:len(segs)-1], &TreeNode{
			Name:    ep.Title,
			Slug:    ep.Slug,
			RelPath: ep.RelPath,
			IsDoc:   true,
			Extra:   ep,
		})
	}
	sortTree(root)
}

// attachFolderIndex registers doc as the index note of the folder named by
// folderSegs. An empty path means the vault root, whose index becomes
// s.RootIndex.
func (s *Site) attachFolderIndex(root *TreeNode, folderSegs []string, doc *ofm.Doc) {
	if len(folderSegs) == 0 {
		s.RootIndex = doc
		root.IndexDoc = doc
		root.Slug = doc.Slug
		return
	}
	folder := ensureFolder(root, folderSegs)
	folder.IndexDoc = doc
	folder.Slug = doc.Slug
}

// attachTreeLeaf adds a page node under the folder named by folderSegs.
func (s *Site) attachTreeLeaf(root *TreeNode, folderSegs []string, leaf *TreeNode) {
	parent := ensureFolder(root, folderSegs)
	parent.Children = append(parent.Children, leaf)
}

// buildExplorerTree builds the filtered tree used only by the explorer sidebar
// (Quartz Explorer filterFn equivalent). The full s.Root stays intact for
// folder pages, listings, search and graph.
func (s *Site) buildExplorerTree() {
	s.explorerRoot = filterExplorerTree(s.Root, "", s.Cfg.Explorer.ShouldShow)
}

func filterExplorerTree(n *TreeNode, prefix string, show func(string) bool) *TreeNode {
	out := *n
	out.Children = nil
	for _, c := range n.Children {
		rel := explorerRelPath(c, prefix)
		if rel == "" || !show(rel) {
			continue
		}
		if c.IsFolder {
			fc := filterExplorerTree(c, rel, show)
			// Drop folders left empty by the filter, unless they host a
			// visible index page.
			if len(fc.Children) == 0 && !(fc.IndexDoc != nil && show(fc.IndexDoc.RelPath)) {
				continue
			}
			fc.RelPath = rel
			out.Children = append(out.Children, fc)
			continue
		}
		cp := *c
		cp.RelPath = rel
		out.Children = append(out.Children, &cp)
	}
	return &out
}

// explorerRelPath returns the vault-relative path used to test a tree node
// against the explorer filters. Folder nodes are identified by their path below
// prefix; leaves fall back to their document path when RelPath is unset.
func explorerRelPath(c *TreeNode, prefix string) string {
	if c.IsFolder {
		return joinFolderPath(prefix, c.Name)
	}
	if c.RelPath != "" {
		return c.RelPath
	}
	switch {
	case c.Doc != nil:
		return c.Doc.RelPath
	case c.Extra != nil:
		return c.Extra.RelPath
	}
	return ""
}

func ensureFolder(root *TreeNode, segs []string) *TreeNode {
	if len(segs) == 0 {
		return root
	}
	return ensureChildFolder(ensureFolder(root, segs[:len(segs)-1]), segs[len(segs)-1])
}

func ensureChildFolder(parent *TreeNode, name string) *TreeNode {
	for _, c := range parent.Children {
		if c.IsFolder && c.Name == name {
			return c
		}
	}
	n := &TreeNode{Name: name, IsFolder: true}
	parent.Children = append(parent.Children, n)
	return n
}

func sortTree(n *TreeNode) {
	sort.SliceStable(n.Children, func(i, j int) bool {
		a, b := n.Children[i], n.Children[j]
		if a.IsFolder != b.IsFolder {
			return a.IsFolder
		}
		la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if la != lb {
			return la < lb
		}
		return a.Name < b.Name
	})
	for _, c := range n.Children {
		sortTree(c)
	}
}

// normalizeName lowercases and NFC-normalizes a file name for matching.
func normalizeName(s string) string {
	return norm.NFC.String(strings.ToLower(strings.TrimSpace(s)))
}

// normalizeRel lowercases/NFC-normalizes a slash-separated vault-relative path.
func normalizeRel(s string) string {
	s = strings.ReplaceAll(s, "\\", "/")
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimPrefix(s, "/")
	s = path.Clean(s)
	if s == "." {
		return ""
	}
	return norm.NFC.String(strings.ToLower(s))
}
