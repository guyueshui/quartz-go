package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fsnotify/fsnotify"

	"github.com/yychi/quartz-go/internal/config"
)

func TestRunDispatch(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
		wantErr  string
	}{
		{
			name:     "no args prints usage",
			args:     nil,
			wantCode: 1,
			wantOut:  "Usage:",
		},
		{
			name:     "help",
			args:     []string{"--help"},
			wantCode: 0,
			wantOut:  "Usage:",
		},
		{
			name:     "version",
			args:     []string{"version"},
			wantCode: 0,
			wantOut:  "quartz-go " + version,
		},
		{
			name:     "version flag",
			args:     []string{"-v"},
			wantCode: 0,
			wantOut:  "quartz-go " + version,
		},
		{
			name:     "unknown command",
			args:     []string{"nope"},
			wantCode: 1,
			wantOut:  "Usage:",
			wantErr:  `unknown command "nope"`,
		},
		{
			name:     "command error is reported",
			args:     []string{"build", "--config", filepath.Join(t.TempDir(), "missing.yaml")},
			wantCode: 1,
			wantErr:  "error:",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if code := run(c.args, &out, &errOut); code != c.wantCode {
				t.Errorf("exit code = %d, want %d", code, c.wantCode)
			}
			if c.wantOut != "" && !strings.Contains(out.String(), c.wantOut) {
				t.Errorf("stdout = %q, want substring %q", out.String(), c.wantOut)
			}
			if c.wantErr != "" && !strings.Contains(errOut.String(), c.wantErr) {
				t.Errorf("stderr = %q, want substring %q", errOut.String(), c.wantErr)
			}
			if c.wantErr == "" && errOut.Len() != 0 {
				t.Errorf("unexpected stderr: %q", errOut.String())
			}
		})
	}
}

func writeTestFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadConfigDefaultsWithoutConfigFile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	cfg, err := loadConfig(&commonFlags{})
	if err != nil {
		t.Fatal(err)
	}
	if want := dir; cfg.Vault != want {
		t.Errorf("Vault = %q, want %q", cfg.Vault, want)
	}
	if want := filepath.Join(dir, "public"); cfg.Out != want {
		t.Errorf("Out = %q, want %q", cfg.Out, want)
	}
	// Convention files are resolved by config.Load only when a config file
	// exists; without one they stay relative to the working directory.
	if cfg.CustomSCSS != "custom.scss" || cfg.CustomHead != "custom-head.html" || cfg.UserStatic != "static" {
		t.Errorf("custom paths = %q/%q/%q", cfg.CustomSCSS, cfg.CustomHead, cfg.UserStatic)
	}
	if cfg.Site.Title != "Notes" || cfg.Dev.Port != 8080 || cfg.Dev.Host != "127.0.0.1" {
		t.Errorf("defaults not applied: title=%q dev=%+v", cfg.Site.Title, cfg.Dev)
	}
}

func TestLoadConfigFlagsOverrideConfig(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "quartz-go.yaml"), "vault: from-config\nout: from-config-out\nsite:\n  title: Configured\n")
	t.Chdir(dir)
	cfg, err := loadConfig(&commonFlags{vault: "cli-vault", out: "cli-out"})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "cli-vault"); cfg.Vault != want {
		t.Errorf("Vault = %q, want %q", cfg.Vault, want)
	}
	if want := filepath.Join(dir, "cli-out"); cfg.Out != want {
		t.Errorf("Out = %q, want %q", cfg.Out, want)
	}
	if cfg.Site.Title != "Configured" {
		t.Errorf("Site.Title = %q, want Configured", cfg.Site.Title)
	}
}

func TestLoadConfigResolvesConfigRelativePaths(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "configs", "site.yaml")
	writeTestFile(t, cfgFile, "vault: ./vault\nout: ./public\n")
	t.Chdir(dir)
	cfg, err := loadConfig(&commonFlags{config: filepath.Join("configs", "site.yaml")})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "configs", "vault"); cfg.Vault != want {
		t.Errorf("Vault = %q, want %q", cfg.Vault, want)
	}
	if want := filepath.Join(dir, "configs", "public"); cfg.Out != want {
		t.Errorf("Out = %q, want %q", cfg.Out, want)
	}
	if want := filepath.Join("configs", "custom.scss"); cfg.CustomSCSS != want {
		t.Errorf("CustomSCSS = %q, want %q", cfg.CustomSCSS, want)
	}
}

func TestLoadConfigExplicitOverrideWinsOverConfigOut(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "configs", "site.yaml")
	writeTestFile(t, cfgFile, "vault: ./vault\nout: ./public\n")
	t.Chdir(dir)
	cfg, err := loadConfig(&commonFlags{config: cfgFile, out: "my-out"})
	if err != nil {
		t.Fatal(err)
	}
	// --out is resolved against the working directory, not the config dir.
	if want := filepath.Join(dir, "my-out"); cfg.Out != want {
		t.Errorf("Out = %q, want %q", cfg.Out, want)
	}
}

func TestLoadConfigMissingAndInvalidConfig(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if _, err := loadConfig(&commonFlags{config: filepath.Join(dir, "missing.yaml")}); err == nil {
		t.Error("missing explicit config should fail")
	}
	bad := filepath.Join(dir, "bad.yaml")
	writeTestFile(t, bad, "publish:\n  default: maybe\n")
	if _, err := loadConfig(&commonFlags{config: bad}); err == nil {
		t.Error("invalid config should fail validation")
	}
}

func TestLoadConfigAbsoluteOverrideIsCleaned(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	// filepath.Abs cleans the path, matching the historical --vault/--out
	// behavior even when the override is already absolute.
	override := dir + string(filepath.Separator) + "a" + string(filepath.Separator) + ".." + string(filepath.Separator) + "b"
	cfg, err := loadConfig(&commonFlags{vault: override, out: override})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "b"); cfg.Vault != want {
		t.Errorf("Vault = %q, want %q", cfg.Vault, want)
	}
	if want := filepath.Join(dir, "b"); cfg.Out != want {
		t.Errorf("Out = %q, want %q", cfg.Out, want)
	}
}

func TestWatchPathFilters(t *testing.T) {
	base := t.TempDir()
	vault := filepath.Join(base, "vault")
	out := filepath.Join(base, "out")
	scss := filepath.Join(base, "custom.scss")
	head := filepath.Join(base, "custom-head.html")
	cfg := &config.Config{Vault: vault, Out: out, CustomSCSS: scss, CustomHead: head}

	inside := []struct {
		path string
		want bool
	}{
		{vault, true},
		{filepath.Join(vault, "note.md"), true},
		{filepath.Join(vault, "sub", "deep", "note.md"), true},
		{filepath.Join(base, "vault2", "note.md"), false}, // sibling with a shared prefix
		{scss, true},
		{head, true},
		{filepath.Join(base, "other.scss"), false},
	}
	for _, c := range inside {
		if got := inVaultOrCustom(cfg, c.path); got != c.want {
			t.Errorf("inVaultOrCustom(%q) = %v, want %v", c.path, got, c.want)
		}
	}

	ignored := []struct {
		path string
		want bool
	}{
		{out, true},
		{filepath.Join(out, "static", "style.css"), true},
		{filepath.Join(base, "out2", "style.css"), false},
		{filepath.Join(vault, ".git", "config"), true},
		{filepath.Join(vault, ".obsidian", "app.json"), true},
		{filepath.Join(vault, ".trash", "note.md"), true},
		{filepath.Join(vault, "node_modules", "x.js"), true},
		{filepath.Join(vault, ".quartz-go-cache", "x"), true},
		{filepath.Join(vault, "note.md"), false},
		{filepath.Join(vault, "git", "note.md"), false},
	}
	for _, c := range ignored {
		if got := shouldIgnoreWatchPath(c.path, out); got != c.want {
			t.Errorf("shouldIgnoreWatchPath(%q) = %v, want %v", c.path, got, c.want)
		}
	}

	// A filesystem root works as a prefix: vault "/" contains every absolute
	// path, and out "/" suppresses every event.
	rootCfg := &config.Config{Vault: "/", Out: "/"}
	if !inVaultOrCustom(rootCfg, "/anywhere/note.md") {
		t.Error(`inVaultOrCustom with vault "/" should accept any absolute path`)
	}
	if !shouldIgnoreWatchPath("/anywhere/note.md", "/") {
		t.Error(`shouldIgnoreWatchPath with out "/" should ignore any absolute path`)
	}
}

func TestWatchEventAction(t *testing.T) {
	base := t.TempDir()
	cfg := &config.Config{
		Vault:      filepath.Join(base, "vault"),
		Out:        filepath.Join(base, "out"),
		CustomSCSS: filepath.Join(base, "custom.scss"),
		CustomHead: filepath.Join(base, "custom-head.html"),
	}
	cases := []struct {
		name string
		ev   fsnotify.Event
		want watchAction
	}{
		{"write in vault", fsnotify.Event{Name: filepath.Join(cfg.Vault, "a.md"), Op: fsnotify.Write}, rebuildWatchEvent},
		{"create in vault", fsnotify.Event{Name: filepath.Join(cfg.Vault, "new"), Op: fsnotify.Create}, rebuildWatchEvent},
		{"remove in vault", fsnotify.Event{Name: filepath.Join(cfg.Vault, "a.md"), Op: fsnotify.Remove}, rebuildWatchEvent},
		{"rename in vault", fsnotify.Event{Name: filepath.Join(cfg.Vault, "a.md"), Op: fsnotify.Rename}, rebuildWatchEvent},
		{"chmod ignored", fsnotify.Event{Name: filepath.Join(cfg.Vault, "a.md"), Op: fsnotify.Chmod}, ignoreWatchEvent},
		{"no op ignored", fsnotify.Event{Name: filepath.Join(cfg.Vault, "a.md")}, ignoreWatchEvent},
		{"output ignored", fsnotify.Event{Name: filepath.Join(cfg.Out, "index.html"), Op: fsnotify.Write}, ignoreWatchEvent},
		{"outside ignored", fsnotify.Event{Name: filepath.Join(base, "other.txt"), Op: fsnotify.Write}, ignoreWatchEvent},
		{"custom scss", fsnotify.Event{Name: cfg.CustomSCSS, Op: fsnotify.Write}, rebuildWatchEvent},
		{"custom head", fsnotify.Event{Name: cfg.CustomHead, Op: fsnotify.Write}, rebuildWatchEvent},
		{"git dir ignored", fsnotify.Event{Name: filepath.Join(cfg.Vault, ".git", "HEAD"), Op: fsnotify.Write}, ignoreWatchEvent},
	}
	for _, c := range cases {
		if got := watchEventAction(cfg, c.ev); got != c.want {
			t.Errorf("%s: action = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestWithinDir(t *testing.T) {
	cases := []struct {
		root, path string
		want       bool
	}{
		{"/a/b", "/a/b", true},
		{"/a/b", "/a/b/c", true},
		{"/a/b", "/a/bc", false},
		{"/a/b", "/a", false},
		{"/", "/", true},
		{"/", "/x", true},
		{"/", "/a/b/c", true},
	}
	for _, c := range cases {
		if got := withinDir(c.root, c.path); got != c.want {
			t.Errorf("withinDir(%q, %q) = %v, want %v", c.root, c.path, got, c.want)
		}
	}
}

func TestNewStaticHandler(t *testing.T) {
	base := t.TempDir()
	out := filepath.Join(base, "out")
	writeTestFile(t, filepath.Join(out, "index.html"), "home")
	writeTestFile(t, filepath.Join(out, "notes", "a.html"), "page a")
	writeTestFile(t, filepath.Join(out, "notes", "b", "index.html"), "page b")
	writeTestFile(t, filepath.Join(out, "404.html"), "not found")
	writeTestFile(t, filepath.Join(base, "outside.txt"), "secret")

	h := newStaticHandler(out)
	cases := []struct {
		name       string
		target     string
		wantStatus int
		wantBody   string
	}{
		{"root", "/", http.StatusOK, "home"},
		{"extensionless", "/notes/a", http.StatusOK, "page a"},
		{"withExtension", "/notes/a.html", http.StatusOK, "page a"},
		{"folderIndex", "/notes/b/", http.StatusOK, "page b"},
		{"custom404", "/missing", http.StatusNotFound, "not found"},
		{"traversal", "/../outside.txt", http.StatusNotFound, "not found"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, c.target, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != c.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, c.wantStatus)
			}
			if strings.TrimSpace(rec.Body.String()) != c.wantBody {
				t.Errorf("body = %q, want %q", rec.Body.String(), c.wantBody)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
				t.Errorf("Cache-Control = %q, want no-cache", got)
			}
		})
	}

	if err := os.Remove(filepath.Join(out, "404.html")); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("without 404.html: status = %d, want 404", rec.Code)
	}
}

func TestStaticHandlerRewritesNotFoundBase(t *testing.T) {
	out := t.TempDir()
	writeTestFile(t, filepath.Join(out, "404.html"),
		`<html><head><base href="/quartz/"><title>404</title></head><body>missing</body></html>`)
	h := newStaticHandler(out)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/a/b/c-missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `<base href="/">`) {
		t.Errorf("dev 404 should use <base href=\"/\">, got %q", body)
	}
	if strings.Contains(body, `/quartz/`) {
		t.Errorf("dev 404 should not keep production base prefix, got %q", body)
	}
}
