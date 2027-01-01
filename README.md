# Diffictionary

Ein Übersetzer Englisch ↔ Deutsch, der dich vorher rechnen lässt.
**Je banaler das Wort, desto härter die Aufgabe:** „epistemology“ kostet eine Addition,
„fire“ die Wärmeleitungsgleichung.

1. Wort eingeben.
2. Matheaufgabe lösen. Du hast einen Versuch.
3. Richtig: Übersetzung. Falsch oder aufgegeben: Roulette (Treffer gratis, daneben 40 €)
   oder ohne Risiko 20 € zahlen.

Es ist alles Spielgeld. Die Schulden stehen nur auf dem Deckel oben rechts.

| Banalität | Aufgabe |
|---|---|
| 0–24 | Addition |
| 25–37 | Quadratische Gleichung |
| 38–49 | Ableitung |
| 50–64 | Bestimmtes Integral |
| 65–79 | Lineare DGL 2. Ordnung |
| 80–100 | Lineare DGL 5. Ordnung oder PDE 2. Ordnung |

## Starten

```sh
go run ./cmd/diffictionary        # http://localhost:8080
```

| Einstellung | Bedeutung |
|---|---|
| `-addr` oder `PORT` | Adresse, Standard `:8080` |
| `-store` oder `DIFFICTIONARY_STORE` | Wo Runden und Schulden liegen: eine Datei (Standard `diffictionary.db`), `redis://host:6379/0` für mehrere Instanzen oder `memory` |
| `DEEPL_API_KEY` | optional: übersetzt auch ganze Sätze und unbekannte Wörter |

**Auf dem Handy:** Der Server braucht eine HTTPS-Adresse, dann lässt sich Diffictionary im
Browser über „Zum Startbildschirm“ installieren. Mit Docker:

```sh
docker build -t diffictionary .
docker run -p 8080:8080 -v diffictionary:/data diffictionary
```

## Eingabe

`3e^(-4t)sin(2x)`, `sin 2x`, `sin^2(x)`, `0,5x`, `(e²+1)/4`, `cosh(x)`, `u(x,t) = …`
gehen alle. Jede äquivalente Schreibweise zählt, und eine Vorschau zeigt vor dem Abgeben,
wie die Eingabe gelesen wird.

## Aufbau

```
cmd/diffictionary/         Server starten
internal/expr/       Parser, Auswertung, Vergleich, MathML
internal/challenge/  Aufgaben je Schwierigkeit
internal/lexicon/    Wörterbuch mit Banalitätswert (eingebettet)
internal/translate/  DeepL
internal/casino/     Roulette
internal/game/       Ablauf einer Runde
internal/store/      Runden und Schulden: Datei, Redis oder Speicher
internal/httpapi/    JSON-API und statische Dateien
web/static/          Oberfläche (PWA, ohne Build-Schritt)
tools/build_data.py  erzeugt das Wörterbuch neu
```

Aufgaben entstehen rückwärts: erst die Lösung, dann die Gleichung dazu. Geprüft wird
ohne CAS, indem Antwort und Lösung an Zufallspunkten verglichen werden. Lösung und
Übersetzung verlassen den Server erst, wenn die Runde entschieden ist.

```sh
go test ./...
```

## Lizenzen der Daten

Das eingebettete Wörterbuch enthält Daten aus Ding (GPL-2.0-or-later), wordfreq
(CC BY-SA 4.0) und WordNet; Details in
[`internal/lexicon/data/SOURCES.md`](internal/lexicon/data/SOURCES.md). Wer Diffictionary
weitergibt, muss das unter GPLv3-kompatiblen Bedingungen tun. Die STIX-Schriften stehen
unter der OFL ([`web/static/fonts/OFL.txt`](web/static/fonts/OFL.txt)).
