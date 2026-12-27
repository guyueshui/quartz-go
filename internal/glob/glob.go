// Package glob implements the small glob dialect used by quartz-go config:
// `*` matches within a path segment, `**` matches across segments, `?` matches
// one non-slash character. Patterns without a slash are matched against the
// base name by callers that need "any depth" semantics.
package glob

import (
	"regexp"
	"strings"
	"sync"
)

var cache sync.Map // pattern -> *regexp.Regexp

// Match reports whether name matches pattern.
func Match(pattern, name string) bool {
	return compile(pattern).MatchString(name)
}

func compile(pattern string) *regexp.Regexp {
	if v, ok := cache.Load(pattern); ok {
		return v.(*regexp.Regexp)
	}
	p := strings.TrimPrefix(pattern, "./")
	var b strings.Builder
	b.WriteString("^")
	rs := []rune(p)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch c {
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
			j := i + 1
			if j < len(rs) && (rs[j] == '!' || rs[j] == '^') {
				j++
			}
			for j < len(rs) && rs[j] != ']' {
				j++
			}
			if j < len(rs) {
				class := string(rs[i : j+1])
				class = strings.Replace(class, "[!", "[^", 1)
				b.WriteString(class)
				i = j
			} else {
				b.WriteString(`\[`)
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		// Fall back to a literal match; the config validator reports bad
		// patterns separately when it can.
		re = regexp.MustCompile(`^` + regexp.QuoteMeta(pattern) + `$`)
	}
	cache.Store(pattern, re)
	return re
}
