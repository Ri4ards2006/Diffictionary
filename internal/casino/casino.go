// Package casino holds the roulette wheel and everybody's play-money debts.
package casino

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

const (
	Fee     = 20 // euros for skipping the maths
	Loss    = 40 // euros for losing at roulette
	Pockets = 37 // European wheel, 0 to 36
)

type Color string

const (
	Red   Color = "red"
	Black Color = "black"
	Green Color = "green"
)

var redNumbers = []int{1, 3, 5, 7, 9, 12, 14, 16, 18, 19, 21, 23, 25, 27, 30, 32, 34, 36}

func ColorOf(n int) Color {
	switch {
	case n == 0:
		return Green
	case slices.Contains(redNumbers, n):
		return Red
	}
	return Black
}

type Result struct {
	Number int   `json:"number"`
	Color  Color `json:"color"`
	Won    bool  `json:"won"`
}

func Spin(bet Color, n int) Result {
	c := ColorOf(n)
	return Result{n, c, c == bet}
}

// Ledger stores debts per player. With a path it survives restarts.
type Ledger struct {
	mu    sync.Mutex
	path  string
	debts map[string]int
}

func OpenLedger(path string) (*Ledger, error) {
	l := &Ledger{path: path, debts: map[string]int{}}
	if path == "" {
		return l, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	// Refuse a broken file instead of starting empty and overwriting it.
	if err := json.Unmarshal(raw, &l.debts); err != nil {
		return nil, fmt.Errorf("ledger %s: %w", path, err)
	}
	return l, nil
}

func (l *Ledger) Debt(player string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.debts[player]
}

// Add books euros and returns the new debt. If saving fails nothing is booked.
func (l *Ledger) Add(player string, euros int) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	next := maps.Clone(l.debts)
	next[player] += euros
	if err := l.save(next); err != nil {
		return l.debts[player], fmt.Errorf("ledger: %w", err)
	}
	l.debts = next
	return next[player], nil
}

func (l *Ledger) save(debts map[string]int) error {
	if l.path == "" {
		return nil
	}
	raw, err := json.Marshal(debts)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(l.path), ".ledger-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(raw)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), l.path)
}
