package casino

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestWheel(t *testing.T) {
	count := map[Color]int{}
	for n := range Pockets {
		count[ColorOf(n)]++
	}
	if count[Red] != 18 || count[Black] != 18 || count[Green] != 1 {
		t.Fatalf("wheel is rigged: %v", count)
	}
}

func TestRouletteCostsMoreThanPaying(t *testing.T) {
	for _, bet := range []Color{Red, Black} {
		cost := 0
		for n := range Pockets {
			if !Spin(bet, n).Won {
				cost += Loss
			}
		}
		if ev := float64(cost) / Pockets; math.Abs(ev-20.54) > 0.01 || ev <= Fee {
			t.Errorf("%s costs %.2f on average", bet, ev)
		}
	}
	if Spin(Green, 5).Won {
		t.Error("green should only win on zero")
	}
}

func TestLedgerSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	l, err := OpenLedger(path)
	if err != nil {
		t.Fatal(err)
	}
	l.Add("a", Fee)
	if debt, err := l.Add("a", Loss); debt != 60 || err != nil {
		t.Fatalf("debt %d, %v", debt, err)
	}
	l2, err := OpenLedger(path)
	if err != nil || l2.Debt("a") != 60 || l2.Debt("b") != 0 {
		t.Fatalf("after restart: %d, %v", l2.Debt("a"), err)
	}
}

func TestLedgerFailures(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.json")
	os.WriteFile(path, []byte("{broken"), 0o600)
	if _, err := OpenLedger(path); err == nil {
		t.Error("a broken ledger must not be silently replaced")
	}
	l, err := OpenLedger(filepath.Join(t.TempDir(), "missing", "ledger.json"))
	if err != nil {
		t.Fatal(err)
	}
	if debt, err := l.Add("a", Fee); err == nil || debt != 0 || l.Debt("a") != 0 {
		t.Errorf("failed save still booked %d (%v)", debt, err)
	}
}
