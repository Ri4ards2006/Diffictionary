package challenge

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/Ri4ards2006/diffictionary/internal/expr"
)

// mode is one fundamental solution of a linear ODE with constant coefficients:
// x^mult·e^(ax), or e^(ax)cos(bx) / e^(ax)sin(bx) when b != 0.
type mode struct {
	coef, a, b, mult int
	sine             bool
}

func (m mode) body() string {
	s := power(m.mult)
	if m.a != 0 {
		s += "e^(" + times(m.a, "x") + ")"
	}
	if m.b != 0 {
		s += map[bool]string{true: "sin(", false: "cos("}[m.sine] + times(m.b, "x") + ")"
	}
	return s
}

// derivativeAt0 is the n-th derivative of the mode at x = 0, without coef.
func (m mode) derivativeAt0(n int) int {
	if n < m.mult {
		return 0
	}
	re, im := 1, 0 // (a+bi)^(n-mult), because D^k e^(λx) = λ^k at 0
	for range n - m.mult {
		re, im = re*m.a-im*m.b, re*m.b+im*m.a
	}
	for k := range m.mult { // Leibniz: n(n-1)…(n-mult+1)
		re, im = re*(n-k), im*(n-k)
	}
	if m.sine {
		return im
	}
	return re
}

// ode is sum(coeffs[k]·y^(k)) = 0 with y^(k)(0) = initial[k].
type ode struct {
	coeffs  []int
	initial []int
	modes   []mode
}

// newODE multiplies out the characteristic polynomial from its factors
// (lowest power first) and reads the initial values off the solution.
func newODE(factors [][]int, modes []mode) ode {
	poly := []int{1}
	for _, f := range factors {
		next := make([]int, len(poly)+len(f)-1)
		for i, p := range poly {
			for j, q := range f {
				next[i+j] += p * q
			}
		}
		poly = next
	}
	initial := make([]int, len(modes))
	for n := range initial {
		for _, m := range modes {
			initial[n] += m.coef * m.derivativeAt0(n)
		}
	}
	return ode{poly, initial, modes}
}

func realRoot(r int) []int       { return []int{-r, 1} }
func complexPair(a, b int) []int { return []int{a*a + b*b, -2 * a, 1} }

func randomODE2(rng *rand.Rand) ode {
	switch rng.IntN(3) {
	case 0:
		r := distinct(rng, 2, -4, 4)
		return newODE([][]int{realRoot(r[0]), realRoot(r[1])},
			[]mode{{coef: coef(rng, 5), a: r[0]}, {coef: coef(rng, 5), a: r[1]}})
	case 1:
		r := coef(rng, 3)
		return newODE([][]int{realRoot(r), realRoot(r)},
			[]mode{{coef: coef(rng, 5), a: r}, {coef: coef(rng, 5), a: r, mult: 1}})
	default:
		a, b := between(rng, -2, 2), between(rng, 1, 4)
		return newODE([][]int{complexPair(a, b)},
			[]mode{{coef: coef(rng, 5), a: a, b: b}, {coef: coef(rng, 5), a: a, b: b, sine: true}})
	}
}

func randomODE5(rng *rand.Rand) ode {
	var factors [][]int
	var modes []mode
	addReal := func(roots []int) {
		for _, r := range roots {
			factors = append(factors, realRoot(r))
			modes = append(modes, mode{coef: coef(rng, 3), a: r})
		}
	}
	switch rng.IntN(3) {
	case 0: // five different real roots
		addReal(distinct(rng, 5, -3, 3))
	case 1: // a complex pair and three real roots
		a, b := between(rng, -1, 1), between(rng, 1, 2)
		addReal(distinct(rng, 3, -2, 2))
		factors = append(factors, complexPair(a, b))
		modes = append(modes, mode{coef: coef(rng, 3), a: a, b: b}, mode{coef: coef(rng, 3), a: a, b: b, sine: true})
	default: // one double root
		roots := distinct(rng, 4, -2, 2)
		addReal(roots)
		factors = append(factors, realRoot(roots[0]))
		modes = append(modes, mode{coef: coef(rng, 3), a: roots[0], mult: 1})
	}
	return newODE(factors, modes)
}

func (o ode) solution() string {
	terms := make([]term, len(o.modes))
	for i, m := range o.modes {
		terms[i] = term{m.coef, m.body()}
	}
	return sum(terms...)
}

func (o ode) challenge() *Challenge {
	order := len(o.coeffs) - 1
	lhs := []string{formula(prime(my, order))}
	for k := order - 1; k >= 0; k-- {
		c := o.coeffs[k]
		if c == 0 {
			continue
		}
		sign := "+"
		if c < 0 {
			sign = "−"
		}
		lhs = append(lhs, formula(`<mo form="infix">`+sign+"</mo>", scaled(abs(c)), prime(my, k)))
	}
	lhs = append(lhs, formula(`<mo form="infix">=</mo>`, num(0)))
	conditions := make([]string, order)
	for k, v := range o.initial {
		conditions[k] = formula(at(prime(my, k), num(0)), eq, num(v))
	}
	return &Challenge{
		Name:      fmt.Sprintf("Lineare DGL %d. Ordnung", order),
		Ask:       "Löse das Anfangswertproblem.",
		Statement: [][]string{{`<span class="eq">` + strings.Join(lhs, " ") + "</span>"}, conditions},
		Hint:      "2e^(-3x) + x e^x - cos(2x)",
		Symbol:    at(my, mx),
		Vars:      []string{"x"},
		Domain:    map[string]expr.Range{"x": {Lo: -1, Hi: 1}},
		Tol:       1e-6,
		Answer:    o.solution(),
	}
}
