// Package vault scans an Obsidian vault and reads the bits of .obsidian config
// that affect rendering.
package vault

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/yychi/quartz-go/internal/config"
	"github.com/yychi/quartz-go/internal/glob"
)

type Kind int

const (
	KindMarkdown Kind = iota
	KindAttachment
	KindCanvas
	KindBase
)

func (k Kind) String() string {
	switch k {
	case KindMarkdown:
		return "markdown"
	case KindCanvas:
		return "canvas"
	case KindBase:
		return "base"
	default:
		return "attachment"
	}
}

type File struct {
	AbsPath string
	RelPath string // slash separated, relative to vault root
	Kind    Kind
	Size    int64
	ModTime time.Time
}

// ObsidianApp mirrors the parts of .obsidian/app.json that change output.
type ObsidianApp struct {
	UseMarkdownLinks     bool
	StrictLineBreaks     bool
	AttachmentFolderPath string
	NewLinkFormat        string
	Found                bool
}

type rawApp struct {
	UseMarkdownLinks     *bool  `json:"useMarkdownLinks"`
	StrictLineBreaks     *bool  `json:"strictLineBreaks"`
	AttachmentFolderPath string `json:"attachmentFolderPath"`
	NewLinkFormat        string `json:"newLinkFormat"`
}

// LoadObsidianApp reads .obsidian/app.json if present. Missing file is not an error.
func LoadObsidianApp(vaultRoot string) ObsidianApp {
	app := ObsidianApp{NewLinkFormat: "shortest"}
	b, err := os.ReadFile(filepath.Join(vaultRoot, obsidianDir, appJSON))
	if err != nil {
		return app
	}
	var raw rawApp
	if err := json.Unmarshal(b, &raw); err != nil {
		return app
	}
	app.Found = true
	if raw.UseMarkdownLinks != nil {
		app.UseMarkdownLinks = *raw.UseMarkdownLinks
	}
	if raw.StrictLineBreaks != nil {
		app.StrictLineBreaks = *raw.StrictLineBreaks
	}
	app.AttachmentFolderPath = raw.AttachmentFolderPath
	if raw.NewLinkFormat != "" {
		app.NewLinkFormat = raw.NewLinkFormat
	}
	return app
}

type ScanResult struct {
	Files []File
	App   ObsidianApp
}

const (
	markdownExt = ".md"
	canvasExt   = ".canvas"
	baseExt     = ".base"
	obsidianDir = ".obsidian"
	appJSON     = "app.json"
)

func classify(rel string) Kind {
	ext := strings.ToLower(path.Ext(rel))
	switch ext {
	case markdownExt:
		return KindMarkdown
	case canvasExt:
		return KindCanvas
	case baseExt:
		return KindBase
	default:
		return KindAttachment
	}
}

// Scan walks the vault, skipping ignored paths. Symlinks are skipped.
func Scan(vaultRoot string, userIgnore []string) (ScanResult, error) {
	root, err := filepath.Abs(vaultRoot)
	if err != nil {
		return ScanResult{}, err
	}
	if err := requireDir(root, vaultRoot); err != nil {
		return ScanResult{}, err
	}
	ignore := ignorePatterns(userIgnore)
	res := ScanResult{App: LoadObsidianApp(root)}
	if err := walkVault(root, ignore, func(rel, abs string, d fs.DirEntry) {
		if d.IsDir() {
			return
		}
		info, err := d.Info()
		if err != nil {
			return
		}
		res.Files = append(res.Files, File{
			AbsPath: abs,
			RelPath: rel,
			Kind:    classify(rel),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}); err != nil {
		return ScanResult{}, err
	}
	return res, nil
}

// ignorePatterns combines the always-ignored defaults with user patterns.
func ignorePatterns(userIgnore []string) []string {
	ignore := make([]string, 0, len(config.DefaultIgnore)+len(userIgnore))
	ignore = append(ignore, config.DefaultIgnore...)
	return append(ignore, userIgnore...)
}

func requireDir(root, display string) error {
	st, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errors.New("vault is not a directory: " + display)
	}
	return nil
}

// walkVault walks root, pruning directories that match an ignore pattern and
// skipping ignored files and symlinks. visit is called for every directory
// that is entered and every file that survives filtering; rel is the
// slash-separated path relative to root.
func walkVault(root string, ignore []string, visit func(rel, abs string, d fs.DirEntry)) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == root {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if ignored(ignore, rel, true) {
				return filepath.SkipDir
			}
			visit(rel, p, d)
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if ignored(ignore, rel, false) {
			return nil
		}
		visit(rel, p, d)
		return nil
	})
}

func ignored(patterns []string, rel string, isDir bool) bool {
	for _, raw := range patterns {
		if glob.MatchRel(raw, rel) {
			return true
		}
		// Allow "folder/**" style patterns to prune the folder itself.
		// Normalize the pattern first so whitespace around it is ignored just
		// like it is for regular matching.
		p := strings.TrimSuffix(strings.TrimSpace(raw), "/")
		if isDir && strings.Contains(p, "/") && strings.HasSuffix(p, "/**") &&
			glob.Match(strings.TrimSuffix(p, "/**"), rel) {
			return true
		}
	}
	return false
}
