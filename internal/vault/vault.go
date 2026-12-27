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
	b, err := os.ReadFile(filepath.Join(vaultRoot, ".obsidian", "app.json"))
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

func classify(rel string) Kind {
	ext := strings.ToLower(path.Ext(rel))
	switch ext {
	case ".md":
		return KindMarkdown
	case ".canvas":
		return KindCanvas
	case ".base":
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
	st, err := os.Stat(root)
	if err != nil {
		return ScanResult{}, err
	}
	if !st.IsDir() {
		return ScanResult{}, errors.New("vault is not a directory: " + vaultRoot)
	}
	ignore := append([]string{}, config.DefaultIgnore...)
	ignore = append(ignore, userIgnore...)

	res := ScanResult{App: LoadObsidianApp(root)}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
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
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if ignored(ignore, rel, false) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		res.Files = append(res.Files, File{
			AbsPath: p,
			RelPath: rel,
			Kind:    classify(rel),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
		return nil
	})
	if err != nil {
		return ScanResult{}, err
	}
	return res, nil
}

func ignored(patterns []string, rel string, isDir bool) bool {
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
			// Allow "folder/**" style patterns to prune the folder itself.
			if isDir && strings.HasSuffix(raw, "/**") && glob.Match(strings.TrimSuffix(p, "/**"), rel) {
				return true
			}
		} else if glob.Match(p, base) {
			return true
		}
	}
	return false
}
