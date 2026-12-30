package challenge

import (
	"fmt"
	"math/rand/v2"

	"calator/internal/expr"
)

func addition(rng *rand.Rand) *Challenge {
	a, b := between(rng, 2, 19), between(rng, 2, 19)
	return &Challenge{
		Name:      "Addition",
		Ask:       "Berechne die Summe.",
		Statement: [][]string{{formula(num(a), "<mo>+</mo>", num(b))}},
		Hint:      "42",
		symbol:    num(a) + "<mo>+</mo>" + num(b),
		tol:       1e-9,
		solution:  expr.Num(a + b),
	}
}

func quadratic(rng *rand.Rand) *Challenge {
	r := distinct(rng, 2, -9, 9)
	p, q := r[0], r[1]
	return &Challenge{
		Name:      "Quadratische Gleichung",
		Ask:       "Gesucht ist die größere der beiden Lösungen.",
		Statement: [][]string{{formula(ml(withRoots(p, q), "x"), eq, num(0))}},
		Hint:      "-3",
		symbol:    mx,
		tol:       1e-6,
		solution:  expr.MustParse(fmt.Sprint(max(p, q))),
	}
}

func withRoots(p, q int) string {
	return sum(term{1, "x^2"}, term{-(p + q), "x"}, term{p * q, ""})
}

func derivative(rng *rand.Rand) *Challenge { return productRule(rng).challenge() }

// product is f(x) = a·x^n·g(bx) with g one of sin, cos, exp.
type product struct {
	a, n, b int
	g       string
}

func productRule(rng *rand.Rand) product {
	return product{coef(rng, 5), between(rng, 1, 3), between(rng, 2, 5), pick(rng, "sin", "cos", "exp")}
}

func (p product) f() string { return sum(term{p.a, power(p.n) + p.outer(p.g)}) }

func (p product) outer(g string) string {
	if g == "exp" {
		return "e^(" + times(p.b, "x") + ")"
	}
	return g + "(" + times(p.b, "x") + ")"
}

func (p product) challenge() *Challenge {
	dg, sign := "exp", 1
	switch p.g {
	case "sin":
		dg = "cos"
	case "cos":
		dg, sign = "sin", -1
	}
	df := sum(
		term{p.a * p.n, power(p.n-1) + p.outer(p.g)},
		term{sign * p.a * p.b, power(p.n) + p.outer(dg)},
	)
	f := "<mi>f</mi>"
	return &Challenge{
		Name:      "Ableitung",
		Ask:       "Bestimme die erste Ableitung.",
		Statement: [][]string{{formula(at(f, mx), eq, ml(p.f(), "x"))}},
		Hint:      "2x cos(3x) - 5e^(2x)",
		symbol:    at(prime(f, 1), mx),
		vars:      []string{"x"},
		domain:    map[string]expr.Range{"x": {Lo: -1, Hi: 1}},
		tol:       1e-6,
		solution:  expr.MustParse(df, "x"),
	}
}

func integral(rng *rand.Rand) *Challenge { return randomIntegral(rng).challenge() }

// definite is an integral over [lo, hi] with a closed-form value.
type definite struct {
	integrand, lo, hi, value string
}

func randomIntegral(rng *rand.Rand) definite {
	switch rng.IntN(3) {
	case 0: // ∫₀¹ c·x·e^(ax) dx = c((a-1)e^a + 1)/a²
		c, a := between(rng, 1, 5), pick(rng, -2, -1, 2, 3)
		return definite{
			integrand: sum(term{c, "xe^(" + times(a, "x") + ")"}), lo: "0", hi: "1",
			value: fmt.Sprintf("(%s)/%d", sum(term{c * (a - 1), fmt.Sprintf("e^(%d)", a)}, term{c, ""}), a*a),
		}
	case 1: // ∫₀^π c·x·sin(nx) dx = ±cπ/n
		c, n := between(rng, 1, 5), between(rng, 1, 5)
		sign := 1
		if n%2 == 0 {
			sign = -1
		}
		return definite{
			integrand: sum(term{c, "xsin(" + times(n, "x") + ")"}), lo: "0", hi: "pi",
			value: fmt.Sprintf("%s/%d", times(sign*c, "pi"), n),
		}
	default: // ∫₁^e x^n·ln(x) dx = (n·e^(n+1) + 1)/(n+1)²
		n := between(rng, 1, 3)
		return definite{
			integrand: power(n) + "ln(x)", lo: "1", hi: "e",
			value: fmt.Sprintf("(%s)/%d", sum(term{n, fmt.Sprintf("e^%d", n+1)}, term{1, ""}), (n+1)*(n+1)),
		}
	}
}

func (d definite) challenge() *Challenge {
	return &Challenge{
		Name: "Bestimmtes Integral",
		Ask:  "Berechne das Integral, exakt oder auf vier Nachkommastellen.",
		Statement: [][]string{{formula(
			"<msubsup><mo>∫</mo><mrow>", ml(d.lo), "</mrow><mrow>", ml(d.hi), "</mrow></msubsup>",
			ml(d.integrand, "x"), mdx)}},
		Hint:     "(e^2 + 3)/5",
		symbol:   "<mi>I</mi>",
		tol:      1e-4,
		solution: expr.MustParse(d.value),
	}
}
