package main

import "testing"

func TestCountdown99Table(t *testing.T) { checkClassic(t, "countdown99") }
func TestCountdown99Special(t *testing.T) {
	if countdownTotal(96, 12, 0) != 99 || countdownTotal(3, 9, 0) != 0 || countdownTotal(96, 0, 11) != 107 {
		t.Fatal("special card totals incorrect")
	}
}

func TestCountdownEliminatesAndSkipsSeatInReverse(t *testing.T) {
	p := arcadePosition{Turn: 2, Status: "playing", Scores: make([]int, 3)}
	g := &countdownTable{pos: &p, hands: [][]int{{3}, {1, 2}, {7}}, out: make([]bool, 3), direction: -1, total: 99}
	zero := 0
	g.act(&p, 2, arcadeRequest{X: &zero})
	if !g.out[1] || p.Turn != 1 || g.total != 0 {
		t.Fatal("stuck player must exit and reset the count")
	}
}
