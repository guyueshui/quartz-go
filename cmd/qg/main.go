// Command qg builds an Obsidian vault into a static website.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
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

const (
	version           = "0.1.0-dev"
	defaultConfigFile = "quartz-go.yaml"
)

// command is the contract every subcommand implements. Commands receive the
// arguments after their own name and return an error that main reports.
type command func(args []string) error

// commands maps subcommand names to implementations. Adding a subcommand only
// needs a new entry here and a line in usage.
var commands = map[string]command{
	"build":  cmdBuild,
	"doctor": cmdDoctor,
	"serve":  cmdServe,
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the CLI and returns the process exit code. Output goes to the
// supplied writers so dispatch can be tested without capturing os.Stdout.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stdout)
		return 1
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, "quartz-go", version)
		return 0
	case "help", "--help", "-h":
		usage(stdout)
		return 0
	}
	cmd, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "unknown command %q\n\n", args[0])
		usage(stdout)
		return 1
	}
	if err := cmd(args[1:]); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func usage(w io.Writer) {
	fmt.Fprint(w, `qg — build an Obsidian vault into a static website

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

// commandFlags builds the FlagSet every subcommand parses its arguments with:
// the shared --config/--vault flags (plus --out when the command writes a
// site) and a stderr error output.
func commandFlags(name string, cf *commonFlags, withOut bool) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addCommon(fs, cf, withOut)
	return fs
}

// loadConfig resolves the effective configuration: the config file (if any),
// then --vault/--out overrides, then defaults, absolute paths, and validation.
func loadConfig(c *commonFlags) (*config.Config, error) {
	cfg, err := readConfig(c.config)
	if err != nil {
		return nil, err
	}
	if err := overridePath(&cfg.Vault, c.vault); err != nil {
		return nil, err
	}
	if err := ensureAbsolute(&cfg.Vault, config.DefaultVault); err != nil {
		return nil, err
	}
	if err := overridePath(&cfg.Out, c.out); err != nil {
		return nil, err
	}
	if err := ensureAbsolute(&cfg.Out, config.DefaultOut); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// readConfig loads the explicitly named config file, the default
// ./quartz-go.yaml when it exists, or the built-in defaults.
func readConfig(explicit string) (*config.Config, error) {
	if explicit != "" {
		return config.Load(explicit)
	}
	if st, err := os.Stat(defaultConfigFile); err == nil && !st.IsDir() {
		return config.Load(defaultConfigFile)
	}
	return config.Default(), nil
}

// overridePath replaces *dst with value resolved against the working
// directory. An empty value leaves *dst untouched.
func overridePath(dst *string, value string) error {
	if value == "" {
		return nil
	}
	abs, err := filepath.Abs(value)
	if err != nil {
		return err
	}
	*dst = abs
	return nil
}

// ensureAbsolute fills an empty path with fallback and resolves relative paths
// against the working directory. An already absolute path is kept verbatim.
func ensureAbsolute(dst *string, fallback string) error {
	if *dst == "" {
		*dst = fallback
	}
	if filepath.IsAbs(*dst) {
		return nil
	}
	abs, err := filepath.Abs(*dst)
	if err != nil {
		return err
	}
	*dst = abs
	return nil
}

func cmdBuild(args []string) error {
	var cf commonFlags
	fs := commandFlags("build", &cf, true)
	var profile bool
	var jsonReport string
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
	var cf commonFlags
	fs := commandFlags("doctor", &cf, false)
	var jsonReport string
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
	reportDoctor(site.Audit(s))
	if jsonReport != "" {
		return writeReport(jsonReport, s)
	}
	return nil
}

// reportDoctor prints the human-readable doctor report.
func reportDoctor(rep *site.DoctorReport) {
	if rep == nil {
		return
	}
	fmt.Printf("doctor: %d notes, %d published, %d links\n", rep.Notes, rep.Published, rep.Links)
	if rep.Broken == 0 && rep.Ambiguous == 0 && rep.Unpublished == 0 &&
		len(rep.BrokenImages) == 0 && len(rep.BrokenHeadingAnchors) == 0 && len(rep.Warnings) == 0 {
		fmt.Println("no problems found")
	}
	dumpIssueList("broken links", rep.BrokenLinks, 100)
	dumpIssueList("ambiguous links", rep.AmbiguousLinks, 50)
	dumpIssueList("links to unpublished pages", rep.UnpublishedLinks, 50)
	dumpIssueList("broken images", rep.BrokenImages, 100)
	dumpIssueList("broken heading anchors", rep.BrokenHeadingAnchors, 50)
	dumpWarnings(rep.Warnings, 50)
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

func dumpWarnings(warnings []string, limit int) {
	if len(warnings) == 0 {
		return
	}
	fmt.Printf("warnings (%d):\n", len(warnings))
	for i, w := range warnings {
		if i >= limit {
			fmt.Printf("  … and %d more\n", len(warnings)-i)
			break
		}
		fmt.Println("  -", w)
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
		"stats":  st,
		"doctor": site.Audit(s),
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

const watchRebuildDelay = 180 * time.Millisecond

// watchIgnoredDirs are never watched for changes and never trigger rebuilds.
var watchIgnoredDirs = map[string]struct{}{
	".git":             {},
	".obsidian":        {},
	".trash":           {},
	"node_modules":     {},
	".quartz-go-cache": {},
}

func cmdServe(args []string) error {
	var cf commonFlags
	fs := commandFlags("serve", &cf, true)
	port := 0
	host := ""
	noWatch := false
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
			_, _ = w.Write(rewriteNotFoundBase(b))
			return
		}
		http.NotFound(w, r)
	})
}

// rewriteNotFoundBase pins the 404 page's <base href> to "/" for the dev
// server. The dev server always serves the site at the root, even when
// site.baseUrl carries a production subpath, so the generated base prefix
// would point at a path the dev server does not mount.
func rewriteNotFoundBase(b []byte) []byte {
	const open = `<base href="`
	i := bytes.Index(b, []byte(open))
	if i < 0 {
		return b
	}
	start := i + len(open)
	j := bytes.IndexByte(b[start:], '"')
	if j < 0 {
		return b
	}
	out := make([]byte, 0, len(b)-(j-1))
	out = append(out, b[:start]...)
	out = append(out, '/')
	out = append(out, b[start+j:]...)
	return out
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
	sched := &rebuildScheduler{cfg: cfg}
	for {
		select {
		case ev, ok := <-watcher.Events:
			if !ok {
				return
			}
			if watchEventAction(cfg, ev) == ignoreWatchEvent {
				continue
			}
			if ev.Op&fsnotify.Create != 0 {
				if st, err := os.Stat(ev.Name); err == nil && st.IsDir() {
					addWatches(watcher, ev.Name, cfg.Out)
				}
			}
			sched.schedule()
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			fmt.Fprintln(os.Stderr, "watch error:", err)
		}
	}
}

type watchAction int

const (
	ignoreWatchEvent watchAction = iota
	rebuildWatchEvent
)

// watchEventAction decides whether an fsnotify event should trigger a rebuild.
// Filtering lives here (not in watchVault) so it can be tested without a real
// file watcher.
func watchEventAction(cfg *config.Config, ev fsnotify.Event) watchAction {
	if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) == 0 {
		return ignoreWatchEvent
	}
	if shouldIgnoreWatchPath(ev.Name, cfg.Out) {
		return ignoreWatchEvent
	}
	if !inVaultOrCustom(cfg, ev.Name) {
		return ignoreWatchEvent
	}
	return rebuildWatchEvent
}

// rebuildScheduler coalesces bursts of filesystem events into one rebuild.
type rebuildScheduler struct {
	cfg   *config.Config
	mu    sync.Mutex
	timer *time.Timer
}

func (s *rebuildScheduler) schedule() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(watchRebuildDelay, s.rebuild)
}

func (s *rebuildScheduler) rebuild() {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := time.Now()
	if _, err := site.Build(s.cfg, s.cfg.Out); err != nil {
		fmt.Fprintln(os.Stderr, "rebuild error:", err)
		return
	}
	fmt.Printf("rebuilt in %s\n", roundMS(time.Since(start)))
}

// inVaultOrCustom reports whether a watch event path belongs to the vault or is
// the custom.scss / custom-head.html file (the config directory is watched too,
// but only changes to those files should trigger a rebuild).
func inVaultOrCustom(cfg *config.Config, p string) bool {
	ap, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	for _, custom := range []string{cfg.CustomSCSS, cfg.CustomHead} {
		if custom == "" {
			continue
		}
		if c, err := filepath.Abs(custom); err == nil && ap == c {
			return true
		}
	}
	vault, err := filepath.Abs(cfg.Vault)
	if err != nil {
		return false
	}
	return withinDir(vault, ap)
}

// withinDir reports whether absPath is root or lies below it. Both paths must
// be absolute and cleaned, as returned by filepath.Abs.
func withinDir(root, absPath string) bool {
	if absPath == root {
		return true
	}
	if root == string(filepath.Separator) {
		// A filesystem root does not get a second separator appended.
		return strings.HasPrefix(absPath, root)
	}
	return strings.HasPrefix(absPath, root+string(filepath.Separator))
}

func addWatches(w *fsnotify.Watcher, root, outDir string) {
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if _, skip := watchIgnoredDirs[d.Name()]; skip {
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
	if withinDir(ao, ap) {
		return true
	}
	for _, part := range strings.Split(filepath.ToSlash(ap), "/") {
		if _, skip := watchIgnoredDirs[part]; skip {
			return true
		}
	}
	return false
}
