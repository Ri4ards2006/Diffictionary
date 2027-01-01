// Package challenge generates maths problems with a known solution and checks answers.
//
// Problems are built backwards: pick a solution, derive the question from it. That
// way nothing has to be solved, and the initial or boundary values that come with
// the question make the solution unique.
package challenge

import (
	"math/rand/v2"
	"strings"

	"github.com/Ri4ards2006/diffictionary/internal/expr"
)

type Tier int

const (
	Addition Tier = iota + 1
	Quadratic
	Derivative
	Integral
	ODE2
	Brutal // fifth-order ODE or second-order PDE
)

// TierFor maps banality (0 = obscure, 100 = everyday) to difficulty.
func TierFor(banality int) Tier {
	switch {
	case banality >= 80:
		return Brutal
	case banality >= 65:
		return ODE2
	case banality >= 50:
		return Integral
	case banality >= 38:
		return Derivative
	case banality >= 25:
		return Quadratic
	}
	return Addition
}

// Challenge can be stored as JSON between requests. It contains the answer, so it
// must never be sent to the player.
type Challenge struct {
	Tier      Tier
	Name      string     // e.g. "Wärmeleitungsgleichung"
	Ask       string     // what the player has to find
	Statement [][]string // rows of MathML formulas; a row may wrap between formulas
	Hint      string     // example of the expected input syntax

	Vars []string // variables the answer may use

	Symbol string                // MathML for the left side of the answer, e.g. u(x,t)
	Domain map[string]expr.Range // where the answer is compared
	Tol    float64
	Answer string
}

// Generate builds a random problem. The word only matters for Brutal, where fire
// gets the heat equation and water the wave equation.
func Generate(t Tier, word string, rng *rand.Rand) *Challenge {
	var c *Challenge
	switch t {
	case Addition:
		c = addition(rng)
	case Quadratic:
		c = quadratic(rng)
	case Derivative:
		c = derivative(rng)
	case Integral:
		c = integral(rng)
	case ODE2:
		c = randomODE2(rng).challenge()
	default:
		c = brutal(word, rng)
	}
	c.Tier = t
	return c
}

func brutal(word string, rng *rand.Rand) *Challenge {
	kind, themed := themes[strings.ToLower(word)]
	if !themed {
		kind = pdeKind(rng.IntN(6)) // half ODE, half PDE
	}
	if kind > laplace {
		return randomODE5(rng).challenge()
	}
	return randomPDE(kind, rng).challenge()
}

var themes = func() map[string]pdeKind {
	m := map[string]pdeKind{}
	for _, w := range strings.Fields(`fire heat hot warm sun flame burn oven stove
		feuer hitze heiß warm sonne flamme brennen ofen herd wärme brand`) {
		m[w] = heat
	}
	for _, w := range strings.Fields(`water wave sea ocean string guitar sound music
		wasser welle meer ozean saite gitarre ton musik klang`) {
		m[w] = wave
	}
	return m
}()

func (c *Challenge) parse(input string) (expr.Expr, error) {
	return expr.Parse(expr.AfterEquals(input), c.Vars...)
}

// Check reports whether input equals the solution. An error means the input could
// not be read, which must not count as an attempt.
func (c *Challenge) Check(input string, rng *rand.Rand) (bool, error) {
	e, err := c.parse(input)
	if err != nil {
		return false, err
	}
	return expr.Equal(e, c.solution(), c.Domain, c.Tol, rng), nil
}

// Preview typesets input the way Check will read it.
func (c *Challenge) Preview(input string) (string, error) {
	e, err := c.parse(input)
	if err != nil {
		return "", err
	}
	return c.answer(e), nil
}

// Solution typesets the correct answer.
func (c *Challenge) Solution() string { return c.answer(c.solution()) }

func (c *Challenge) solution() expr.Expr { return expr.MustParse(c.Answer, c.Vars...) }

func (c *Challenge) answer(e expr.Expr) string {
	return breakable(c.Symbol, expr.Terms(e))
}
