package vault

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestParseGitModifiedDates(t *testing.T) {
	out := []byte("@@1700000000\x00\na.md\x00dir/\xe4\xb8\xad\xe6\x96\x87 \xe7\xa9\xba\xe6\xa0\xbc.md\x00" +
		"@@1600000000\x00\na.md\x00b.md\x00" +
		"@@bad\x00\na.md\x00")
	got := parseGitModifiedDates(out)
	if len(got) != 3 {
		t.Fatalf("got %d entries, want 3: %v", len(got), got)
	}
	// Newest commit wins: later entries for the same path are ignored.
	if want := time.Unix(1700000000, 0); !got["a.md"].Equal(want) {
		t.Errorf("a.md = %v, want %v", got["a.md"], want)
	}
	if want := time.Unix(1600000000, 0); !got["b.md"].Equal(want) {
		t.Errorf("b.md = %v, want %v", got["b.md"], want)
	}
	if _, ok := got["dir/中文 空格.md"]; !ok {
		t.Errorf("unicode path with space missing: %v", got)
	}
}

func TestGitModifiedDates(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	vault := filepath.Join(root, "sub", "vault")
	if err := os.MkdirAll(vault, 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", ".")
	run("config", "user.email", "t@example.com")
	run("config", "user.name", "t")
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("sub/vault/note.md", "one")
	write("sub/vault/中文 空格.md", "one")
	write("other.md", "one")
	run("add", "-A")
	run("commit", "-qm", "first")
	write("sub/vault/note.md", "two")
	run("commit", "-qam", "second")

	got := GitModifiedDates(vault)
	if got == nil {
		t.Fatal("GitModifiedDates returned nil inside a git repo")
	}
	if _, ok := got["note.md"]; !ok {
		t.Errorf("note.md missing: %v", got)
	}
	if _, ok := got["中文 空格.md"]; !ok {
		t.Errorf("unicode path missing: %v", got)
	}
	if _, ok := got["other.md"]; ok {
		t.Errorf("path outside the vault leaked in: %v", got)
	}
	for p := range got {
		if filepath.IsAbs(p) {
			t.Errorf("path should be vault-relative, got %q", p)
		}
	}

	// Not a git work tree → nil, callers fall back to filesystem dates.
	plain := t.TempDir()
	if got := GitModifiedDates(plain); got != nil {
		t.Errorf("outside git: want nil, got %v", got)
	}
}
