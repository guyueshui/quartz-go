// Package frontmatter splits an Obsidian note into YAML frontmatter and body.
package frontmatter

import (
	"bytes"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Result is the outcome of Split. When Has is false, Body is the full source
// (with a leading UTF-8 BOM removed) so callers can render it as markdown.
type Result struct {
	Data map[string]any
	Body []byte
	Has  bool
}

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// Split extracts a leading YAML frontmatter block. If the block is missing or
// malformed, Has is false and the full source is returned as Body. Malformed
// YAML returns a non-nil error together with the unmodified body, allowing
// callers to warn and continue.
func Split(src []byte) (Result, error) {
	src = bytes.TrimPrefix(src, utf8BOM)
	if !startsWithDelimiter(src) {
		return Result{Body: src}, nil
	}
	rest := src[firstLineLen(src):]
	yml, body, ok := closingDelimiter(rest)
	if !ok {
		return Result{Body: src}, nil
	}
	data := map[string]any{}
	if len(bytes.TrimSpace(yml)) > 0 {
		if err := yaml.Unmarshal(yml, &data); err != nil {
			return Result{Body: src}, fmt.Errorf("yaml: %w", err)
		}
	}
	if data == nil {
		data = map[string]any{}
	}
	return Result{Data: data, Body: body, Has: true}, nil
}

// closingDelimiter finds the first "---" line in rest (the text after the
// opening delimiter). It returns the YAML between the delimiters and the body
// after the closing line.
func closingDelimiter(rest []byte) (yml, body []byte, ok bool) {
	offset := 0
	for search := rest; len(search) > 0; {
		line, n := nextLine(search)
		if isDelimiter(line) {
			return rest[:offset], rest[offset+n:], true
		}
		offset += n
		search = search[n:]
	}
	return nil, nil, false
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

// StringsFrom accepts a YAML string or list and returns it as a string slice.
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
	v, ok := lookup(data, key)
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
	_, ok := lookup(data, key)
	return ok
}

// lookup finds key in frontmatter data, falling back to a case-insensitive
// match because Obsidian property names are case-insensitive.
func lookup(data map[string]any, key string) (any, bool) {
	if data == nil {
		return nil, false
	}
	if v, ok := data[key]; ok {
		return v, true
	}
	for k, v := range data {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	return nil, false
}
