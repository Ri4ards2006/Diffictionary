package challenge

import (
	"fmt"
	"math/rand/v2"

	"calator/internal/expr"
)

type pdeKind int

const (
	heat pdeKind = iota
	wave
	laplace
)

// pde is a boundary value problem on 0 < x < π with u = 0 at both ends, so the
// solution is a sum of sine modes. speed is k for heat and c for wave.
type pde struct {
	kind   pdeKind
	speed  int
	a, b   int // amplitudes
	na, nb int // mode numbers, na != nb
}

func randomPDE(kind pdeKind, rng *rand.Rand) pde {
	highest := 5
	if kind == laplace {
		highest = 4
	}
	n := distinct(rng, 2, 1, highest)
	return pde{kind, between(rng, 1, 3), coef(rng, 5), coef(rng, 5), n[0], n[1]}
}

// factor is the coefficient in front of u_xx.
func (p pde) factor() int {
	if p.kind == wave {
		return p.speed * p.speed
	}
	return p.speed
}

// profile is the prescribed u(x,0) for heat and wave, and u(x,1) for Laplace.
func (p pde) profile() string {
	if p.kind == wave {
		return sum(term{p.a, sinx(p.na)})
	}
	return sum(term{p.a, sinx(p.na)}, term{p.b, sinx(p.nb)})
}

// velocity is the prescribed u_t(x,0) of the wave equation.
func (p pde) velocity() string { return sum(term{p.b * p.nb * p.speed, sinx(p.nb)}) }

func sinx(n int) string { return "sin(" + times(n, "x") + ")" }

func (p pde) challenge() *Challenge {
	const second = "t"
	domain := map[string]expr.Range{"x": {Lo: 0, Hi: 3.14}}
	zero := []string{
		formula(at(mu, num(0), mt), eq, num(0)),
		formula(at(mu, mpi, mt), eq, num(0)),
	}

	switch p.kind {
	case heat:
		decay := func(n int) string {
			return "e^(" + times(-p.speed*n*n, "t") + ")" + sinx(n)
		}
		// Later on only the slowest mode is left and a missing one would go
		// unnoticed, so compare while the fastest is still alive.
		fastest := max(p.na, p.nb)
		domain["t"] = expr.Range{Lo: 0, Hi: 1 / float64(p.speed*fastest*fastest)}
		return p.build("Wärmeleitungsgleichung", second, domain,
			[][]string{
				{formula(sub(mu, mt), eq, scaled(p.factor()), sub(mu, mx, mx))},
				zero,
				{equation(at(mu, mx, num(0)), p.profile(), "x")},
			},
			sum(term{p.a, decay(p.na)}, term{p.b, decay(p.nb)}))

	case wave:
		domain["t"] = expr.Range{Lo: 0, Hi: 1}
		return p.build("Wellengleichung", second, domain,
			[][]string{
				{formula(sub(mu, mt, mt), eq, scaled(p.factor()), sub(mu, mx, mx))},
				zero,
				{
					equation(at(mu, mx, num(0)), p.profile(), "x"),
					equation(at(sub(mu, mt), mx, num(0)), p.velocity(), "x"),
				},
			},
			sum(term{p.a, "cos(" + times(p.na*p.speed, "t") + ")" + sinx(p.na)},
				term{p.b, "sin(" + times(p.nb*p.speed, "t") + ")" + sinx(p.nb)}))

	default:
		domain["y"] = expr.Range{Lo: 0, Hi: 1}
		rise := func(n int) string {
			return fmt.Sprintf("sinh(%s)/sinh(%d)*%s", times(n, "y"), n, sinx(n))
		}
		return p.build("Laplace-Gleichung", "y", domain,
			[][]string{
				{formula(sub(mu, mx, mx), "<mo>+</mo>", sub(mu, my, my), eq, num(0))},
				{
					formula(at(mu, num(0), my), eq, num(0)),
					formula(at(mu, mpi, my), eq, num(0)),
					formula(at(mu, mx, num(0)), eq, num(0)),
				},
				{equation(at(mu, mx, num(1)), p.profile(), "x")},
			},
			sum(term{p.a, rise(p.na)}, term{p.b, rise(p.nb)}))
	}
}

func (p pde) build(name, second string, domain map[string]expr.Range, statement [][]string, solution string) *Challenge {
	ask := "Löse das Randwertproblem für 0 < x < π und t > 0."
	hint := "2e^(-3t)sin(x) + cos(t)sin(2x)"
	if p.kind == laplace {
		ask = "Löse das Randwertproblem für 0 < x < π und 0 < y < 1."
		hint = "2sinh(3y)/sinh(3)*sin(3x)"
	}
	return &Challenge{
		Name:      name,
		Ask:       ask,
		Statement: statement,
		Hint:      hint,
		symbol:    at(mu, mx, "<mi>"+second+"</mi>"),
		Vars:      []string{"x", second},
		domain:    domain,
		tol:       1e-6,
		solution:  expr.MustParse(solution, "x", second),
	}
}

func scaled(n int) string {
	if n == 1 {
		return ""
	}
	return num(n) + "<mo>&#x2062;</mo>"
}
