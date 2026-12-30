// Package expr parses, evaluates, compares and typesets formulas.
package expr

import (
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
)

type Expr interface {
	Eval(env map[string]float64) float64
}

type (
	Num   float64
	Var   string
	Const string // "e" or "pi"
	Neg   struct{ X Expr }
	Bin   struct {
		Op   byte // + - * / ^
		L, R Expr
	}
	Call struct {
		Fn string
		X  Expr
	}
)

func (n Num) Eval(map[string]float64) float64     { return float64(n) }
func (v Var) Eval(env map[string]float64) float64 { return env[string(v)] }
func (n Neg) Eval(env map[string]float64) float64 { return -n.X.Eval(env) }
func (c Const) Eval(map[string]float64) float64 {
	if c == "pi" {
		return math.Pi
	}
	return math.E
}

func (b Bin) Eval(env map[string]float64) float64 {
	l, r := b.L.Eval(env), b.R.Eval(env)
	switch b.Op {
	case '+':
		return l + r
	case '-':
		return l - r
	case '*':
		return l * r
	case '/':
		return l / r
	default:
		return math.Pow(l, r)
	}
}

var funcs = map[string]func(float64) float64{
	"sqrt": math.Sqrt, "sinh": math.Sinh, "cosh": math.Cosh, "tanh": math.Tanh,
	"sin": math.Sin, "cos": math.Cos, "tan": math.Tan,
	"exp": math.Exp, "log": math.Log, "ln": math.Log,
}

func (c Call) Eval(env map[string]float64) float64 { return funcs[c.Fn](c.X.Eval(env)) }

type Range struct{ Lo, Hi float64 }

// samples is far more than needed: two different analytic functions agree on a
// random point with probability zero, so this only guards against tolerance luck.
const samples = 32

// Equal reports whether a and b are the same function on the domain. It compares
// values at random points instead of simplifying, so any equivalent form passes.
func Equal(a, b Expr, domain map[string]Range, tol float64, rng *rand.Rand) bool {
	env := make(map[string]float64, len(domain))
	for range samples {
		for v, r := range domain {
			env[v] = r.Lo + rng.Float64()*(r.Hi-r.Lo)
		}
		x, y := a.Eval(env), b.Eval(env)
		if !(math.Abs(x-y) <= tol*(1+math.Abs(y))) { // negated so that NaN fails
			return false
		}
	}
	return true
}

// Binding strength, used to decide where brackets are needed.
const (
	precSum = iota + 1
	precProduct
	precFraction
	precPower
	precAtom
)

func prec(e Expr) int {
	switch e := e.(type) {
	case Neg:
		return precSum
	case Bin:
		switch e.Op {
		case '+', '-':
			return precSum
		case '*':
			return precProduct
		case '/':
			return precFraction
		}
		return precPower
	case Call:
		if e.Fn == "exp" {
			return precPower
		}
	}
	return precAtom
}

// MathML renders e as presentation MathML without the outer <math> element.
// Output is built from known names and numbers only, never from raw input.
func MathML(e Expr) string {
	switch e := e.(type) {
	case Num:
		return "<mn>" + strings.Replace(strconv.FormatFloat(float64(e), 'f', -1, 64), ".", ",", 1) + "</mn>"
	case Var:
		return "<mi>" + string(e) + "</mi>"
	case Const:
		if e == "pi" {
			return "<mi>π</mi>"
		}
		return "<mi>e</mi>"
	case Neg:
		return "<mo>−</mo>" + bracket(e.X, precProduct)
	case Call:
		switch e.Fn {
		case "sqrt":
			return "<msqrt>" + MathML(e.X) + "</msqrt>"
		case "exp":
			return sup("<mi>e</mi>", MathML(e.X))
		}
		return "<mi>" + e.Fn + "</mi>" + apply(e.X)
	case Bin:
		return binary(e)
	}
	panic("expr: unknown node")
}

func binary(e Bin) string {
	switch e.Op {
	case '+':
		return MathML(e.L) + "<mo>+</mo>" + bracketNeg(e.R, precSum)
	case '-':
		return MathML(e.L) + "<mo>−</mo>" + bracket(e.R, precProduct)
	case '*':
		op := "<mo>&#x2062;</mo>" // invisible times
		if startsWithNumber(e.R) {
			op = "<mo>·</mo>"
		}
		return bracket(e.L, precProduct) + op + bracket(e.R, precProduct)
	case '/':
		return "<mfrac><mrow>" + MathML(e.L) + "</mrow><mrow>" + MathML(e.R) + "</mrow></mfrac>"
	}
	if c, ok := e.L.(Call); ok && c.Fn != "sqrt" && c.Fn != "exp" { // sin(x)^2 reads as sin²(x)
		return sup("<mi>"+c.Fn+"</mi>", MathML(e.R)) + apply(c.X)
	}
	return sup(bracket(e.L, precAtom), MathML(e.R))
}

func sup(base, exponent string) string {
	return "<msup>" + base + "<mrow>" + exponent + "</mrow></msup>"
}

func apply(arg Expr) string {
	return "<mo>&#x2061;</mo>" + parens(MathML(arg))
}

func parens(s string) string {
	stretch := ` stretchy="false"` // tighter; only fractions need tall brackets
	if strings.Contains(s, "<mfrac>") {
		stretch = ""
	}
	return "<mrow><mo" + stretch + ">(</mo>" + s + "<mo" + stretch + ">)</mo></mrow>"
}

// Terms renders e as one fragment per top-level summand, each with its sign, so
// that a long formula can wrap on a narrow screen.
func Terms(e Expr) []string {
	b, ok := e.(Bin)
	if !ok || b.Op != '+' && b.Op != '-' {
		return []string{"<mrow>" + MathML(e) + "</mrow>"}
	}
	sign, right := "+", bracketNeg(b.R, precSum)
	if b.Op == '-' {
		sign, right = "−", bracket(b.R, precProduct)
	}
	return append(Terms(b.L), `<mo form="infix">`+sign+"</mo>"+right)
}

func bracket(e Expr, min int) string {
	if prec(e) < min {
		return parens(MathML(e))
	}
	return MathML(e)
}

func bracketNeg(e Expr, min int) string {
	if _, ok := e.(Neg); ok {
		return parens(MathML(e))
	}
	return bracket(e, min)
}

// startsWithNumber tells whether juxtaposition would glue two numbers together.
func startsWithNumber(e Expr) bool {
	switch e := e.(type) {
	case Num:
		return true
	case Bin:
		if e.Op == '+' || e.Op == '-' {
			return false // gets brackets
		}
		return startsWithNumber(e.L)
	}
	return false
}
