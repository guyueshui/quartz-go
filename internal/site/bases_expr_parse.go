package site

// Bases expressions, part 3: recursive-descent parser. Evaluation is eager
// (no short-circuit) and happens while parsing, so each parse method returns
// the value of the sub-expression it parsed. Precedence, low to high:
// ||, &&, !, comparisons, unary -, primary.

import (
	"fmt"
	"strconv"
)

type baseParser struct {
	toks []baseTok
	pos  int
	ctx  *baseCtx
}

func (p *baseParser) peek() (baseTok, bool) {
	if p.pos >= len(p.toks) {
		return baseTok{}, false
	}
	return p.toks[p.pos], true
}

func (p *baseParser) next() baseTok {
	t := p.toks[p.pos]
	p.pos++
	return t
}

// peekOp reports whether the next token is the given operator, without
// consuming it.
func (p *baseParser) peekOp(op string) bool {
	t, ok := p.peek()
	return ok && t.kind == baseTokOp && t.val == op
}

// peekVal reports whether the next token's text equals val, regardless of its
// kind. The and/or loops historically keyed on the value alone; keep that so
// odd token streams parse exactly as before.
func (p *baseParser) peekVal(val string) bool {
	t, ok := p.peek()
	return ok && t.val == val
}

// peekOpAny reports whether the next token is one of the given operators,
// without consuming it. An empty result means no operator matches.
func (p *baseParser) peekOpAny(ops ...string) string {
	t, ok := p.peek()
	if !ok || t.kind != baseTokOp {
		return ""
	}
	for _, op := range ops {
		if t.val == op {
			return op
		}
	}
	return ""
}

func evalBaseExpr(src string, ctx *baseCtx) (any, error) {
	p := &baseParser{toks: tokenizeBaseExpr(src), ctx: ctx}
	if len(p.toks) == 0 {
		return nil, nil
	}
	return p.parseOr()
}

// baseBinaryOps are the comparison operators accepted by parseCmp.
var baseBinaryOps = []string{"==", "!=", "<", ">", "<=", ">="}

func (p *baseParser) parseOr() (any, error) {
	v, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.peekVal("||") {
		p.next()
		r, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		v = baseTruthy(v) || baseTruthy(r)
	}
	return v, nil
}

func (p *baseParser) parseAnd() (any, error) {
	v, err := p.parseNot()
	if err != nil {
		return nil, err
	}
	for p.peekVal("&&") {
		p.next()
		r, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		v = baseTruthy(v) && baseTruthy(r)
	}
	return v, nil
}

func (p *baseParser) parseNot() (any, error) {
	if p.peekOp("!") {
		p.next()
		v, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		return !baseTruthy(v), nil
	}
	return p.parseCmp()
}

func (p *baseParser) parseCmp() (any, error) {
	l, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	op := p.peekOpAny(baseBinaryOps...)
	if op == "" {
		return l, nil
	}
	p.next()
	r, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	return baseCompare(l, r, op), nil
}

// parseUnary handles a leading minus sign on a numeric operand.
func (p *baseParser) parseUnary() (any, error) {
	if p.peekOp("-") {
		p.next()
		v, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		f, ok := baseToFloat(v)
		if !ok {
			return nil, fmt.Errorf("unary - requires a number")
		}
		return -f, nil
	}
	return p.parsePrimary()
}

func (p *baseParser) parsePrimary() (any, error) {
	t, ok := p.peek()
	if !ok {
		return nil, fmt.Errorf("unexpected end of expression")
	}
	switch t.kind {
	case baseTokStr:
		p.next()
		return t.val, nil
	case baseTokNum:
		p.next()
		// Malformed numbers (for example "1.2.3") historically parse as 0
		// rather than failing the whole expression.
		f, _ := strconv.ParseFloat(t.val, 64)
		return f, nil
	case baseTokIdent:
		return p.parseIdent()
	}
	if t.kind == baseTokOp && t.val == "(" {
		p.next()
		v, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if p.peekVal(")") {
			p.next()
		}
		return v, nil
	}
	return nil, fmt.Errorf("unexpected token %q", t.val)
}

func (p *baseParser) parseIdent() (any, error) {
	t := p.next()
	if p.peekOp("(") {
		p.next()
		args, err := p.parseCallArgs()
		if err != nil {
			return nil, err
		}
		return p.ctx.evalCall(t.val, args)
	}
	switch t.val {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "null", "none":
		return nil, nil
	}
	return p.ctx.evalIdent(t.val)
}

// parseCallArgs parses the argument list after an opening parenthesis up to
// and including the closing parenthesis. A missing closing parenthesis is
// tolerated.
func (p *baseParser) parseCallArgs() ([]any, error) {
	var args []any
	for {
		if p.peekOp(")") {
			break
		}
		if _, ok := p.peek(); !ok {
			break
		}
		v, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		args = append(args, v)
		if p.peekOp(",") {
			p.next()
			continue
		}
		break
	}
	if p.peekVal(")") {
		p.next()
	}
	return args, nil
}
