package expr

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestParseEval(t *testing.T) {
	env := map[string]float64{"x": 0.7, "t": 0.3}
	x, tt := 0.7, 0.3
	cases := []struct {
		src  string
		want float64
	}{
		{"7+5", 12},
		{"1,5 + 0.25", 1.75},
		{"-x^2", -(x * x)},
		{"2^3^2", 512},
		{"1/2x", x / 2},
		{"2*-3", -6},
		{"8 - 3 - 2", 3},
		{"3xe^(2x)", 3 * x * math.Exp(2*x)},
		{"3e^(-4t)sin(2x)", 3 * math.Exp(-4*tt) * math.Sin(2*x)},
		{"e^-4", math.Exp(-4)},
		{"sin 2x", math.Sin(2 * x)},
		{"sin2x", math.Sin(2 * x)},
		{"sin x cos x", math.Sin(x) * math.Cos(x)},
		{"sin x e^x", math.Sin(x) * math.Exp(x)},
		{"cost", math.Cos(tt)},
		{"sin^2(x) + cos^2 x", 1},
		{"sin(x)^2", math.Pow(math.Sin(x), 2)},
		{"Sin(X)", math.Sin(x)}, // phone keyboards capitalise
		{"(e²+1)/4", (math.E*math.E + 1) / 4},
		{"2·π − x³", 2*math.Pi - x*x*x},
		{"e⁻²ˣ", math.Exp(-2 * x)},
		{"√(x+1)", math.Sqrt(x + 1)},
		{"x**2", x * x},
		{"[x+1]{2-t}", (x + 1) * (2 - tt)},
		{"exp(2x)*cosh(x)*ln(e)", math.Exp(2*x) * math.Cosh(x)},
	}
	for _, c := range cases {
		e, err := Parse(c.src, "x", "t")
		if err != nil {
			t.Errorf("%q: %v", c.src, err)
			continue
		}
		if got := e.Eval(env); math.Abs(got-c.want) > 1e-12*(1+math.Abs(c.want)) {
			t.Errorf("%q = %v, want %v", c.src, got, c.want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"":                               "leer",
		"   ":                            "leer",
		"3 +":                            "Ende",
		"(x+1":                           "Klammer",
		"x+1)":                           "Klammer",
		"x y":                            "„y“",
		"2 3":                            "Rechenzeichen",
		"x2":                             "Rechenzeichen",
		"sin":                            "Ende",
		"sin^-1(x)":                      "sin",
		"3 $ 4":                          "„$“",
		"*3":                             "„*“",
		"1.2.3":                          "Zahl",
		strings.Repeat("(", 10000):       "lang",
		strings.Repeat("(", MaxLen) + "": "Ende",
	}
	for src, want := range cases {
		_, err := Parse(src, "x")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.20q: got error %v, want one mentioning %q", src, err, want)
		}
	}
}

func TestMathML(t *testing.T) {
	cases := map[string]string{
		"3e^(-4x)": "<mn>3</mn><mo>&#x2062;</mo><msup><mi>e</mi><mrow><mo>−</mo><mn>4</mn><mo>&#x2062;</mo><mi>x</mi></mrow></msup>",
		"exp(x)":   "<msup><mi>e</mi><mrow><mi>x</mi></mrow></msup>",
		"2*3":      "<mn>2</mn><mo>·</mo><mn>3</mn>",
		"x/2":      "<mfrac><mrow><mi>x</mi></mrow><mrow><mn>2</mn></mrow></mfrac>",
		"sin(x)^2": "<msup><mi>sin</mi><mrow><mn>2</mn></mrow></msup><mo>&#x2061;</mo><mrow><mo stretchy=\"false\">(</mo><mi>x</mi><mo stretchy=\"false\">)</mo></mrow>",
		"1-(x-1)":  "<mn>1</mn><mo>−</mo><mrow><mo stretchy=\"false\">(</mo><mi>x</mi><mo>−</mo><mn>1</mn><mo stretchy=\"false\">)</mo></mrow>",
		"(x+1)^2":  "<msup><mrow><mo stretchy=\"false\">(</mo><mi>x</mi><mo>+</mo><mn>1</mn><mo stretchy=\"false\">)</mo></mrow><mrow><mn>2</mn></mrow></msup>",
		"sqrt(x)":  "<msqrt><mi>x</mi></msqrt>",
		"0,5x":     "<mn>0,5</mn><mo>&#x2062;</mo><mi>x</mi>",
		"3*(1/2)":  "<mn>3</mn><mo>·</mo><mfrac><mrow><mn>1</mn></mrow><mrow><mn>2</mn></mrow></mfrac>",
		"pi":       "<mi>π</mi>",
		"2(-x)":    "<mn>2</mn><mo>&#x2062;</mo><mrow><mo stretchy=\"false\">(</mo><mo>−</mo><mi>x</mi><mo stretchy=\"false\">)</mo></mrow>",
	}
	for src, want := range cases {
		if got := MathML(MustParse(src, "x")); got != want {
			t.Errorf("%q:\n got %s\nwant %s", src, got, want)
		}
	}
}

func TestTerms(t *testing.T) {
	got := Terms(MustParse("-x + 2 - (x+1)", "x"))
	want := []string{
		"<mrow><mo>−</mo><mi>x</mi></mrow>",
		`<mo form="infix">+</mo><mn>2</mn>`,
		`<mo form="infix">−</mo><mrow><mo stretchy="false">(</mo><mi>x</mi><mo>+</mo><mn>1</mn><mo stretchy="false">)</mo></mrow>`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestEqual(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	dom := map[string]Range{"x": {-1, 1}}
	cases := []struct {
		a, b string
		want bool
	}{
		{"sin(2x)", "2 sin(x) cos(x)", true},
		{"(e^x+e^(-x))/2", "cosh x", true},
		{"e^x/e^(4x)", "e^(-3x)", true},
		{"(x^2-1)/(x-1)", "x+1", true},
		{"sin(2x)", "2 sin(x)", false},
		{"ln(x)", "x", false}, // NaN on half the domain
		{"1/(x-x)", "x", false},
	}
	for _, c := range cases {
		if got := Equal(MustParse(c.a, "x"), MustParse(c.b, "x"), dom, 1e-6, rng); got != c.want {
			t.Errorf("Equal(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"3e^(-4t)sin(2x)", "sin^2 x", "((", "√²⁻", "1,,2", "x=<script>"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		e, err := Parse(s, "x", "t")
		if err != nil {
			return
		}
		e.Eval(map[string]float64{"x": 1, "t": 1})
		if out := MathML(e); strings.Contains(out, "script") {
			t.Fatalf("unescaped input in %q", out)
		}
	})
}
