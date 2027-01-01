// Package game runs a round: word in, problem out, and the translation only
// after the player solved it, paid or gambled.
package game

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	mrand "math/rand/v2"
	"strings"
	"time"

	"github.com/Ri4ards2006/diffictionary/internal/casino"
	"github.com/Ri4ards2006/diffictionary/internal/challenge"
	"github.com/Ri4ards2006/diffictionary/internal/lexicon"
)

const (
	maxText  = 200
	roundTTL = 24 * time.Hour
	// DebtTTL is how long a player is remembered after the last move. Browsers cap
	// cookies at 400 days, so nobody could come back for an older debt anyway.
	DebtTTL = 400 * 24 * time.Hour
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

// UpdateFunc turns the old record, nil if there is none, into the new one and says
// how long to keep it. It may run several times; only the last run counts.
type UpdateFunc = func(old []byte) (data []byte, ttl time.Duration, err error)

// Store keeps one record per player. Update must be atomic: of two updates at the
// same time, one has to see what the other one wrote. An error from f leaves the
// record alone and comes back unchanged.
type Store interface {
	Get(ctx context.Context, player string) ([]byte, error)
	Update(ctx context.Context, player string, f UpdateFunc) error
	Ping(ctx context.Context) error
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

// record is what the store keeps per player. Round and debt share it, so paying is
// a single atomic write.
type record struct {
	Debt  int
	Round *round
}

type round struct {
	ID              string
	State           State
	Text, From, To  string
	Banality        int
	Challenge       *challenge.Challenge
	Translations    []string
	Correct, GaveUp bool
	Spin            *casino.Result
	Started         time.Time
}

// Game holds no player state of its own, so instances that share a store are
// interchangeable.
type Game struct {
	lex    *lexicon.Lexicon
	online Translator // nil without an API key
	store  Store
	spin   func() int
}

func New(lex *lexicon.Lexicon, online Translator, store Store) *Game {
	return &Game{lex: lex, online: online, store: store,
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
	r := &round{
		ID: rand.Text(), State: Open, Text: text, From: from, To: to, Banality: banality,
		Challenge:    challenge.Generate(challenge.TierFor(banality), key, newRNG()),
		Translations: translations, Started: time.Now(),
	}
	return g.update(ctx, player, func(rec *record) error {
		rec.Round = r
		return nil
	})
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

// encode leaves < and > alone. Escaped, the MathML would triple the record.
func (rec record) encode() ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(rec)
	return b.Bytes(), err
}

func decode(data []byte) (record, error) {
	var rec record
	if data == nil {
		return rec, nil
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return rec, fmt.Errorf("game: stored record: %w", err)
	}
	if rec.Round != nil && time.Since(rec.Round.Started) > roundTTL {
		rec.Round = nil
	}
	return rec, nil
}

// update changes the player's record and returns the round as the player may see it.
func (g *Game) update(ctx context.Context, player string, f func(*record) error) (Round, error) {
	var rec record
	err := g.store.Update(ctx, player, func(old []byte) ([]byte, time.Duration, error) {
		var err error
		if rec, err = decode(old); err != nil {
			return nil, 0, err
		}
		if err := f(&rec); err != nil {
			return nil, 0, err
		}
		ttl := roundTTL
		if rec.Debt > 0 {
			ttl = DebtTTL
		}
		data, err := rec.encode()
		return data, ttl, err
	})
	if err != nil {
		return Round{}, err
	}
	return rec.view(), nil
}

// view is the one place that decides what the player gets to see.
func (rec record) view() Round {
	r, c := rec.Round, rec.Round.Challenge
	v := Round{
		ID: r.ID, State: r.State, Text: r.Text, From: r.From, To: r.To, Banality: r.Banality,
		Tier: int(c.Tier), Name: c.Name, Ask: c.Ask, Statement: c.Statement, Hint: c.Hint, Vars: c.Vars,
		Correct: r.Correct, GaveUp: r.GaveUp, Spin: r.Spin, Debt: rec.Debt,
	}
	if r.State != Open {
		v.Solution = c.Solution()
	}
	if r.State == Done {
		v.Translations = r.Translations
	}
	return v
}

// Current returns the debt and, if there is one, the running round, so that a
// reload does not lose the problem.
func (g *Game) Current(ctx context.Context, player string) (debt int, r *Round, err error) {
	rec, err := g.load(ctx, player)
	if err != nil {
		return 0, nil, err
	}
	if rec.Round != nil {
		v := rec.view()
		r = &v
	}
	return rec.Debt, r, nil
}

func (g *Game) load(ctx context.Context, player string) (record, error) {
	data, err := g.store.Get(ctx, player)
	if err != nil {
		return record{}, err
	}
	return decode(data)
}

// Ready reports whether rounds can be stored.
func (g *Game) Ready(ctx context.Context) error { return g.store.Ping(ctx) }

func (rec record) expect(id string, want State) error {
	if rec.Round == nil || rec.Round.ID != id {
		return errNoRound
	}
	if rec.Round.State != want {
		return errState
	}
	return nil
}

// step runs f on the player's round if it is in the wanted state.
func (g *Game) step(ctx context.Context, player, id string, want State, f func(*record) error) (Round, error) {
	return g.update(ctx, player, func(rec *record) error {
		if err := rec.expect(id, want); err != nil {
			return err
		}
		return f(rec)
	})
}

// Preview shows how an answer will be read, without using up the attempt. It runs
// on every keystroke and therefore only reads.
func (g *Game) Preview(ctx context.Context, player, id, input string) (string, error) {
	rec, err := g.load(ctx, player)
	if err != nil {
		return "", err
	}
	if err := rec.expect(id, Open); err != nil {
		return "", err
	}
	out, err := rec.Round.Challenge.Preview(input)
	if err != nil {
		return "", &UserError{Msg: err.Error()}
	}
	return out, nil
}

// Answer is the one attempt. Input that cannot be read does not count.
func (g *Game) Answer(ctx context.Context, player, id, input string) (Round, error) {
	return g.step(ctx, player, id, Open, func(rec *record) error {
		ok, err := rec.Round.Challenge.Check(input, newRNG())
		if err != nil {
			return &UserError{Msg: err.Error()}
		}
		rec.Round.Correct = ok
		rec.Round.State = Failed
		if ok {
			rec.Round.State = Done
		}
		return nil
	})
}

func (g *Game) GiveUp(ctx context.Context, player, id string) (Round, error) {
	return g.step(ctx, player, id, Open, func(rec *record) error {
		rec.Round.GaveUp = true
		rec.Round.State = Failed
		return nil
	})
}

func (g *Game) Pay(ctx context.Context, player, id string) (Round, error) {
	return g.step(ctx, player, id, Failed, func(rec *record) error {
		rec.Debt += casino.Fee
		rec.Round.State = Done
		return nil
	})
}

func (g *Game) Roulette(ctx context.Context, player, id string, bet casino.Color) (Round, error) {
	if bet != casino.Red && bet != casino.Black {
		return Round{}, &UserError{Msg: "Setz auf Rot oder Schwarz."}
	}
	return g.step(ctx, player, id, Failed, func(rec *record) error {
		res := casino.Spin(bet, g.spin())
		if !res.Won {
			rec.Debt += casino.Loss
		}
		rec.Round.Spin = &res
		rec.Round.State = Done
		return nil
	})
}
