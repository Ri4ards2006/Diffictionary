# Diffictionary – Design

**Status:** im Chat freigegeben am 30.12.2026.

## Warum

Ein Übersetzer als Witz: Je banaler das Wort, desto härter die Matheaufgabe, die
man vorher lösen muss. "epistemology" kostet eine Addition, "fire" eine partielle
DGL. Die Aufgaben sind Mittel zum Zweck: Sie sind die Maut vor der Übersetzung.

## Ablauf (vom Auftraggeber festgelegt)

1. Wort eingeben.
2. **Vor** der Übersetzung kommt eine Matheaufgabe.
3. Richtig gelöst: Übersetzung.
4. Nicht gelöst: 20 € zahlen **oder** Roulette spielen. Danach gibt es die Übersetzung.

## Ziele

- Läuft auf jedem Gerät: ein Go-Binary, dazu eine installierbare Web-App (PWA).
- Funktioniert ohne API-Key; DeepL ist optional und bringt ganze Sätze.
- Jede mathematisch äquivalente Schreibweise zählt als richtig.

## Nicht-Ziele

- Echtes Geld. Schulden sind Spielgeld (Glücksspielrecht, Store-Regeln).
- Accounts, Bestenlisten, Browser-Extension.

**Gescheitert wäre es, wenn** die App eine richtige Lösung ablehnt, die Übersetzung
vor dem Lösen im Netzwerk-Tab steht oder man für ein unbekanntes Wort bezahlt.

## Ansätze

| Ansatz | Trade-off |
|---|---|
| **Go-Server + PWA (gewählt)** | Eine Sprache, ein Binary, Lösung bleibt auf dem Server. Braucht Netz. |
| C++-Core als WASM + Go-API | Offline-fähig, aber zwei Toolchains, und die Lösung liegt beim Client. |
| Qt/QML nativ | Fühlt sich nativer an, dafür Store- und Build-Aufwand pro Plattform. |

## Regeln

**Banalität 0–100** = 70 % Worthäufigkeit (Zipf 2–5) + 30 % Konkretheit (WordNet-Kategorien).
Flektierte Formen erben den Wert der Grundform. In Phrasen zählt das banalste Wort.

| Banalität | Aufgabe |
|---|---|
| 0–24 | Addition |
| 25–37 | Quadratische Gleichung |
| 38–49 | Ableitung |
| 50–64 | Bestimmtes Integral |
| 65–79 | Lineare DGL 2. Ordnung |
| 80–100 | Lineare DGL 5. Ordnung oder PDE 2. Ordnung (Wärme, Welle, Laplace) |

Feuer-Wörter bekommen die Wärmeleitungsgleichung, Wasser-Wörter die Wellengleichung.

**Prüfen:** Aufgaben entstehen rückwärts aus der Lösung. Die Antwort wird geparst und an
Zufallspunkten mit der Lösung verglichen, kein CAS. Rand- und Anfangswerte machen
die Lösung eindeutig. Bei PDEs liegt das Zeitfenster so, dass auch die schnellste Mode
noch sichtbar ist.

**Ein Versuch.** Tippfehler, die sich nicht parsen lassen, zählen nicht. Eine
Live-Vorschau zeigt vor dem Abgeben, wie die Eingabe gelesen wird.

**Nicht gelöst (falsch oder aufgegeben):** Lösung wird gezeigt, dann
- *Zahlen:* 20 € Schulden, Übersetzung.
- *Roulette:* Rot oder Schwarz. Treffer: gratis. Daneben oder Null: 40 € Schulden.
  Die Übersetzung gibt es in beiden Fällen. Erwartungswert 40 · 19/37 = 20,54 €.

Roulette ist der Hauptweg: Das Rad steht sofort auf dem Tisch, Zahlen ist die Nebenoption.
Blackjack ist als zweites Spiel vorgemerkt, aber nicht Teil dieser Version.

**Unbekanntes Wort:** keine Aufgabe, keine Kosten, stattdessen "Meintest du …?".
Sonst wäre "fier" ein seltenes Wort und damit ein billiges "fire".

## Skalierung (ergänzt am 01.01.2027)

Instanzen halten keinen Spielerzustand. Pro Spieler gibt es einen Datensatz (Schulden und
laufende Runde zusammen, unter 4 KB), der nur als Ganzes und atomar geändert wird.

| Entscheidung | Warum | Verworfen |
|---|---|---|
| Ein Datensatz statt getrennter Tabellen | Bezahlen ist ein Schreibvorgang, Doppelklicks buchen einmal | Runde und Schulden getrennt: braucht Transaktionen über zwei Schlüssel |
| Redis mit `WATCH` | Kein Lock, das eine abgestürzte Instanz hinterlassen kann | Verteilte Locks, Sticky Sessions |
| bbolt-Datei für eine Instanz | Kein zweiter Dienst nötig, Runden überleben Neustarts | JSON-Datei: schreibt jedes Mal alles neu |
| Ohne Schulden 24 h, sonst 400 Tage | Besucher, die nur schauen, füllen den Speicher nicht | |
| Browser-Version als WebAssembly | Gleicher Go-Code ohne Server auf GitHub Pages | Zweite Implementierung in JavaScript |

## Dem Umsetzer überlassen

Paketzuschnitt, Optik, konkrete Zahlenbereiche der Aufgaben.
