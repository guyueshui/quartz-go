// Package glob implements the small glob dialect used by quartz-go config:
// `*` matches within a path segment, `**` matches across segments, `?` matches
// one non-slash character. Patterns without a slash are matched against the
// base name by callers that need "any depth" semantics.
package glob

import (
	"path"
	"regexp"
	"strings"
	"sync"
)

// cache maps pattern -> *regexp.Regexp. Patterns come from config and rarely
// change, so compiling each one once is enough.
var cache sync.Map

// Match reports whether name matches pattern.
func Match(pattern, name string) bool {
	return compile(pattern).MatchString(name)
}

// MatchRel reports whether a slash-separated, relative path matches pattern
// using quartz-go's shared rule convention: a pattern containing "/" matches
// the full relative path; any other pattern matches the base name at any
// depth. Surrounding whitespace and a trailing "/" are ignored.
func MatchRel(pattern, rel string) bool {
	p := normalizePattern(pattern)
	if p == "" {
		return false
	}
	if strings.Contains(p, "/") {
		return Match(p, rel)
	}
	return Match(p, path.Base(rel))
}

func normalizePattern(raw string) string {
	return strings.TrimSuffix(strings.TrimSpace(raw), "/")
}

func compile(pattern string) *regexp.Regexp {
	if v, ok := cache.Load(pattern); ok {
		return v.(*regexp.Regexp)
	}
	re := compilePattern(pattern)
	actual, _ := cache.LoadOrStore(pattern, re)
	return actual.(*regexp.Regexp)
}

// compilePattern translates a glob pattern into a regular expression. A
// pattern that does not form a valid regular expression falls back to a
// literal match of the normalized pattern.
func compilePattern(pattern string) *regexp.Regexp {
	p := strings.TrimPrefix(pattern, "./")
	if re, err := regexp.Compile(translate(p)); err == nil {
		return re
	}
	return regexp.MustCompile(`^` + regexp.QuoteMeta(p) + `$`)
}

func translate(p string) string {
	var b strings.Builder
	b.WriteString("^")
	rs := []rune(p)
	for i := 0; i < len(rs); i++ {
		switch c := rs[i]; c {
		case '*':
			if i+1 < len(rs) && rs[i+1] == '*' {
				i++
				if i+1 < len(rs) && rs[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?")
				} else {
					b.WriteString(".*")
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		case '[':
			end := i + 1
			if end < len(rs) && (rs[end] == '!' || rs[end] == '^') {
				end++
			}
			for end < len(rs) && rs[end] != ']' {
				end++
			}
			if end == len(rs) {
				b.WriteString(`\[`)
				continue
			}
			class := strings.Replace(string(rs[i:end+1]), "[!", "[^", 1)
			b.WriteString(class)
			i = end
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	return b.String()
}
