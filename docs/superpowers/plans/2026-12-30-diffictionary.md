# Diffictionary Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ein Übersetzer EN↔DE, der jede Übersetzung hinter einer Matheaufgabe versteckt, deren Härte mit der Banalität des Wortes steigt.

**Architecture:** Ein Go-Binary liefert JSON-API und eingebettete PWA aus. Lösung und Übersetzung bleiben bis zum Abschluss einer Runde auf dem Server.

**Tech Stack:** Go (nur Standardbibliothek), HTML/CSS/JS ohne Build-Schritt, MathML, Python nur für den einmaligen Lexikon-Build.

**Spec:** `docs/superpowers/specs/2026-12-30-diffictionary-design.md`

## Global Constraints

- Modul `diffictionary`, `go 1.25`, keine externen Go-Dependencies.
- UI-Texte deutsch, Code und Kommentare englisch.
- Fee 20 €, Roulette-Verlust 40 €, 37 Felder (0–36), Null verliert.
- Tier-Grenzen: 25 / 38 / 50 / 65 / 80.

## Review Focus

1. Äquivalente Schreibweisen (`e^x/e^(4x)`, `cosh`, `0,5`, `y = …`) → richtig.
2. Fehlende schnelle PDE-Mode (`3e^(-4t)sin(2x)` ohne `e^(-25t)`-Term) → falsch.
3. Doppelklick auf Zahlen/Roulette → nur einmal belastet.
4. Übersetzung in irgendeiner Antwort vor dem Abschluss → darf nie vorkommen.
5. Tief verschachtelte oder riesige Eingabe → Fehlermeldung, kein Absturz.

### Task 1: Ausdrücke (`internal/expr`)

**Produces:** `Parse(src string, vars ...string) (Expr, error)`, `MustParse`, `Expr.Eval(map[string]float64) float64`, `MathML(Expr) string`, `Equal(a, b Expr, domain map[string]Range, tol float64, rng *rand.Rand) bool`, `type Range struct{Lo, Hi float64}`

- [x] Tests: Präzedenz (`-x^2`, `2^3^2`, `1/2x`), implizite Multiplikation (`3xe^(2x)`), `sin 2x`, `sin^2(x)`, Dezimalkomma, Unicode (`²`, `·`, `−`, `π`), Fehler mit deutscher Meldung, 10 000 Klammern → Fehler, MathML escaped.
- [x] Implementieren, `go test ./internal/expr` grün, Commit.

### Task 2: Aufgaben (`internal/challenge`)

**Consumes:** Task 1. **Produces:** `TierFor(banality int) Tier`, `Generate(t Tier, word string, rng *rand.Rand) *Challenge`, `(*Challenge).Check(input string, rng *rand.Rand) (bool, error)`, `(*Challenge).Solution() string`

- [x] Tests, je 200 Seeds: Ableitung gegen zentrale Differenzen, Integral gegen Simpson, ODE gegen RK4, PDE-Residuum und Randwerte gegen finite Differenzen; Review Focus 1 und 2.
- [x] Implementieren, Tests grün, Commit.

### Task 3: Lexikon und Übersetzer (`internal/lexicon`, `internal/translate`)

**Produces:** `lexicon.Load() (*Lexicon, error)`, `Lookup(from, text) (Entry, bool)`, `Banality(from, text) int`, `Suggest(from, text) []string`; `translate.DeepL{Key, BaseURL, Client}.Translate(ctx, text, from, to) (string, error)`

- [x] Tests: fire ≥ 80, epistemology < 25, `fires` = `fire`, `fier` → Vorschlag `fire`, Phrase nimmt Maximum; DeepL gegen `httptest`.
- [x] Implementieren, Tests grün, Commit.

### Task 4: Kasse und Spielablauf (`internal/casino`, `internal/game`)

**Produces:** `casino.Spin(Color, n int) Result`, `casino.OpenLedger(path) (*Ledger, error)`, `Ledger.Add(player, euros) (int, error)`; `game.Game` mit `Start`, `Answer`, `GiveUp`, `Pay`, `Spin`

- [x] Tests: 18 rot / 18 schwarz / 1 grün, EV 20,54 €, Ledger überlebt Neustart, Zahlen vor dem Scheitern verboten, 50 parallele `Pay` → einmal 20 €, fremder Spieler sieht die Runde nicht.
- [x] Implementieren, `go test -race` grün, Commit.

### Task 5: HTTP und PWA (`internal/httpapi`, `web`, `cmd/diffictionary`)

- [x] Tests: kompletter Ablauf über `httptest`, Übersetzung steht vor Abschluss in keinem Body, Cross-Origin-POST abgelehnt, Body-Limit.
- [x] UI bauen, im Browser am Desktop und als Handy durchspielen, Commit.

### Task 6: Auslieferung

- [x] README, Dockerfile, CI-Workflow, Lizenzhinweise der Daten; Cross-Compile für Linux/macOS/Windows; Commit.
