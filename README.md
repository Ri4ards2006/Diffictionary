<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./assets/banner-dark.png" />
  <img src="./assets/banner-light.png" alt="Diffictionary: the translator that makes you do the maths first. fire, heat equation, Feuer." width="100%" />
</picture>

### *The simpler the word, the harder the maths.*

[![ci](https://github.com/Ri4ards2006/Diffictionary/actions/workflows/ci.yml/badge.svg)](https://github.com/Ri4ards2006/Diffictionary/actions/workflows/ci.yml)
[![License: GPL-3.0](https://img.shields.io/badge/license-GPL--3.0-blue)](LICENSE)

![Go](https://img.shields.io/badge/Go-00ADD8?style=flat-square&logo=go&logoColor=white)
![WebAssembly](https://img.shields.io/badge/WebAssembly-654FF0?style=flat-square&logo=webassembly&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-DC382D?style=flat-square&logo=redis&logoColor=white)
![PWA](https://img.shields.io/badge/PWA-5A0FC8?style=flat-square&logo=pwa&logoColor=white)

[**Quick start**](#quick-start) · [**Difficulty**](#difficulty) · [**Architecture**](#architecture) · [**Scaling**](#scaling) · [**Limits**](#limits)

</div>

---

**Diffictionary** is an English ↔ German translator with a toll gate. Before you get a translation, you solve a maths problem, and the more banal the word, the harder the problem. *epistemology* costs an addition. *fire* costs the heat equation. If you can't solve it, you pay €20 or play roulette. The UI is in German.

> **All play money.** Your debts are a number in the corner of the screen. There is no payment of any kind.

| `fire`: one round, start to finish | `house`: a fifth-order ODE | `epistemology`: an addition |
| :---: | :---: | :---: |
| <img src="./assets/demo.gif" width="260" alt="Typing fire, failing the heat equation, betting on red and getting Feuer" /> | <img src="./assets/problem.png" width="260" alt="A linear ODE of fifth order with five initial values" /> | <img src="./assets/solved.png" width="260" alt="6 + 2 solved, translation Erkenntnistheorie, in dark mode" /> |

## How a round works

1. **Enter a word.** Typos get a suggestion instead of a cheap problem, so *fier* is no way around *fire*.
2. **Solve the problem.** You have one attempt. A live preview shows how your input is read, and input that can't be read doesn't count.
3. **Get the translation.**

| Your answer | What happens | Price |
| :--- | :--- | ---: |
| Correct | translation | free |
| Wrong or given up | roulette, your colour comes up | free |
| | roulette, anything else | €40 |
| | pay without playing | €20 |

Roulette costs €20.54 on average, so paying is the better deal.

## Difficulty

Every word has a banality score from 0 to 100: 70 % how common it is, 30 % how concrete it is. In a phrase, the most banal word decides.

| Banality | Problem | Example |
| :--- | :--- | :--- |
| 0–24 | Addition | epistemology |
| 25–37 | Quadratic equation | catharsis |
| 38–49 | Derivative | ambiguity |
| 50–64 | Definite integral | screwdriver |
| 65–79 | Linear ODE, 2nd order | love |
| 80–100 | Linear ODE, 5th order, or a PDE | house, dog |

Fire words always get the heat equation, water words the wave equation.

Any equivalent notation is accepted: `3e^(-4t)sin(2x)`, `sin^2(x)`, `0,5x`, `(e²+1)/4`, `u(x,t) = …`

## Quick start

Needs [Go](https://go.dev/dl/) 1.26 or newer. The dictionary is built in, no API key required.

```bash
git clone https://github.com/Ri4ards2006/Diffictionary
cd Diffictionary
go run ./cmd/diffictionary
```

Then open `http://localhost:8080`.

| Flag | Environment | Effect | Default |
| :--- | :--- | :--- | :--- |
| `-addr` | `PORT` | listen address | `:8080` |
| `-store` | `DIFFICTIONARY_STORE` | a file, `redis://host:6379/0` or `memory` | `diffictionary.db` |
| | `DEEPL_API_KEY` | also translates whole sentences | off |

**On a phone,** open the page and add it to the home screen. Browsers only offer that over HTTPS.

## Architecture

```text
   BROWSER                            ONE GO BINARY                          STORE
+------------+      +--------------------------------------------+      +------------+
|            |      |  httpapi     JSON API, static files        |      |  file      |
|  PWA, no   | HTTP |     │                                      |      |  (bbolt)   |
|  framework | ───> |     ▼                                      | ───> |            |
|  MathML    |      |  game        rules of a round              |  1   |  or Redis  |
|            |      |     │                                      | rec. |            |
+------------+      |     ├─> lexicon    words, banality, typos  | per  |  or memory |
                    |     ├─> challenge  problems and checking   | user |            |
                    |     │      └─> expr   parser, MathML       |      +------------+
                    |     ├─> casino     roulette, prices        |
                    |     └─> translate  DeepL, optional         |
                    +--------------------------------------------+
```

- **Problems are built backwards.** Pick the solution first, then derive the equation and its boundary values. Nothing ever has to be solved, and the answer is unique.
- **No computer algebra.** Your answer and the solution are compared at 32 random points. Two different formulas don't agree on all of them.
- **No spoilers.** The server sends the solution and the translation only once the round allows it.
- **No build step.** The frontend is plain HTML, CSS and JavaScript, embedded in the binary.

| Path | Contents |
| :--- | :--- |
| `cmd/diffictionary/` | the server |
| `cmd/browser/`, `web/pages/` | the same game as WebAssembly, for hosting without a server |
| `internal/` | the packages from the diagram |
| `web/static/` | the user interface |
| `deploy/`, `compose.yaml` | several instances behind Caddy, with Redis |
| `tools/` | dictionary build, load test |

## Scaling

Instances keep no player data of their own. Everything about a player is one small record in the store, changed in a single atomic step, so any instance can answer any request.

```bash
docker compose up --build --scale app=5                 # http://localhost
DOMAIN=example.com docker compose up --build -d         # with automatic HTTPS
```

| Setup | For |
| :--- | :--- |
| One binary with a file | one machine; survives restarts |
| Several instances with Redis | more players than one machine can take, and updates without downtime |
| WebAssembly on a static host | no server at all; every player brings their own CPU |

**Measured** with `go run ./tools/load`, 200 players at once, server and load test sharing 4 cores:

| One instance with | Requests/s | p99 |
| :--- | ---: | ---: |
| memory | 21,600 | 30 ms |
| file | 14,400 | 30 ms |
| Redis | 13,600 | 32 ms |

The load test also keeps its own books and stops at the first failed request or wrong debt.

**Updates without downtime:** on `SIGTERM` an instance keeps answering for three seconds while the proxy moves on. Restarting three instances one after the other, with 200 players at full speed, lost no request.

## Tests

```bash
go test -race ./...
```

| What is checked | How |
| :--- | :--- |
| Every solution really solves its problem | 300 random problems per type, verified with finite differences, Simpson and Runge-Kutta |
| Double clicks and parallel instances book once | 50 payments at once, and 20 spread over two instances |
| Stopping an instance loses no request | CI stops a real container behind Caddy while the load test runs |
| All stores behave the same | one test suite against memory, file and a real Redis |
| The translation never leaks early | every API response of a round is searched for it |
| The typo search misses nothing | compared with a full scan of the dictionary |

## Limits

- Without a DeepL key there are only single words and fixed phrases, no sentences.
- The best translation is not always listed first. The order comes from word frequency, not from context.
- There are no accounts. Debts belong to a browser cookie, and deleting it clears them.
- In the WebAssembly version the solution is on your own device, so you can cheat.

## License

[GPL-3.0](LICENSE), because the built-in dictionary contains data from [Ding](https://dict.tu-chemnitz.de/) (GPL) and wordfreq (CC BY-SA). All sources are listed in [SOURCES.md](internal/lexicon/data/SOURCES.md). The STIX Two fonts are under the [OFL](web/static/fonts/OFL.txt).
