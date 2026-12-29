package ofm

import (
	"bytes"
	"strings"
)

var commentMarker = []byte("%%")

// StripComments removes Obsidian comments (`%% ... %%`, inline or multi-line)
// while preserving fenced code blocks and inline code spans. Newlines inside a
// removed comment are kept so surrounding line structure stays stable.
func StripComments(src []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(src))

	var st commentStripper
	for _, line := range bytes.SplitAfter(src, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		st.writeLine(&out, line)
	}
	return out.Bytes()
}

// commentStripper carries the comment/fence state across lines.
type commentStripper struct {
	inComment bool
	fenceChar byte
	fenceLen  int
}

func (st *commentStripper) writeLine(out *bytes.Buffer, line []byte) {
	if st.fenceLen > 0 {
		out.Write(line)
		if fenceClose(line, st.fenceChar, st.fenceLen) {
			st.fenceLen = 0
		}
		return
	}
	if !st.inComment {
		if c, n, ok := fenceOpen(line); ok {
			st.fenceChar, st.fenceLen = c, n
			out.Write(line)
			return
		}
	}
	st.writeText(out, line)
}

// writeText scans one line outside fenced code, copying code spans verbatim
// and dropping comment bodies while preserving the newline that ends them.
func (st *commentStripper) writeText(out *bytes.Buffer, line []byte) {
	for i := 0; i < len(line); {
		if st.inComment {
			j := bytes.Index(line[i:], commentMarker)
			if j < 0 {
				if line[len(line)-1] == '\n' {
					out.WriteByte('\n')
				}
				return
			}
			st.inComment = false
			i += j + len(commentMarker)
			continue
		}
		if line[i] == '`' {
			run := backtickRun(line, i)
			if end := codeSpanEnd(line, i+run, run); end >= 0 {
				out.Write(line[i:end])
				i = end
			} else {
				out.Write(line[i : i+run])
				i += run
			}
			continue
		}
		if bytes.HasPrefix(line[i:], commentMarker) {
			st.inComment = true
			i += len(commentMarker)
			continue
		}
		out.WriteByte(line[i])
		i++
	}
}

// backtickRun returns the length of the backtick run starting at line[i].
func backtickRun(line []byte, i int) int {
	n := 0
	for i+n < len(line) && line[i+n] == '`' {
		n++
	}
	return n
}

// codeSpanEnd returns the index just past the closing run of exactly run
// backticks, or -1 when the span is not closed on this line.
func codeSpanEnd(line []byte, from, run int) int {
	for j := from; j < len(line); j++ {
		if line[j] != '`' {
			continue
		}
		k := j + backtickRun(line, j)
		if k-j == run {
			return k
		}
		j = k - 1
	}
	return -1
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
