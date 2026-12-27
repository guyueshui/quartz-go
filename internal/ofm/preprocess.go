package ofm

import (
	"bytes"
	"strings"
)

// StripComments removes Obsidian comments (`%% ... %%`, inline or multi-line)
// while preserving fenced code blocks and inline code spans. Newlines inside a
// removed comment are kept so surrounding line structure stays stable.
func StripComments(src []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(src))

	inComment := false
	var fenceChar byte
	fenceLen := 0

	lines := bytes.SplitAfter(src, []byte("\n"))
	for _, line := range lines {
		if len(line) == 0 {
			continue
		}
		if !inComment && fenceLen == 0 {
			if c, n, ok := fenceOpen(line); ok {
				fenceChar, fenceLen = c, n
				out.Write(line)
				continue
			}
		}
		if fenceLen > 0 {
			out.Write(line)
			if fenceClose(line, fenceChar, fenceLen) {
				fenceLen = 0
			}
			continue
		}
		i := 0
		for i < len(line) {
			if inComment {
				j := bytes.Index(line[i:], []byte("%%"))
				if j < 0 {
					if line[len(line)-1] == '\n' {
						out.WriteByte('\n')
					}
					i = len(line)
					continue
				}
				inComment = false
				i += j + 2
				continue
			}
			// inline code span: copy verbatim until matching run
			if line[i] == '`' {
				run := 0
				for i+run < len(line) && line[i+run] == '`' {
					run++
				}
				// find a closing run of exactly run backticks on this line
				closeAt := -1
				for j := i + run; j < len(line); j++ {
					if line[j] != '`' {
						continue
					}
					k := j
					for k < len(line) && line[k] == '`' {
						k++
					}
					if k-j == run {
						closeAt = k
					}
					j = k - 1
					if closeAt >= 0 {
						break
					}
				}
				if closeAt >= 0 {
					out.Write(line[i:closeAt])
					i = closeAt
					continue
				}
				out.Write(line[i : i+run])
				i += run
				continue
			}
			if i+1 < len(line) && line[i] == '%' && line[i+1] == '%' {
				inComment = true
				i += 2
				continue
			}
			out.WriteByte(line[i])
			i++
		}
	}
	return out.Bytes()
}

func fenceOpen(line []byte) (byte, int, bool) {
	t := bytes.TrimLeft(line, " \t")
	if len(t) < 3 || (t[0] != '`' && t[0] != '~') {
		return 0, 0, false
	}
	c := t[0]
	n := 0
	for n < len(t) && t[n] == c {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	return c, n, true
}

func fenceClose(line []byte, c byte, n int) bool {
	t := bytes.TrimLeft(line, " \t")
	i := 0
	for i < len(t) && t[i] == c {
		i++
	}
	if i < n {
		return false
	}
	return strings.TrimSpace(string(t[i:])) == ""
}
