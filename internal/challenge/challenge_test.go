package challenge

import (
	"encoding/json"
	"errors"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/Ri4ards2006/diffictionary/internal/expr"
)

const seeds = 300

func rngFor(seed int) *rand.Rand { return rand.New(rand.NewPCG(uint64(seed), 7)) }

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol*(1+math.Abs(b)) }

func TestTierBoundaries(t *testing.T) {
	want := map[int]Tier{0: Addition, 24: Addition, 25: Quadratic, 37: Quadratic, 38: Derivative, 49: Derivative,
		50: Integral, 64: Integral, 65: ODE2, 79: ODE2, 80: Brutal, 100: Brutal}
	for b, tier := range want {
		if got := TierFor(b); got != tier {
			t.Errorf("TierFor(%d) = %d, want %d", b, got, tier)
		}
	}
}

// The solutions below are verified by numerical methods that share no code with
// the generators.

func TestDerivativeAgainstCentralDifference(t *testing.T) {
	const h = 1e-5
	for seed := range seeds {
		p := productRule(rngFor(seed))
		f, df := expr.MustParse(p.f(), "x"), p.challenge().solution()
		for _, x := range []float64{-0.8, 0.1, 0.9} {
			num := (f.Eval(env(x+h)) - f.Eval(env(x-h))) / (2 * h)
			if got := df.Eval(env(x)); !near(got, num, 1e-5) {
				t.Fatalf("%+v at %v: %v, want %v", p, x, got, num)
			}
		}
	}
}

func env(x float64) map[string]float64 { return map[string]float64{"x": x} }

func TestIntegralAgainstSimpson(t *testing.T) {
	for seed := range seeds {
		d := randomIntegral(rngFor(seed))
		f := expr.MustParse(d.integrand, "x")
		lo, hi := expr.MustParse(d.lo).Eval(nil), expr.MustParse(d.hi).Eval(nil)
		const n = 400
		h, s := (hi-lo)/n, 0.0
		for i := range n + 1 {
			w := 2.0
			if i == 0 || i == n {
				w = 1
			} else if i%2 == 1 {
				w = 4
			}
			s += w * f.Eval(env(lo+float64(i)*h))
		}
		if got := d.challenge().solution().Eval(nil); !near(got, s*h/3, 1e-7) {
			t.Fatalf("%+v = %v, Simpson says %v", d, got, s*h/3)
		}
	}
}

func TestODEAgainstRungeKutta(t *testing.T) {
	for seed := range seeds {
		for _, o := range []ode{randomODE2(rngFor(seed)), randomODE5(rngFor(seed))} {
			order := len(o.coeffs) - 1
			if order != len(o.initial) || o.coeffs[order] != 1 {
				t.Fatalf("malformed %+v", o)
			}
			deriv := func(y []float64) []float64 {
				d := make([]float64, order)
				copy(d, y[1:])
				for k := range order {
					d[order-1] -= float64(o.coeffs[k]) * y[k]
				}
				return d
			}
			axpy := func(y []float64, h float64, d []float64) []float64 {
				out := make([]float64, order)
				for i := range y {
					out[i] = y[i] + h*d[i]
				}
				return out
			}
			y := make([]float64, order)
			for k, v := range o.initial {
				y[k] = float64(v)
			}
			const steps = 1000
			h := 1.0 / steps
			for range steps {
				k1 := deriv(y)
				k2 := deriv(axpy(y, h/2, k1))
				k3 := deriv(axpy(y, h/2, k2))
				k4 := deriv(axpy(y, h, k3))
				for i := range y {
					y[i] += h / 6 * (k1[i] + 2*k2[i] + 2*k3[i] + k4[i])
				}
			}
			if got := o.challenge().solution().Eval(env(1)); !near(got, y[0], 1e-6) {
				t.Fatalf("%+v: y(1) = %v, RK4 says %v", o, got, y[0])
			}
		}
	}
}

func TestPDEResidualAndBoundary(t *testing.T) {
	const h = 1e-4
	for seed := range seeds {
		for _, kind := range []pdeKind{heat, wave, laplace} {
			p := randomPDE(kind, rngFor(seed))
			sol := p.challenge().solution()
			s := "t"
			if kind == laplace {
				s = "y"
			}
			u := func(x, v float64) float64 { return sol.Eval(map[string]float64{"x": x, s: v}) }
			second := func(f func(float64) float64) float64 { return (f(h) - 2*f(0) + f(-h)) / (h * h) }
			x, v := 1.1, 0.013
			uxx := second(func(d float64) float64 { return u(x+d, v) })
			uvv := second(func(d float64) float64 { return u(x, v+d) })
			uv := func(x, v float64) float64 { return (u(x, v+h) - u(x, v-h)) / (2 * h) }
			// Compare with what the player is shown, not with the generator's inputs.
			shown := func(src string) float64 { return expr.MustParse(src, "x").Eval(env(x)) }
			k := float64(p.factor())

			ok := near(u(0, v), 0, 1e-9) && near(u(math.Pi, v), 0, 1e-9)
			switch kind {
			case heat:
				ok = ok && near(uv(x, v), k*uxx, 1e-3) && near(u(x, 0), shown(p.profile()), 1e-9)
			case wave:
				ok = ok && near(uvv, k*uxx, 1e-3) && near(u(x, 0), shown(p.profile()), 1e-9) &&
					near(uv(x, 0), shown(p.velocity()), 1e-3)
			case laplace:
				ok = ok && near(uvv, -uxx, 1e-3) && near(u(x, 0), 0, 1e-9) && near(u(x, 1), shown(p.profile()), 1e-9)
			}
			if !ok {
				t.Fatalf("%+v does not solve its problem", p)
			}
		}
	}
}

func TestQuadraticAndAddition(t *testing.T) {
	for seed := range seeds {
		c := quadratic(rngFor(seed))
		r := distinct(rngFor(seed), 2, -9, 9)
		if got := c.solution().Eval(nil); got != float64(max(r[0], r[1])) {
			t.Fatalf("roots %v, solution %v", r, got)
		}
		shown := expr.MustParse(withRoots(r[0], r[1]), "x")
		if shown.Eval(env(float64(r[0]))) != 0 || shown.Eval(env(float64(r[1]))) != 0 {
			t.Fatalf("roots %v do not solve %s", r, withRoots(r[0], r[1]))
		}
	}
	c := Generate(Addition, "", rngFor(1))
	if !strings.Contains(c.Statement[0][0], "<mo>+</mo>") {
		t.Fatal("addition without plus")
	}
}

func check(t *testing.T, c *Challenge, input string, want bool) {
	t.Helper()
	got, err := c.Check(input, rngFor(9))
	if err != nil || got != want {
		t.Errorf("Check(%q) = %v, %v; want %v", input, got, err, want)
	}
}

func TestEquivalentAnswersPass(t *testing.T) {
	// y″ - 3y′ - 4y = 0, solution e^(-x) + 2e^(4x)
	c := newODE([][]int{realRoot(-1), realRoot(4)}, []mode{{coef: 1, a: -1}, {coef: 2, a: 4}}).challenge()
	check(t, c, "e^(-x) + 2e^(4x)", true)
	check(t, c, "y(x) = 2e^(4x) + 1/e^x", true)
	check(t, c, "y = 2(e^(2x))^2 + cosh x - sinh x", true)
	check(t, c, "2,0·exp(4x) + exp(−x)", true)
	check(t, c, "e^(-x) + e^(4x)", false)
	check(t, c, "2e^4x + e^-x", false) // reads as (2e^4)x; the preview shows that

	d := definite{integrand: "xln(x)", lo: "1", hi: "e", value: "(e^2 + 1)/4"}.challenge()
	check(t, d, "2,0973", true)
	check(t, d, "I = e²/4 + 0.25", true)
	check(t, d, "2,09", false)
}

func TestMissingFastModeFails(t *testing.T) {
	c := pde{kind: heat, speed: 1, a: 3, b: -1, na: 2, nb: 5}.challenge()
	check(t, c, "3e^(-4t)sin(2x) - e^(-25t)sin(5x)", true)
	check(t, c, "3e^(-4t)sin(2x)", false)
	check(t, c, "3e^(-4t)sin(2x) - e^(-24t)sin(5x)", false)
}

func TestUnreadableInputIsAnError(t *testing.T) {
	c := Generate(ODE2, "", rngFor(3))
	for _, in := range []string{"", "y =", "3e^(", "z"} {
		if _, err := c.Check(in, rngFor(1)); err == nil {
			t.Errorf("Check(%q) should be an error, not a wrong answer", in)
		}
	}
}

func TestEveryTierAcceptsItsOwnSolution(t *testing.T) {
	names := map[string]int{}
	for seed := range seeds {
		for tier := Addition; tier <= Brutal; tier++ {
			c := Generate(tier, "", rngFor(seed))
			names[c.Name]++
			if !expr.Equal(c.solution(), c.solution(), c.Domain, c.Tol, rngFor(seed)) {
				t.Fatalf("%s rejects its own solution", c.Name)
			}
			raw, err := json.Marshal(c)
			var stored Challenge
			if err = errors.Join(err, json.Unmarshal(raw, &stored)); err != nil || !reflect.DeepEqual(*c, stored) {
				t.Fatalf("%s does not survive storage: %v\n%+v\n%+v", c.Name, err, *c, stored)
			}
			if c.Tier != tier || c.Ask == "" || c.Hint == "" || len(c.Statement) == 0 || c.Solution() == "" {
				t.Fatalf("incomplete challenge %+v", c)
			}
			if _, err := c.Preview(c.Hint); err != nil {
				t.Fatalf("%s: hint %q does not parse: %v", c.Name, c.Hint, err)
			}
			if ok, _ := c.Check(c.Hint, rngFor(seed)); ok && tier > Quadratic {
				t.Fatalf("%s: the hint is the solution", c.Name)
			}
		}
	}
	for _, n := range []string{"Lineare DGL 5. Ordnung", "Wärmeleitungsgleichung", "Wellengleichung", "Laplace-Gleichung"} {
		if names[n] == 0 {
			t.Errorf("never generated: %s", n)
		}
	}
}

func TestThemes(t *testing.T) {
	for word, want := range map[string]string{"Fire": "Wärmeleitungsgleichung", "wasser": "Wellengleichung"} {
		for seed := range 20 {
			if got := Generate(Brutal, word, rngFor(seed)).Name; got != want {
				t.Fatalf("%s got %s", word, got)
			}
		}
	}
}
