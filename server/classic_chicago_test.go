package main

import "testing"

func TestClassicChicagoAllSeats(t *testing.T) { checkClassic(t, "chicago") }

func TestChicagoTargetWaitsForLastSeat(t *testing.T) {
	p := &arcadePosition{Turn: 1, Status: "playing", Scores: []int{0, 0}}
	g := &chicagoGame{pos: p, target: 11}
	g.scoreRoll(1, 6, 5)
	g.scoreRoll(2, 6, 6)
	if p.Scores[0] != 11 || p.Scores[1] != 0 || g.target != 12 || p.Turn != 1 {
		t.Fatal(p, g)
	}
	g.scoreRoll(1, 5, 6)
	g.scoreRoll(2, 6, 6)
	if p.Winner != 2 || p.Scores[1] != 12 {
		t.Fatal(p)
	}
}
