package casino

import (
	"math"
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
