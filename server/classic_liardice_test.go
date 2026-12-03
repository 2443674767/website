package main

import "testing"

func TestClassicLiarDice(t *testing.T) {
	checkClassic(t, "liardice")
	p := arcadePosition{Status: "playing", Turn: 2, Scores: []int{0, 0}}
	g := bluffDice{pos: &p, dice: [][]int{{6}, {6}}, bid: 2, face: 6, bidder: 1}
	i := 0
	if msg := g.act(&p, 2, arcadeRequest{X: &i}); msg != "" || p.Winner != 1 {
		t.Fatal(msg, p)
	}
}
