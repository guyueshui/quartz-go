package site

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/yychi/quartz-go/internal/assets"
)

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

func writePageJobs(outDir string, jobs []pageJob, results [][]byte) error {
	for i, j := range jobs {
		outFile := filepath.Join(outDir, filepath.FromSlash(j.slug+".html"))
		if err := writeFile(outFile, results[i]); err != nil {
			return err
		}
	}
	return nil
}

// copyReferencedAssets copies every attachment referenced by a page into the
// output tree.
func (s *Site) copyReferencedAssets(outDir string) {
	rels := sortedKeys(s.ReferencedAssets)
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
