// Package game runs a round: word in, problem out, and the translation only
// after the player solved it, paid or gambled.
package game

import (
	"context"
	"crypto/rand"
	"log"
	mrand "math/rand/v2"
	"strings"
	"sync"
	"time"

	"calator/internal/casino"
	"calator/internal/challenge"
	"calator/internal/lexicon"
)

const (
	maxText  = 200
	roundTTL = 24 * time.Hour
)

type State string

const (
	Open   State = "open"   // waiting for an answer
	Failed State = "failed" // wrong or given up: pay or gamble
	Done   State = "done"   // translation handed out
)

// UserError is shown to the player as it is.
type UserError struct {
	Msg         string
	Suggestions []string
}

func (e *UserError) Error() string { return e.Msg }

var (
	errNoRound = &UserError{Msg: "Diese Runde gibt es nicht mehr. Gib das Wort noch einmal ein."}
	errState   = &UserError{Msg: "Das geht in dieser Runde nicht mehr."}
)

type Translator interface {
	Translate(ctx context.Context, text, from, to string) (string, error)
}

// Round is everything the player may see. Solution and Translations stay empty
// until the state allows them; see view.
type Round struct {
	ID           string         `json:"id"`
	State        State          `json:"state"`
	Text         string         `json:"text"`
	From         string         `json:"from"`
	To           string         `json:"to"`
	Banality     int            `json:"banality"`
	Tier         int            `json:"tier"`
	Name         string         `json:"name"`
	Ask          string         `json:"ask"`
	Statement    [][]string     `json:"statement"`
	Hint         string         `json:"hint"`
	Vars         []string       `json:"vars"`
	Correct      bool           `json:"correct"`
	GaveUp       bool           `json:"gaveUp"`
	Solution     string         `json:"solution,omitempty"`
	Translations []string       `json:"translations,omitempty"`
	Spin         *casino.Result `json:"spin,omitempty"`
	Debt         int            `json:"debt"`
}

type round struct {
	Round
	challenge    *challenge.Challenge
	translations []string
	started      time.Time
}

type Game struct {
	lex    *lexicon.Lexicon
	online Translator // nil without an API key
	ledger *casino.Ledger
	spin   func() int

	mu     sync.Mutex
	rounds map[string]*round // one per player
}

func New(lex *lexicon.Lexicon, online Translator, ledger *casino.Ledger) *Game {
	return &Game{lex: lex, online: online, ledger: ledger, rounds: map[string]*round{},
		spin: func() int { return mrand.IntN(casino.Pockets) }}
}

func newRNG() *mrand.Rand { return mrand.New(mrand.NewPCG(mrand.Uint64(), mrand.Uint64())) }

// Sentences reports whether whole sentences can be translated.
func (g *Game) Sentences() bool { return g.online != nil }

// Start finds the translation first and only then sets a problem, so nobody
// solves or pays for a word that cannot be translated.
func (g *Game) Start(ctx context.Context, player, text, from, to string) (Round, error) {
	text = strings.Join(strings.Fields(text), " ")
	switch {
	case !(from == "en" && to == "de" || from == "de" && to == "en"):
		return Round{}, &UserError{Msg: "Diese Sprachrichtung gibt es nicht."}
	case text == "":
		return Round{}, &UserError{Msg: "Gib zuerst ein Wort ein."}
	case len([]rune(text)) > maxText:
		return Round{}, &UserError{Msg: "Das ist zu lang. Höchstens 200 Zeichen."}
	}
	translations, key, err := g.translate(ctx, text, from, to)
	if err != nil {
		return Round{}, err
	}
	banality := g.lex.Banality(from, text)
	c := challenge.Generate(challenge.TierFor(banality), key, newRNG())
	r := &round{
		Round: Round{
			ID: rand.Text(), State: Open, Text: text, From: from, To: to, Banality: banality,
			Tier: int(c.Tier), Name: c.Name, Ask: c.Ask, Statement: c.Statement, Hint: c.Hint, Vars: c.Vars,
		},
		challenge: c, translations: translations, started: time.Now(),
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for p, old := range g.rounds {
		if time.Since(old.started) > roundTTL {
			delete(g.rounds, p)
		}
	}
	g.rounds[player] = r
	return g.view(player, r), nil
}

func (g *Game) translate(ctx context.Context, text, from, to string) (translations []string, key string, err error) {
	if e, ok := g.lex.Lookup(from, text); ok {
		return e.Translations, e.Key, nil
	}
	if g.online != nil {
		s, err := g.online.Translate(ctx, text, from, to)
		if err != nil {
			log.Print(err)
			return nil, "", &UserError{Msg: "Der Übersetzungsdienst antwortet gerade nicht. Versuch es gleich noch einmal."}
		}
		return []string{s}, text, nil
	}
	if strings.Contains(text, " ") {
		return nil, "", &UserError{Msg: "Ganze Sätze gehen nur mit DeepL-Key. Versuch ein einzelnes Wort."}
	}
	return nil, "", &UserError{Msg: "Dieses Wort kenne ich nicht.", Suggestions: g.lex.Suggest(from, text)}
}

// view copies the round and adds what the current state allows the player to see.
func (g *Game) view(player string, r *round) Round {
	v := r.Round
	v.Debt = g.ledger.Debt(player)
	if r.State != Open {
		v.Solution = r.challenge.Solution()
	}
	if r.State == Done {
		v.Translations = r.translations
	}
	return v
}

// Current returns the player's round, so that a reload does not lose the problem.
func (g *Game) Current(player string) (Round, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	r, ok := g.rounds[player]
	if !ok {
		return Round{}, false
	}
	return g.view(player, r), true
}

func (g *Game) Debt(player string) int { return g.ledger.Debt(player) }

// step runs f on the player's round under the lock, if it is in the wanted state.
func (g *Game) step(player, id string, want State, f func(*round) error) (Round, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	r, ok := g.rounds[player]
	if !ok || r.ID != id {
		return Round{}, errNoRound
	}
	if r.State != want {
		return Round{}, errState
	}
	if err := f(r); err != nil {
		return Round{}, err
	}
	return g.view(player, r), nil
}

// Preview shows how an answer will be read, without using up the attempt.
func (g *Game) Preview(player, id, input string) (string, error) {
	var out string
	_, err := g.step(player, id, Open, func(r *round) error {
		var err error
		if out, err = r.challenge.Preview(input); err != nil {
			return &UserError{Msg: err.Error()}
		}
		return nil
	})
	return out, err
}

// Answer is the one attempt. Input that cannot be read does not count.
func (g *Game) Answer(player, id, input string) (Round, error) {
	return g.step(player, id, Open, func(r *round) error {
		ok, err := r.challenge.Check(input, newRNG())
		if err != nil {
			return &UserError{Msg: err.Error()}
		}
		r.Correct = ok
		r.State = Failed
		if ok {
			r.State = Done
		}
		return nil
	})
}

func (g *Game) GiveUp(player, id string) (Round, error) {
	return g.step(player, id, Open, func(r *round) error {
		r.GaveUp = true
		r.State = Failed
		return nil
	})
}

func (g *Game) Pay(player, id string) (Round, error) {
	return g.step(player, id, Failed, func(r *round) error {
		if _, err := g.ledger.Add(player, casino.Fee); err != nil {
			return err
		}
		r.State = Done
		return nil
	})
}

func (g *Game) Roulette(player, id string, bet casino.Color) (Round, error) {
	if bet != casino.Red && bet != casino.Black {
		return Round{}, &UserError{Msg: "Setz auf Rot oder Schwarz."}
	}
	return g.step(player, id, Failed, func(r *round) error {
		res := casino.Spin(bet, g.spin())
		if !res.Won {
			if _, err := g.ledger.Add(player, casino.Loss); err != nil {
				return err
			}
		}
		r.Spin = &res
		r.State = Done
		return nil
	})
}
