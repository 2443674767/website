package main

import "testing"

func TestClassicHigherlowerAllSeats(t *testing.T) { checkClassic(t, "higherlower") }

func TestHigherLowerAceLowAndEqualRanks(t *testing.T) {
	p := &arcadePosition{Status: "playing", Turn: 1, Scores: []int{0, 0}}
	g := &higherLowerGame{pos: p, current: 12, deck: []int{13, 26, 1}, round: 1}
	up, down := 0, 1
	for _, action := range []int{down, up, up} {
		if err := g.act(p, p.Turn, arcadeRequest{X: &action}); err != "" {
			t.Fatal(err)
		}
	}
	if p.Scores[0] != 2 || p.Scores[1] != 0 || g.current != 1 || g.round != 2 {
		t.Fatal(p, g)
	}
}
