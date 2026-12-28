package site

import (
	"strconv"
	"strings"
	"time"
)

const defaultFooterHTML = `<p>Created with <a href="https://github.com/yychi/quartz-go">quartz-go</a></p>
      <ul>
        <li><a href="https://quartz.jzhao.xyz/">Quartz</a></li>
        <li><a href="https://github.com/yychi/quartz-go">GitHub</a></li>
      </ul>`

// renderFooter returns the HTML placed inside <footer> on every page.
//
// Supported placeholders in footer.content:
//
//	{since}  start year (current year when footer.since is unset)
//	{year}   current year
//	{years}  "since - year", or just the year when both are equal
func (s *Site) renderFooter() string {
	f := s.Cfg.Footer
	now := time.Now().Year()
	since := f.Since
	if since == 0 {
		since = now
	}
	years := strconv.Itoa(now)
	if since < now {
		years = strconv.Itoa(since) + " - " + strconv.Itoa(now)
	}
	if strings.TrimSpace(f.Content) == "" {
		if f.Since == 0 {
			return defaultFooterHTML
		}
		return "© " + years
	}
	r := strings.NewReplacer(
		"{years}", years,
		"{since}", strconv.Itoa(since),
		"{year}", strconv.Itoa(now),
	)
	return r.Replace(f.Content)
}
