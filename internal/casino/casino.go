// Package casino holds the games and their prices. It is all play money.
package casino

import "slices"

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
