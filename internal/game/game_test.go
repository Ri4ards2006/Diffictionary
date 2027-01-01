package game

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ri4ards2006/diffictionary/internal/casino"
	"github.com/Ri4ards2006/diffictionary/internal/lexicon"
	"github.com/Ri4ards2006/diffictionary/internal/store"
)

var lex = func() *lexicon.Lexicon {
	l, err := lexicon.Load()
	if err != nil {
		panic(err)
	}
	return l
}()

var ctx = context.Background()

func newGame(t *testing.T, online Translator) *Game {
	t.Helper()
	s := store.NewMemory()
	t.Cleanup(func() { s.Close() })
	return New(lex, online, s)
}

func current(t *testing.T, g *Game, player string) (int, *Round) {
	t.Helper()
	debt, r, err := g.Current(ctx, player)
	if err != nil {
		t.Fatal(err)
	}
	return debt, r
}

func start(t *testing.T, g *Game, player, word string) Round {
	t.Helper()
	r, err := g.Start(ctx, player, word, "en", "de")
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
	sum := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(r.Statement[0][0], "")
	r, err := g.Answer(ctx, "p", r.ID, sum)
	if err != nil || r.State != Done || !r.Correct || r.Translations[0] != "Erkenntnistheorie" || r.Debt != 0 {
		t.Fatalf("%+v, %v", r, err)
	}
}

func TestWrongThenPay(t *testing.T) {
	g := newGame(t, nil)
	r := start(t, g, "p", "fire")
	if _, err := g.Pay(ctx, "p", r.ID); err == nil {
		t.Fatal("paying before failing must not work: the problem comes first")
	}
	if _, err := g.Answer(ctx, "p", r.ID, "3 +"); err == nil {
		t.Fatal("unreadable input should be an error")
	}
	r, err := g.Answer(ctx, "p", r.ID, "x+t") // still possible: the typo did not count
	if err != nil || r.State != Failed || r.Solution == "" || r.Translations != nil {
		t.Fatalf("%+v, %v", r, err)
	}
	if _, err := g.Answer(ctx, "p", r.ID, "0"); err == nil {
		t.Fatal("there is only one attempt")
	}
	r, err = g.Pay(ctx, "p", r.ID)
	if err != nil || r.State != Done || r.Translations[0] != "Feuer" || r.Debt != casino.Fee {
		t.Fatalf("%+v, %v", r, err)
	}
}

func TestRoulette(t *testing.T) {
	for number, debt := range map[int]int{1: 0, 2: casino.Loss, 0: casino.Loss} {
		g := newGame(t, nil)
		g.spin = func() int { return number }
		r := start(t, g, "p", "fire")
		r, _ = g.GiveUp(ctx, "p", r.ID)
		if _, err := g.Roulette(ctx, "p", r.ID, casino.Green); err == nil {
			t.Fatal("green is not a valid bet")
		}
		r, err := g.Roulette(ctx, "p", r.ID, casino.Red)
		if err != nil || r.State != Done || r.Translations[0] != "Feuer" || r.Debt != debt || r.Spin.Number != number {
			t.Fatalf("number %d: %+v, %v", number, r, err)
		}
	}
}

func TestDoubleClickPaysOnce(t *testing.T) {
	g := newGame(t, nil)
	r := start(t, g, "p", "fire")
	g.GiveUp(ctx, "p", r.ID)
	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if _, err := g.Pay(ctx, "p", r.ID); err == nil {
				ok.Add(1)
			}
		})
	}
	wg.Wait()
	if debt, _ := current(t, g, "p"); ok.Load() != 1 || debt != casino.Fee {
		t.Fatalf("%d payments, debt %d", ok.Load(), debt)
	}
}

func TestPlayersAreSeparate(t *testing.T) {
	g := newGame(t, nil)
	r := start(t, g, "alice", "fire")
	if _, err := g.GiveUp(ctx, "bob", r.ID); err == nil {
		t.Fatal("bob can touch alice's round")
	}
	if _, r := current(t, g, "bob"); r != nil {
		t.Fatal("bob sees a round")
	}
	if _, cur := current(t, g, "alice"); cur == nil || cur.ID != r.ID {
		t.Fatal("alice lost her round")
	}
}

func TestUnknownWordsCostNothing(t *testing.T) {
	g := newGame(t, nil)
	var ue *UserError
	_, err := g.Start(ctx, "p", "fier", "en", "de")
	if !errors.As(err, &ue) || len(ue.Suggestions) == 0 || ue.Suggestions[0] != "fire" {
		t.Fatalf("%v %+v", err, ue)
	}
	if _, r := current(t, g, "p"); r != nil {
		t.Fatal("a round was started")
	}
	for _, bad := range []string{"", "  ", strings.Repeat("a", 201), "this sentence is unknown"} {
		if _, err := g.Start(ctx, "p", bad, "en", "de"); !errors.As(err, &ue) {
			t.Errorf("%.10q: %v", bad, err)
		}
	}
	if _, err := g.Start(ctx, "p", "fire", "en", "fr"); !errors.As(err, &ue) {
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
	g.GiveUp(ctx, "p", r.ID)
	if r, _ = g.Pay(ctx, "p", r.ID); r.Translations[0] != "Das Haus brennt" {
		t.Errorf("%+v", r)
	}
	var ue *UserError
	if _, err := newGame(t, fake{errors.New("boom")}).Start(ctx, "p", "a b c d", "en", "de"); !errors.As(err, &ue) {
		t.Errorf("outage: %v", err)
	}
}

// Two instances behind a load balancer: every request may land on the other one.
func TestInstancesShareTheStore(t *testing.T) {
	a := newGame(t, nil)
	b := New(lex, nil, a.store)
	r := start(t, a, "p", "fire")
	if _, err := b.Preview(ctx, "p", r.ID, "x+t"); err != nil {
		t.Fatal(err)
	}
	if r, err := b.Answer(ctx, "p", r.ID, "x+t"); err != nil || r.State != Failed {
		t.Fatalf("%+v, %v", r, err)
	}
	var paid atomic.Int32
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if _, err := []*Game{a, b}[i%2].Pay(ctx, "p", r.ID); err == nil {
				paid.Add(1)
			}
		})
	}
	wg.Wait()
	if debt, r := current(t, a, "p"); paid.Load() != 1 || debt != casino.Fee || r.Translations[0] != "Feuer" {
		t.Fatalf("paid %d times, debt %d, %+v", paid.Load(), debt, r)
	}
}

func TestRoundsExpireButDebtsStay(t *testing.T) {
	g := newGame(t, nil)
	r := start(t, g, "p", "fire")
	g.GiveUp(ctx, "p", r.ID)
	g.Pay(ctx, "p", r.ID)
	g.update(ctx, "p", func(rec *record) error {
		rec.Round.Started = rec.Round.Started.Add(-roundTTL)
		return nil
	})
	if debt, r := current(t, g, "p"); debt != casino.Fee || r != nil {
		t.Fatalf("debt %d, round %+v", debt, r)
	}
}

type ttlStore struct {
	Store
	ttl  time.Duration
	size int
}

func (s *ttlStore) Update(ctx context.Context, player string, f UpdateFunc) error {
	return s.Store.Update(ctx, player, func(old []byte) ([]byte, time.Duration, error) {
		data, ttl, err := f(old)
		s.ttl, s.size = ttl, max(s.size, len(data))
		return data, ttl, err
	})
}

// The store must not fill up with people who only had a look.
func TestRecordsAreSmallAndShortLived(t *testing.T) {
	g := newGame(t, nil)
	s := &ttlStore{Store: g.store}
	g.store = s
	for range 200 {
		start(t, g, "p", "house")
	}
	if s.ttl != roundTTL || s.size > 4<<10 {
		t.Errorf("without debt: ttl %v, up to %d bytes", s.ttl, s.size)
	}
	r := start(t, g, "p", "fire")
	g.GiveUp(ctx, "p", r.ID)
	g.Pay(ctx, "p", r.ID)
	if s.ttl != DebtTTL {
		t.Errorf("with debt: ttl %v", s.ttl)
	}
}

func TestStoreOutageIsNotTheUsersFault(t *testing.T) {
	g := newGame(t, nil)
	g.store = broken{}
	_, err := g.Start(ctx, "p", "fire", "en", "de")
	var ue *UserError
	if err == nil || errors.As(err, &ue) {
		t.Errorf("start: %v", err)
	}
	if _, _, err := g.Current(ctx, "p"); err == nil {
		t.Error("current: no error")
	}
}

type broken struct{}

var errDown = errors.New("store is down")

func (broken) Get(context.Context, string) ([]byte, error)      { return nil, errDown }
func (broken) Update(context.Context, string, UpdateFunc) error { return errDown }
func (broken) Ping(context.Context) error                       { return errDown }
