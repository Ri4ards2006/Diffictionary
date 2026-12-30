package game

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"calator/internal/casino"
	"calator/internal/lexicon"
)

var lex = func() *lexicon.Lexicon {
	l, err := lexicon.Load()
	if err != nil {
		panic(err)
	}
	return l
}()

func newGame(t *testing.T, online Translator) *Game {
	t.Helper()
	ledger, err := casino.OpenLedger("")
	if err != nil {
		t.Fatal(err)
	}
	return New(lex, online, ledger)
}

func start(t *testing.T, g *Game, player, word string) Round {
	t.Helper()
	r, err := g.Start(context.Background(), player, word, "en", "de")
	if err != nil {
		t.Fatal(err)
	}
	if r.State != Open || r.Solution != "" || r.Translations != nil {
		t.Fatalf("new round leaks or is not open: %+v", r)
	}
	return r
}

func TestBanalWordsAreHarder(t *testing.T) {
	g := newGame(t, nil)
	if r := start(t, g, "p", "fire"); r.Tier != 6 || r.Name != "Wärmeleitungsgleichung" {
		t.Errorf("fire: tier %d, %s", r.Tier, r.Name)
	}
	if r := start(t, g, "p", "epistemology"); r.Tier != 1 {
		t.Errorf("epistemology: tier %d", r.Tier)
	}
}

func TestSolvingIsFree(t *testing.T) {
	g := newGame(t, nil)
	r := start(t, g, "p", "epistemology")
	// "7 + 5" is accepted as its own answer, which spares the test from adding.
	sum := strings.NewReplacer("<math>", "", "</math>", "", "<mn>", "", "</mn>", "", "<mo>", "", "</mo>", "").Replace(r.Statement[0][0])
	r, err := g.Answer("p", r.ID, sum)
	if err != nil || r.State != Done || !r.Correct || r.Translations[0] != "Erkenntnistheorie" || r.Debt != 0 {
		t.Fatalf("%+v, %v", r, err)
	}
}

func TestWrongThenPay(t *testing.T) {
	g := newGame(t, nil)
	r := start(t, g, "p", "fire")
	if _, err := g.Pay("p", r.ID); err == nil {
		t.Fatal("paying before failing must not work: the problem comes first")
	}
	if _, err := g.Answer("p", r.ID, "3 +"); err == nil {
		t.Fatal("unreadable input should be an error")
	}
	r, err := g.Answer("p", r.ID, "x+t") // still possible: the typo did not count
	if err != nil || r.State != Failed || r.Solution == "" || r.Translations != nil {
		t.Fatalf("%+v, %v", r, err)
	}
	if _, err := g.Answer("p", r.ID, "0"); err == nil {
		t.Fatal("there is only one attempt")
	}
	r, err = g.Pay("p", r.ID)
	if err != nil || r.State != Done || r.Translations[0] != "Feuer" || r.Debt != casino.Fee {
		t.Fatalf("%+v, %v", r, err)
	}
}

func TestRoulette(t *testing.T) {
	for number, debt := range map[int]int{1: 0, 2: casino.Loss, 0: casino.Loss} {
		g := newGame(t, nil)
		g.spin = func() int { return number }
		r := start(t, g, "p", "fire")
		r, _ = g.GiveUp("p", r.ID)
		if _, err := g.Roulette("p", r.ID, casino.Green); err == nil {
			t.Fatal("green is not a valid bet")
		}
		r, err := g.Roulette("p", r.ID, casino.Red)
		if err != nil || r.State != Done || r.Translations[0] != "Feuer" || r.Debt != debt || r.Spin.Number != number {
			t.Fatalf("number %d: %+v, %v", number, r, err)
		}
	}
}

func TestDoubleClickPaysOnce(t *testing.T) {
	g := newGame(t, nil)
	r := start(t, g, "p", "fire")
	g.GiveUp("p", r.ID)
	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if _, err := g.Pay("p", r.ID); err == nil {
				ok.Add(1)
			}
		})
	}
	wg.Wait()
	if ok.Load() != 1 || g.Debt("p") != casino.Fee {
		t.Fatalf("%d payments, debt %d", ok.Load(), g.Debt("p"))
	}
}

func TestPlayersAreSeparate(t *testing.T) {
	g := newGame(t, nil)
	r := start(t, g, "alice", "fire")
	if _, err := g.GiveUp("bob", r.ID); err == nil {
		t.Fatal("bob can touch alice's round")
	}
	if _, ok := g.Current("bob"); ok {
		t.Fatal("bob sees a round")
	}
	if cur, ok := g.Current("alice"); !ok || cur.ID != r.ID {
		t.Fatal("alice lost her round")
	}
}

func TestUnknownWordsCostNothing(t *testing.T) {
	g := newGame(t, nil)
	var ue *UserError
	_, err := g.Start(context.Background(), "p", "fier", "en", "de")
	if !errors.As(err, &ue) || len(ue.Suggestions) == 0 || ue.Suggestions[0] != "fire" {
		t.Fatalf("%v %+v", err, ue)
	}
	if _, ok := g.Current("p"); ok {
		t.Fatal("a round was started")
	}
	for _, bad := range []string{"", "  ", strings.Repeat("a", 201), "this sentence is unknown"} {
		if _, err := g.Start(context.Background(), "p", bad, "en", "de"); !errors.As(err, &ue) {
			t.Errorf("%.10q: %v", bad, err)
		}
	}
	if _, err := g.Start(context.Background(), "p", "fire", "en", "fr"); !errors.As(err, &ue) {
		t.Errorf("en-fr: %v", err)
	}
}

type fake struct{ err error }

func (f fake) Translate(context.Context, string, string, string) (string, error) {
	return "Das Haus brennt", f.err
}

func TestOnlineTranslator(t *testing.T) {
	g := newGame(t, fake{})
	r := start(t, g, "p", "the house is on fire")
	if r.Tier != 6 {
		t.Errorf("tier %d", r.Tier)
	}
	g.GiveUp("p", r.ID)
	if r, _ = g.Pay("p", r.ID); r.Translations[0] != "Das Haus brennt" {
		t.Errorf("%+v", r)
	}
	var ue *UserError
	if _, err := newGame(t, fake{errors.New("boom")}).Start(context.Background(), "p", "a b c d", "en", "de"); !errors.As(err, &ue) {
		t.Errorf("outage: %v", err)
	}
}
