// Package frontmatter splits an Obsidian note into YAML frontmatter and body.
package frontmatter

import (
	"bytes"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

type Result struct {
	Data map[string]any
	Body []byte
	Has  bool
}

// Split extracts a leading YAML frontmatter block. If the block is missing or
// malformed, Has is false and the full source is returned as Body. Malformed
// YAML returns a non-nil error together with the unmodified body, allowing
// callers to warn and continue.
func Split(src []byte) (Result, error) {
	src = bytes.TrimPrefix(src, []byte{0xEF, 0xBB, 0xBF})
	res := Result{Body: src}
	if !startsWithDelimiter(src) {
		return res, nil
	}
	rest := src[firstLineLen(src):]
	// Find closing "---" line.
	search := rest
	offset := 0
	for {
		line, n := nextLine(search)
		if n == 0 {
			return res, nil
		}
		if isDelimiter(line) {
			yml := rest[:offset]
			body := rest[offset+n:]
			res.Has = true
			res.Body = body
			data := map[string]any{}
			if len(bytes.TrimSpace(yml)) > 0 {
				if err := yaml.Unmarshal(yml, &data); err != nil {
					res.Has = false
					res.Body = src
					return res, fmt.Errorf("yaml: %w", err)
				}
			}
			if data == nil {
				data = map[string]any{}
			}
			res.Data = data
			return res, nil
		}
		offset += n
		search = search[n:]
	}
}

func firstLineLen(b []byte) int {
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		return i + 1
	}
	return len(b)
}

func nextLine(b []byte) (line []byte, n int) {
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		return b[:i], i + 1
	}
	return b, len(b)
}

func startsWithDelimiter(b []byte) bool {
	line, _ := nextLine(b)
	return isDelimiter(line)
}

func isDelimiter(line []byte) bool {
	return strings.TrimRight(string(line), "\r \t") == "---"
}

// StringsFrom accepts a YAML string or list return it as a string slice.
func StringsFrom(v any) []string {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		// Obsidian allows comma separated tags in a string; keep whole string
		// when there is no comma.
		parts := strings.Split(x, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if s, ok := e.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return []string{fmt.Sprint(x)}
	}
}

// GetString returns a trimmed scalar string for a frontmatter key.
func GetString(data map[string]any, key string) string {
	if data == nil {
		return ""
	}
	v, ok := data[key]
	if !ok {
		for k, vv := range data {
			if strings.EqualFold(k, key) {
				v = vv
				ok = true
				break
			}
		}
	}
	if !ok || v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case []any:
		if len(x) > 0 {
			return strings.TrimSpace(fmt.Sprint(x[0]))
		}
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

// Exists reports whether key is present in frontmatter.
func Exists(data map[string]any, key string) bool {
	if data == nil {
		return false
	}
	if _, ok := data[key]; ok {
		return true
	}
	for k := range data {
		if strings.EqualFold(k, key) {
			return true
		}
	}
	return false
}
