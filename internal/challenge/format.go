package challenge

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/Ri4ards2006/diffictionary/internal/expr"
)

const (
	eq     = "<mo>=</mo>"
	mx     = "<mi>x</mi>"
	mt     = "<mi>t</mi>"
	my     = "<mi>y</mi>"
	mu     = "<mi>u</mi>"
	mpi    = "<mi>π</mi>"
	mdx    = `<mspace width="0.2em"/><mi mathvariant="normal">d</mi><mi>x</mi>`
	mcomma = "<mo>,</mo>"
)

func formula(parts ...string) string { return "<math>" + strings.Join(parts, "") + "</math>" }

// equation renders lhs = src so that it can wrap between summands.
func equation(lhs, src string, vars ...string) string {
	return breakable(lhs, expr.Terms(expr.MustParse(src, vars...)))
}

func breakable(lhs string, terms []string) string {
	parts := []string{formula(lhs, `<mo form="infix">=</mo>`)}
	for _, t := range terms {
		parts = append(parts, formula(t))
	}
	return `<span class="eq">` + strings.Join(parts, " ") + "</span>"
}

func num(n int) string { return ml(fmt.Sprint(n)) }

func ml(src string, vars ...string) string {
	return "<mrow>" + expr.MathML(expr.MustParse(src, vars...)) + "</mrow>"
}

// at renders f(a,b).
func at(f string, args ...string) string {
	return f + `<mo>&#x2061;</mo><mrow><mo stretchy="false">(</mo>` + strings.Join(args, mcomma) + `<mo stretchy="false">)</mo></mrow>`
}

func sub(f string, vars ...string) string {
	return "<msub>" + f + "<mrow>" + strings.Join(vars, "") + "</mrow></msub>"
}

// prime renders the n-th derivative of f: f, f′, f″, f‴, f⁽⁴⁾ …
func prime(f string, n int) string {
	switch {
	case n == 0:
		return f
	case n <= 3:
		// Not a superscript: that would shrink the marks until ″ and ‴ look alike.
		return "<mrow>" + f + `<mo lspace="0" rspace="0">` + []string{"′", "″", "‴"}[n-1] + "</mo></mrow>"
	}
	return "<msup>" + f + "<mrow><mo>(</mo>" + num(n) + "<mo>)</mo></mrow></msup>"
}

// term is coef·body in input notation; an empty body means a plain number.
type term struct {
	coef int
	body string
}

// sum writes a linear combination the way a person would: 3e^(2x) - x + 4.
func sum(terms ...term) string {
	var b strings.Builder
	for _, t := range terms {
		c := t.coef
		if c == 0 {
			continue
		}
		switch {
		case b.Len() == 0 && c < 0:
			b.WriteString("-")
		case b.Len() > 0 && c < 0:
			b.WriteString(" - ")
		case b.Len() > 0:
			b.WriteString(" + ")
		}
		if c = abs(c); c != 1 || t.body == "" {
			fmt.Fprint(&b, c)
		}
		b.WriteString(t.body)
	}
	if b.Len() == 0 {
		return "0"
	}
	return b.String()
}

// times writes n·v: "x", "-x", "3x".
func times(n int, v string) string { return sum(term{n, v}) }

// power writes x^n without the clumsy cases x^0 and x^1.
func power(n int) string {
	switch n {
	case 0:
		return ""
	case 1:
		return "x"
	}
	return fmt.Sprintf("x^%d", n)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func between(rng *rand.Rand, lo, hi int) int { return lo + rng.IntN(hi-lo+1) }

// coef is a random non-zero integer in [-max, max].
func coef(rng *rand.Rand, max int) int {
	n := between(rng, 1, max)
	if rng.IntN(2) == 0 {
		return -n
	}
	return n
}

func pick[T any](rng *rand.Rand, options ...T) T { return options[rng.IntN(len(options))] }

// distinct draws n different integers from [lo, hi].
func distinct(rng *rand.Rand, n, lo, hi int) []int {
	all := rng.Perm(hi - lo + 1)[:n]
	for i := range all {
		all[i] += lo
	}
	return all
}
