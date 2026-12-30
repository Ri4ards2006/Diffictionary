package lexicon

import (
	"slices"
	"testing"
)

var lex = func() *Lexicon {
	l, err := Load()
	if err != nil {
		panic(err)
	}
	return l
}()

func TestSortedForBinarySearch(t *testing.T) {
	for from, tab := range lex.tables {
		if len(tab.lines) < 100_000 {
			t.Errorf("%s has only %d entries", from, len(tab.lines))
		}
		for i := 1; i < len(tab.lines); i++ {
			if tab.key(i-1) >= tab.key(i) {
				t.Fatalf("%s not sorted at %q, %q", from, tab.key(i-1), tab.key(i))
			}
		}
	}
}

func TestLookup(t *testing.T) {
	cases := []struct{ from, text, want string }{
		{"en", "fire", "Feuer"},
		{"en", "  The FIRE! ", "Feuer"},
		{"en", "to translate", "übersetzen"},
		{"en", "give", "geben"},
		{"de", "übersetzen", "translate"},
		{"de", "Feuer", "fire"},
		{"de", "das Haus", "house"},
		{"de", "Schlu\u0308ssel", "key"}, // decomposed ü
		{"en", "good morning", "Guten Morgen"},
		{"de", "Erkenntnistheorie", "epistemology"},
	}
	for _, c := range cases {
		e, ok := lex.Lookup(c.from, c.text)
		if !ok || !slices.Contains(e.Translations, c.want) {
			t.Errorf("Lookup(%s, %q) = %v, %v; want %q", c.from, c.text, e, ok, c.want)
		}
	}
	for _, unknown := range []string{"", "fier", "xqzzy", "?!"} {
		if e, ok := lex.Lookup("en", unknown); ok {
			t.Errorf("Lookup(%q) found %v", unknown, e)
		}
	}
}

func TestBanality(t *testing.T) {
	b := func(from, s string) int { return lex.Banality(from, s) }
	for _, w := range []string{"fire", "water", "house", "dog"} {
		if b("en", w) < 80 {
			t.Errorf("%s = %d, should be brutal", w, b("en", w))
		}
	}
	for _, w := range []string{"epistemology", "hermeneutics", "phenomenology"} {
		if b("en", w) >= 25 {
			t.Errorf("%s = %d, should be an addition", w, b("en", w))
		}
	}
	for _, w := range []string{"Feuer", "Wasser", "Hund"} {
		if b("de", w) < 80 {
			t.Errorf("%s = %d, should be brutal", w, b("de", w))
		}
	}
	if b("de", "Erkenntnistheorie") >= 25 || b("de", "Weltschmerz") >= 25 {
		t.Error("German abstract nouns should be cheap")
	}
	if b("en", "fires") != b("en", "fire") || b("de", "Häuser") != b("de", "Haus") {
		t.Error("inflected forms must not be cheaper")
	}
	if b("en", "fier") != b("en", "fire") {
		t.Error("typos must not be cheaper")
	}
	if got := b("en", "the epistemology of fire engines"); got < b("en", "fire") {
		t.Errorf("sentence = %d, the most banal word should decide", got)
	}
	if got := b("en", "xqzzyw"); got != unknownBanality {
		t.Errorf("unknown = %d", got)
	}
}

func TestSuggest(t *testing.T) {
	for typo, want := range map[string]string{"fier": "fire", "watre": "water", "episetmology": "epistemology"} {
		if got := lex.Suggest("en", typo); !slices.Contains(got, want) || len(got) > maxSuggestions {
			t.Errorf("Suggest(%q) = %v, want %q", typo, got, want)
		}
	}
	if got := lex.Suggest("en", "xq"); got != nil {
		t.Errorf("too short, but got %v", got)
	}
}

func BenchmarkSuggest(b *testing.B) {
	for b.Loop() {
		lex.Suggest("en", "episetmology")
	}
}
