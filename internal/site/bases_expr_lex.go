package site

// Bases expressions, part 2: tokenizer. The grammar is deliberately small —
// identifiers (dotted paths such as file.name or formula.x), string and
// number literals, and the operators () , ! < > - plus the two-character
// forms == != <= >= && ||.

import (
	"strings"
	"unicode"
)

const (
	baseTokIdent = "id"
	baseTokStr   = "str"
	baseTokNum   = "num"
	baseTokOp    = "op"
)

type baseTok struct {
	kind string // baseTokIdent, baseTokStr, baseTokNum or baseTokOp
	val  string
}

// baseTwoCharOps are the operators that must be scanned before single-char
// operators so "==" is not read as two "=" tokens (which are not operators).
var baseTwoCharOps = map[string]bool{
	"==": true, "!=": true, "<=": true, ">=": true, "&&": true, "||": true,
}

// baseSingleCharOps are the operator characters that produce a token.
const baseSingleCharOps = "()!,<>-"

func tokenizeBaseExpr(s string) []baseTok {
	var toks []baseTok
	rs := []rune(s)
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case unicode.IsSpace(r):
			i++
		case isBaseQuote(r):
			tok, next := scanBaseString(rs, i)
			toks = append(toks, tok)
			i = next
		case unicode.IsDigit(r):
			start := i
			for i < len(rs) && (unicode.IsDigit(rs[i]) || rs[i] == '.') {
				i++
			}
			toks = append(toks, baseTok{kind: baseTokNum, val: string(rs[start:i])})
		case unicode.IsLetter(r) || r == '_' || r == '$':
			start := i
			for i < len(rs) && (unicode.IsLetter(rs[i]) || unicode.IsDigit(rs[i]) || rs[i] == '_' || rs[i] == '.' || rs[i] == '$') {
				i++
			}
			toks = append(toks, baseTok{kind: baseTokIdent, val: string(rs[start:i])})
		default:
			if i+1 < len(rs) {
				if two := string(rs[i : i+2]); baseTwoCharOps[two] {
					toks = append(toks, baseTok{kind: baseTokOp, val: two})
					i += 2
					continue
				}
			}
			if strings.ContainsRune(baseSingleCharOps, r) {
				toks = append(toks, baseTok{kind: baseTokOp, val: string(r)})
			}
			i++
		}
	}
	return toks
}

func isBaseQuote(r rune) bool {
	return r == '"' || r == '\''
}

// scanBaseString scans a single- or double-quoted string starting at i (which
// must point at the opening quote) and returns the token plus the next index.
// Supported escapes are \n, \t and \<any other char>, which yields that char
// verbatim; an unterminated string ends at end of input.
func scanBaseString(rs []rune, i int) (baseTok, int) {
	quote := rs[i]
	i++
	var b strings.Builder
	for i < len(rs) && rs[i] != quote {
		if rs[i] == '\\' && i+1 < len(rs) {
			i++
			switch rs[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteRune(rs[i])
			}
			i++
			continue
		}
		b.WriteRune(rs[i])
		i++
	}
	if i < len(rs) {
		i++
	}
	return baseTok{kind: baseTokStr, val: b.String()}, i
}
