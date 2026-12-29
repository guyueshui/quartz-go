package vault

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// GitModifiedDates returns the last commit time (committer date) of every
// tracked path under root that git reports. Paths are relative to root and
// slash separated, matching File.RelPath.
//
// It returns nil when root is not inside a git work tree, git is missing, or
// the history cannot be read; callers fall back to filesystem timestamps.
// Only the work tree root's history is queried so a vault nested in a larger
// repository still gets dates relative to its own paths.
func GitModifiedDates(root string) map[string]time.Time {
	top, ok := gitTopLevel(root)
	if !ok {
		return nil
	}
	relRoot, err := filepath.Rel(top, root)
	if err != nil {
		return nil
	}
	// --relative=<vault path from the work tree root> makes git print every
	// path relative to the vault, including files from commits that also
	// touched files outside it.
	args := []string{"-c", "core.quotePath=false", "log", "-z", "--format=@@%ct", "--name-only"}
	rel := filepath.ToSlash(relRoot)
	if rel == "." {
		rel = ""
	}
	args = append(args, "--relative="+rel, "--", ".")
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return nil
	}
	return parseGitModifiedDates(out)
}

func gitTopLevel(dir string) (string, bool) {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	top := strings.TrimSpace(string(out))
	return top, top != ""
}

// parseGitModifiedDates reads `git log -z --format=@@%ct --name-only
// --relative` output. The log lists newest commits first, so the first time
// seen for a path is its last modification.
func parseGitModifiedDates(out []byte) map[string]time.Time {
	dates := make(map[string]time.Time)
	var ts time.Time
	for _, field := range bytes.Split(out, []byte{0}) {
		field = bytes.TrimLeft(field, "\n")
		if len(field) == 0 {
			continue
		}
		if bytes.HasPrefix(field, []byte("@@")) {
			if sec, err := strconv.ParseInt(string(field[2:]), 10, 64); err == nil {
				ts = time.Unix(sec, 0)
			}
			continue
		}
		if ts.IsZero() {
			continue
		}
		p := strings.ReplaceAll(string(field), "\\", "/")
		if _, seen := dates[p]; !seen {
			dates[p] = ts
		}
	}
	return dates
}
