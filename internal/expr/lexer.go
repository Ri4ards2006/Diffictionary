package expr

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// MaxLen bounds the input length in characters, and with it the recursion depth.
const MaxLen = 400

type kind int

const (
	tokEOF kind = iota
	tokNum
	tokVar
	tokConst
	tokFunc
	tokOp // one of + - * / ^ ( )
)

type token struct {
	kind kind
	text string
	num  float64
}

var functions = []string{"sqrt", "sinh", "cosh", "tanh", "sin", "cos", "tan", "exp", "log", "ln"}

const superscripts = "⁰¹²³⁴⁵⁶⁷⁸⁹⁻⁺⁽⁾ˣᵗʸ"
const superscriptBase = "0123456789-+()xty"

var replacer = strings.NewReplacer(
	"−", "-", "–", "-", "·", "*", "×", "*", "∙", "*", "÷", "/", "**", "^",
	"[", "(", "]", ")", "{", "(", "}", ")", "π", "pi", "√", "sqrt",
)

// expandSuperscripts rewrites runs like e⁻²ˣ to e^(-2x).
func expandSuperscripts(s string) string {
	base := []rune(superscriptBase)
	index := map[rune]rune{}
	for i, r := range []rune(superscripts) {
		index[r] = base[i]
	}
	var b strings.Builder
	open := false
	for _, r := range s {
		plain, sup := index[r]
		if sup && !open {
			b.WriteString("^(")
		} else if !sup && open {
			b.WriteByte(')')
		}
		open = sup
		if sup {
			b.WriteRune(plain)
		} else {
			b.WriteRune(r)
		}
	}
	if open {
		b.WriteByte(')')
	}
	return b.String()
}

func lex(src string, vars []string) ([]token, error) {
	if len([]rune(src)) > MaxLen {
		return nil, fmt.Errorf("Die Eingabe ist zu lang (maximal %d Zeichen).", MaxLen)
	}
	rs := []rune(strings.ToLower(replacer.Replace(expandSuperscripts(src))))
	var toks []token
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case unicode.IsSpace(r):
			i++
		case r >= '0' && r <= '9':
			j := i
			for j < len(rs) && (rs[j] >= '0' && rs[j] <= '9' || rs[j] == '.' || rs[j] == ',') {
				j++
			}
			text := string(rs[i:j])
			v, err := strconv.ParseFloat(strings.ReplaceAll(text, ",", "."), 64)
			if err != nil {
				return nil, fmt.Errorf("„%s“ ist keine Zahl.", text)
			}
			toks = append(toks, token{kind: tokNum, text: text, num: v})
			i = j
		case strings.ContainsRune("+-*/^()", r):
			toks = append(toks, token{kind: tokOp, text: string(r)})
			i++
		default:
			tok, ok := matchName(string(rs[i:]), vars)
			if !ok {
				return nil, unknown(r, vars)
			}
			toks = append(toks, tok)
			i += len(tok.text) // names are ASCII
		}
	}
	return append(toks, token{kind: tokEOF}), nil
}

// matchName splits runs like "xe" or "cost" by taking the longest known name.
func matchName(s string, vars []string) (token, bool) {
	var best token
	try := func(k kind, names ...string) {
		for _, n := range names {
			if strings.HasPrefix(s, n) && len(n) > len(best.text) {
				best = token{kind: k, text: n}
			}
		}
	}
	try(tokFunc, functions...)
	try(tokConst, "pi", "e")
	try(tokVar, vars...)
	return best, best.text != ""
}

func unknown(r rune, vars []string) error {
	if len(vars) == 0 {
		return fmt.Errorf("Mit „%c“ kann ich hier nichts anfangen, gesucht ist eine Zahl.", r)
	}
	return fmt.Errorf("Mit „%c“ kann ich hier nichts anfangen. Erlaubt: %s, e, pi und Funktionen wie sin oder exp.",
		r, strings.Join(vars, ", "))
}
