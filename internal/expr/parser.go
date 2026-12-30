package expr

import (
	"errors"
	"fmt"
	"strings"
)

type parser struct {
	toks []token
	pos  int
}

// Parse reads a formula in calculator notation. Only the given variables are allowed.
// Error messages are German because they are shown to the player as they are.
func Parse(src string, vars ...string) (Expr, error) {
	toks, err := lex(src, vars)
	if err != nil {
		return nil, err
	}
	if len(toks) == 1 {
		return nil, errors.New("Das Feld ist noch leer.")
	}
	p := &parser{toks: toks}
	e, err := p.sum()
	if err != nil {
		return nil, err
	}
	switch t := p.peek(); {
	case t.kind == tokEOF:
		return e, nil
	case t.text == ")":
		return nil, errors.New("Da ist eine schließende Klammer zu viel.")
	default: // only a number can stop a product without being an operator
		return nil, fmt.Errorf("Vor „%s“ fehlt ein Rechenzeichen.", t.text)
	}
}

// MustParse is Parse for formulas written by the program itself.
func MustParse(src string, vars ...string) Expr {
	e, err := Parse(src, vars...)
	if err != nil {
		panic(fmt.Sprintf("expr: %q: %v", src, err))
	}
	return e
}

func (p *parser) peek() token { return p.toks[p.pos] }

func (p *parser) next() token {
	t := p.toks[p.pos]
	if t.kind != tokEOF {
		p.pos++
	}
	return t
}

func (p *parser) accept(op string) bool {
	if t := p.peek(); t.kind == tokOp && t.text == op {
		p.pos++
		return true
	}
	return false
}

func (p *parser) sum() (Expr, error) {
	neg := p.accept("-")
	if !neg {
		p.accept("+")
	}
	left, err := p.product()
	if err != nil {
		return nil, err
	}
	if neg {
		left = Neg{left}
	}
	for {
		op := p.peek().text
		if !p.accept("+") && !p.accept("-") {
			return left, nil
		}
		right, err := p.product()
		if err != nil {
			return nil, err
		}
		left = Bin{op[0], left, right}
	}
}

func (p *parser) product() (Expr, error) {
	left, err := p.signed()
	if err != nil {
		return nil, err
	}
	for {
		op, parse := byte('*'), p.power // implicit multiplication: 3x, x(x+1)
		switch t := p.peek(); {
		case p.accept("*"):
			parse = p.signed
		case p.accept("/"):
			op, parse = '/', p.signed
		case t.kind == tokVar, t.kind == tokConst, t.kind == tokFunc, t.text == "(":
		default:
			return left, nil
		}
		right, err := parse()
		if err != nil {
			return nil, err
		}
		left = Bin{op, left, right}
	}
}

// signed parses a factor that may carry its own sign, as in 2*-3 or e^-4.
func (p *parser) signed() (Expr, error) {
	if p.accept("-") {
		x, err := p.signed()
		return Neg{x}, err
	}
	if p.accept("+") {
		return p.signed()
	}
	return p.power()
}

func (p *parser) power() (Expr, error) {
	base, err := p.primary()
	if err != nil || !p.accept("^") {
		return base, err
	}
	exp, err := p.signed()
	return Bin{'^', base, exp}, err
}

func (p *parser) primary() (Expr, error) {
	switch t := p.next(); {
	case t.kind == tokNum:
		return Num(t.num), nil
	case t.kind == tokVar:
		return Var(t.text), nil
	case t.kind == tokConst:
		return Const(t.text), nil
	case t.kind == tokFunc:
		return p.call(t.text)
	case t.text == "(":
		e, err := p.sum()
		if err != nil {
			return nil, err
		}
		if !p.accept(")") {
			if t := p.peek(); t.kind != tokEOF {
				return nil, fmt.Errorf("Vor „%s“ fehlt ein Rechenzeichen oder eine Klammer.", t.text)
			}
			return nil, errors.New("Da fehlt eine schließende Klammer.")
		}
		return e, nil
	case t.kind == tokEOF:
		return nil, errors.New("Am Ende fehlt noch etwas.")
	default:
		return nil, fmt.Errorf("„%s“ steht hier an der falschen Stelle.", t.text)
	}
}

func (p *parser) call(fn string) (Expr, error) {
	var power Expr
	if p.accept("^") { // sin^2(x); sin^-1 is ambiguous, so it is refused
		t := p.next()
		if t.kind != tokNum {
			return nil, fmt.Errorf("Nach „%s^“ erwarte ich eine positive Zahl.", fn)
		}
		power = Num(t.num)
	}
	arg, err := p.argument()
	if err != nil {
		return nil, err
	}
	var e Expr = Call{fn, arg}
	if power != nil {
		e = Bin{'^', e, power}
	}
	return e, nil
}

// argument allows sin(2x) and also sin 2x. Without brackets the argument ends
// at the next function, bracket, operator or e, so that sin x e^x works.
func (p *parser) argument() (Expr, error) {
	if p.peek().text == "(" {
		return p.primary()
	}
	if p.accept("-") {
		x, err := p.argument()
		return Neg{x}, err
	}
	arg, err := p.power()
	for err == nil {
		t := p.peek()
		if t.kind != tokVar && !(t.kind == tokConst && t.text == "pi") {
			break
		}
		var f Expr
		f, err = p.power()
		arg = Bin{'*', arg, f}
	}
	return arg, err
}

// AfterEquals drops a leading "y =" or "u(x,t) =" that people like to type.
func AfterEquals(s string) string {
	return s[strings.LastIndex(s, "=")+1:]
}
