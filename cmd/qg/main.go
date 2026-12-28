// Command qg builds an Obsidian vault into a static website.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/yychi/quartz-go/internal/config"
	"github.com/yychi/quartz-go/internal/site"
)

const version = "0.1.0-dev"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	var err error
	switch os.Args[1] {
	case "build":
		err = cmdBuild(os.Args[2:])
	case "doctor":
		err = cmdDoctor(os.Args[2:])
	case "serve":
		err = cmdServe(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Println("quartz-go", version)
	case "help", "--help", "-h":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`qg — build an Obsidian vault into a static website

Usage:
  qg build  [--config FILE] [--vault DIR] [--out DIR] [--profile] [--json-report FILE]
  qg doctor [--config FILE] [--vault DIR] [--json-report FILE]
  qg serve  [--config FILE] [--vault DIR] [--out DIR] [--port N] [--host ADDR]
  qg version

`)
}

type commonFlags struct {
	config string
	vault  string
	out    string
}

func addCommon(fs *flag.FlagSet, c *commonFlags, withOut bool) {
	fs.StringVar(&c.config, "config", "", "config file (default: ./quartz-go.yaml if present)")
	fs.StringVar(&c.vault, "vault", "", "vault directory (overrides config)")
	if withOut {
		fs.StringVar(&c.out, "out", "", "output directory (overrides config)")
	}
}

func loadConfig(c *commonFlags) (*config.Config, error) {
	var cfg *config.Config
	if c.config != "" {
		loaded, err := config.Load(c.config)
		if err != nil {
			return nil, err
		}
		cfg = loaded
	} else if st, err := os.Stat("quartz-go.yaml"); err == nil && !st.IsDir() {
		loaded, err := config.Load("quartz-go.yaml")
		if err != nil {
			return nil, err
		}
		cfg = loaded
	} else {
		cfg = config.Default()
	}
	if c.vault != "" {
		abs, err := filepath.Abs(c.vault)
		if err != nil {
			return nil, err
		}
		cfg.Vault = abs
	}
	if cfg.Vault == "" {
		cfg.Vault = "."
	}
	if !filepath.IsAbs(cfg.Vault) {
		abs, err := filepath.Abs(cfg.Vault)
		if err != nil {
			return nil, err
		}
		cfg.Vault = abs
	}
	if c.out != "" {
		abs, err := filepath.Abs(c.out)
		if err != nil {
			return nil, err
		}
		cfg.Out = abs
	}
	if cfg.Out == "" {
		cfg.Out = "public"
	}
	if !filepath.IsAbs(cfg.Out) {
		abs, err := filepath.Abs(cfg.Out)
		if err != nil {
			return nil, err
		}
		cfg.Out = abs
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func cmdBuild(args []string) error {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var cf commonFlags
	var profile bool
	var jsonReport string
	addCommon(fs, &cf, true)
	fs.BoolVar(&profile, "profile", false, "print per-phase timings")
	fs.StringVar(&jsonReport, "json-report", "", "write a build report JSON to this file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig(&cf)
	if err != nil {
		return err
	}
	s, err := site.Build(cfg, cfg.Out)
	if err != nil {
		return err
	}
	printSummary(s, profile)
	if jsonReport != "" {
		if err := writeReport(jsonReport, s); err != nil {
			return err
		}
	}
	return nil
}

func cmdDoctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var cf commonFlags
	var jsonReport string
	addCommon(fs, &cf, false)
	fs.StringVar(&jsonReport, "json-report", "", "write a build report JSON to this file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig(&cf)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "quartz-go-doctor-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	s, err := site.Build(cfg, tmp)
	if err != nil {
		return err
	}
	st := s.Stats
	fmt.Printf("doctor: %d notes, %d published, %d links\n", st.Notes, st.Published, st.Links)
	if st.Broken == 0 && st.Ambiguous == 0 && st.Unpublished == 0 && len(st.Warnings) == 0 {
		fmt.Println("no problems found")
	}
	dumpIssueList("broken links", st.BrokenLinks, 100)
	dumpIssueList("ambiguous links", st.AmbiguousLinks, 50)
	dumpIssueList("links to unpublished pages", st.UnpublishedLinks, 50)
	if len(st.Warnings) > 0 {
		fmt.Printf("warnings (%d):\n", len(st.Warnings))
		for i, w := range st.Warnings {
			if i >= 50 {
				fmt.Printf("  … and %d more\n", len(st.Warnings)-i)
				break
			}
			fmt.Println("  -", w)
		}
	}
	if jsonReport != "" {
		return writeReport(jsonReport, s)
	}
	return nil
}

func dumpIssueList(name string, issues []site.LinkIssue, limit int) {
	if len(issues) == 0 {
		return
	}
	fmt.Printf("%s (%d):\n", name, len(issues))
	for i, is := range issues {
		if i >= limit {
			fmt.Printf("  … and %d more\n", len(issues)-i)
			break
		}
		fmt.Printf("  - %s -> %s (%s)\n", is.Source, is.Target, is.Reason)
	}
}

func printSummary(s *site.Site, profile bool) {
	st := s.Stats
	fmt.Printf("built %d pages (%d notes, %d published, %d assets copied) in %s\n",
		st.Pages, st.Notes, st.Published, st.AssetsCopied, roundMS(st.TotalDuration))
	fmt.Printf("  links: %d  broken: %d  ambiguous: %d  unpublished: %d  warnings: %d\n",
		st.Links, st.Broken, st.Ambiguous, st.Unpublished, len(st.Warnings))
	if profile {
		fmt.Printf("  phases: scan %s, parse %s, resolve %s, render %s, emit %s\n",
			roundMS(st.ScanDuration), roundMS(st.ParseDuration), roundMS(st.ResolveDuration),
			roundMS(st.RenderDuration), roundMS(st.EmitDuration))
	}
	if st.Broken > 0 {
		for i, is := range st.BrokenLinks {
			if i >= 10 {
				fmt.Printf("  … and %d more broken links (run `qg doctor`)\n", st.Broken-i)
				break
			}
			fmt.Printf("  broken: %s -> %s\n", is.Source, is.Target)
		}
	}
}

func roundMS(d time.Duration) string {
	if d < time.Millisecond {
		return fmt.Sprintf("%dµs", d.Microseconds())
	}
	return fmt.Sprintf("%dms", d.Milliseconds())
}

func writeReport(path string, s *site.Site) error {
	st := s.Stats
	rep := map[string]any{
		"stats": st,
		"timings": map[string]int64{
			"totalMs":   st.TotalDuration.Milliseconds(),
			"scanMs":    st.ScanDuration.Milliseconds(),
			"parseMs":   st.ParseDuration.Milliseconds(),
			"resolveMs": st.ResolveDuration.Milliseconds(),
			"renderMs":  st.RenderDuration.Milliseconds(),
			"emitMs":    st.EmitDuration.Milliseconds(),
		},
	}
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// ------------------------------------------------------------- serve

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var cf commonFlags
	port := 0
	host := ""
	noWatch := false
	addCommon(fs, &cf, true)
	fs.IntVar(&port, "port", 0, "port (default from config, 8080)")
	fs.StringVar(&host, "host", "", "listen host (default 127.0.0.1)")
	fs.BoolVar(&noWatch, "no-watch", false, "do not rebuild on file changes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig(&cf)
	if err != nil {
		return err
	}
	if port == 0 {
		port = cfg.Dev.Port
	}
	if host == "" {
		host = cfg.Dev.Host
	}
	if _, err := site.Build(cfg, cfg.Out); err != nil {
		return err
	}
	fmt.Printf("serving %s at http://%s:%d/ (subpath: use baseUrl for deployment)\n", cfg.Out, host, port)

	if !noWatch {
		go watchVault(cfg)
	}
	handler := newStaticHandler(cfg.Out)
	addr := fmt.Sprintf("%s:%d", host, port)
	return http.ListenAndServe(addr, handler)
}

func newStaticHandler(outDir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Dev server: revalidate on every request so rebuilt CSS/JS/HTML is
		// picked up immediately instead of being served from heuristic cache.
		w.Header().Set("Cache-Control", "no-cache")
		clean := path.Clean("/" + r.URL.Path)
		rel := strings.TrimPrefix(clean, "/")
		candidates := []string{rel, rel + ".html", path.Join(rel, "index.html")}
		for _, c := range candidates {
			if c == "" {
				continue
			}
			p := filepath.Join(outDir, filepath.FromSlash(c))
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				http.ServeFile(w, r, p)
				return
			}
		}
		if b, err := os.ReadFile(filepath.Join(outDir, "404.html")); err == nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write(b)
			return
		}
		http.NotFound(w, r)
	})
}

func watchVault(cfg *config.Config) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		fmt.Fprintln(os.Stderr, "watch:", err)
		return
	}
	defer watcher.Close()
	addWatches(watcher, cfg.Vault, cfg.Out)
	// Also watch the directory containing custom.scss so style edits trigger a
	// rebuild. Events from this directory are filtered to custom.scss below.
	if cfg.CustomSCSS != "" {
		_ = watcher.Add(filepath.Dir(cfg.CustomSCSS))
	}
	var mu sync.Mutex
	var timer *time.Timer
	rebuild := func() {
		t0 := time.Now()
		if _, err := site.Build(cfg, cfg.Out); err != nil {
			fmt.Fprintln(os.Stderr, "rebuild error:", err)
			return
		}
		fmt.Printf("rebuilt in %s\n", roundMS(time.Since(t0)))
	}
	for {
		select {
		case ev, ok := <-watcher.Events:
			if !ok {
				return
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) == 0 {
				continue
			}
			if shouldIgnoreWatchPath(ev.Name, cfg.Out) {
				continue
			}
			if !inVaultOrCustom(cfg, ev.Name) {
				continue
			}
			if ev.Op&fsnotify.Create != 0 {
				if st, err := os.Stat(ev.Name); err == nil && st.IsDir() {
					addWatches(watcher, ev.Name, cfg.Out)
				}
			}
			mu.Lock()
			if timer != nil {
				timer.Stop()
			}
			timer = time.AfterFunc(180*time.Millisecond, func() {
				mu.Lock()
				defer mu.Unlock()
				rebuild()
			})
			mu.Unlock()
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			fmt.Fprintln(os.Stderr, "watch error:", err)
		}
	}
}

// inVaultOrCustom reports whether a watch event path belongs to the vault or is
// the custom.scss file (the config directory is watched too, but only changes
// to custom.scss should trigger a rebuild).
func inVaultOrCustom(cfg *config.Config, p string) bool {
	ap, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	if cfg.CustomSCSS != "" {
		if c, err := filepath.Abs(cfg.CustomSCSS); err == nil && ap == c {
			return true
		}
	}
	if cfg.CustomHead != "" {
		if c, err := filepath.Abs(cfg.CustomHead); err == nil && ap == c {
			return true
		}
	}
	v, err := filepath.Abs(cfg.Vault)
	if err != nil {
		return false
	}
	return ap == v || strings.HasPrefix(ap, v+string(filepath.Separator))
}

func addWatches(w *fsnotify.Watcher, root, outDir string) {
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		base := d.Name()
		switch base {
		case ".git", ".obsidian", ".trash", "node_modules", ".quartz-go-cache":
			return filepath.SkipDir
		}
		if p != root && sameDir(p, outDir) {
			return filepath.SkipDir
		}
		_ = w.Add(p)
		return nil
	})
}

func sameDir(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	return err1 == nil && err2 == nil && aa == bb
}

func shouldIgnoreWatchPath(p, outDir string) bool {
	ap, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	ao, err := filepath.Abs(outDir)
	if err != nil {
		return false
	}
	if ap == ao || strings.HasPrefix(ap, ao+string(filepath.Separator)) {
		return true
	}
	for _, part := range strings.Split(filepath.ToSlash(ap), "/") {
		switch part {
		case ".git", ".obsidian", ".trash", "node_modules", ".quartz-go-cache":
			return true
		}
	}
	return false
}
