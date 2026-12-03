package main

import "testing"

func TestClassicBeetleAllSeats(t *testing.T) { checkClassic(t, "beetle") }

func TestBeetleRequiresBodyAndHead(t *testing.T) {
	p := &arcadePosition{Status: "playing", Turn: 1, Scores: []int{0, 0}}
	g := &beetleGame{pos: p, parts: make([][7]int, 2)}
	for _, face := range []int{5, 1, 6, 6, 2, 5, 1, 1, 1} {
		g.applyDie(1, face)
	}
	if g.parts[0] != [7]int{0, 2, 0, 0, 0, 1, 1} || p.Scores[0] != 4 {
		t.Fatal(g.parts, p)
	}
	g.parts[0] = beetleLimit
	g.parts[0][3]--
	p.Scores[0] = 13
	g.applyDie(1, 3)
	if p.Winner != 1 || p.Scores[0] != 14 {
		t.Fatal(p)
	}
}
