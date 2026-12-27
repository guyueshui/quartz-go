package site

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// copyUserStatic copies the optional user static directory (static/ next to the
// config file, or in the working directory without a config) into
// public/static, overriding embedded assets of the same name. This is where
// custom fonts and other static files referenced from custom.scss belong.
func (s *Site) copyUserStatic(outDir string) error {
	dir := s.Cfg.UserStatic
	if dir == "" {
		return nil
	}
	st, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !st.IsDir() {
		return nil
	}
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return writeFile(filepath.Join(outDir, "static", rel), b)
	})
}
