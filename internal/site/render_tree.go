package site

import (
	stdhtml "html"
	"strings"

	"github.com/yychi/quartz-go/internal/slug"
)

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
	// The filtered explorer tree is optional (only built when the explorer
	// filter runs); fall back to the full tree.
	root := s.explorerRoot
	if root == nil {
		root = s.Root
	}
	h := buildTreeHTML(root, pageSlug, s.ui().ToggleFolder)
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

// folderTargetSlug returns the page slug a folder tree node links to. Folders
// without an index note only get a slug once synthesizeFolderSlugs has run;
// callers that render before or without that step fall back to the path slug.
func folderTargetSlug(n *TreeNode, path string) string {
	if n.Slug != "" {
		return n.Slug
	}
	return folderSlug(path)
}

func buildTreeHTML(root *TreeNode, currentSlug, toggleFolderLabel string) string {
	if root == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<ul class="explorer-ul nav-files-container overflow">`)
	writeTreeChildren(&b, root, "", currentSlug, toggleFolderLabel)
	b.WriteString(`</ul>`)
	return b.String()
}

// writeTreeChildren renders the explorer entries of n. prefix is the folder
// path leading to n and is only needed for folder entries' data-folderpath.
func writeTreeChildren(b *strings.Builder, n *TreeNode, prefix, currentSlug, toggleFolderLabel string) {
	for _, c := range n.Children {
		if c.IsFolder {
			writeTreeFolder(b, c, prefix, currentSlug, toggleFolderLabel)
			continue
		}
		writeTreeFile(b, c, currentSlug)
	}
}

func writeTreeFolder(b *strings.Builder, c *TreeNode, prefix, currentSlug, toggleFolderLabel string) {
	path := joinFolderPath(prefix, c.Name)
	slugTarget := folderTargetSlug(c, path)
	b.WriteString(`<li class="tree-item nav-folder">`)
	b.WriteString(`<div class="folder-container nav-folder-title tree-item-self is-clickable mod-collapsible" data-folderpath="`)
	b.WriteString(stdhtml.EscapeString(path))
	b.WriteString(`"><button type="button" class="folder-icon tree-item-icon collapse-icon" aria-expanded="false" aria-label="`)
	b.WriteString(stdhtml.EscapeString(toggleFolderLabel))
	b.WriteString(`: `)
	b.WriteString(stdhtml.EscapeString(c.Name))
	b.WriteString(`">`)
	b.WriteString(folderChevronSVG)
	b.WriteString(`</button><div><a class="folder-title" data-for="`)
	b.WriteString(stdhtml.EscapeString(slugTarget))
	b.WriteString(`" href="`)
	b.WriteString(stdhtml.EscapeString(slug.PageHref(currentSlug, slugTarget)))
	b.WriteString(`">`)
	b.WriteString(stdhtml.EscapeString(c.Name))
	b.WriteString(`</a></div></div><div class="folder-outer"><ul class="content tree-item-children nav-folder-children">`)
	writeTreeChildren(b, c, path, currentSlug, toggleFolderLabel)
	b.WriteString(`</ul></div></li>`)
}

func writeTreeFile(b *strings.Builder, c *TreeNode, currentSlug string) {
	b.WriteString(`<li class="tree-item nav-file"><a class="nav-file-title tree-item-self tappable is-clickable" data-for="`)
	b.WriteString(stdhtml.EscapeString(c.Slug))
	b.WriteString(`" href="`)
	b.WriteString(stdhtml.EscapeString(slug.PageHref(currentSlug, c.Slug)))
	b.WriteString(`"><span class="tree-item-inner nav-file-title-content">`)
	b.WriteString(stdhtml.EscapeString(c.Name))
	b.WriteString(`</span></a></li>`)
}

// findFolderNode returns the folder node whose slug is pageSlug, or nil. The
// search is depth-first in tree order, so the result is deterministic.
func findFolderNode(root *TreeNode, pageSlug string) *TreeNode {
	if root == nil {
		return nil
	}
	if root.IsFolder && root.Slug != "" && root.Slug == pageSlug {
		return root
	}
	for _, c := range root.Children {
		if found := findFolderNode(c, pageSlug); found != nil {
			return found
		}
	}
	return nil
}
