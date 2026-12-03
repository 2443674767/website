package main

import "testing"

func TestBlackjackTable(t *testing.T) { checkClassic(t, "blackjack") }
func TestBlackjackSpecial(t *testing.T) {
	if blackjackValue([]int{0, 13, 8}) != 21 || blackjackValue([]int{0, 13, 8, 9}) != 21 {
		t.Fatal("soft aces scored incorrectly")
	}
}

func TestBlackjackHitBustsAndAdvances(t *testing.T) {
	p := arcadePosition{Turn: 1, Status: "playing", Scores: make([]int, 2)}
	g := &blackjackTable{pos: &p, hands: [][]int{{9, 8}, {0, 12}}, stock: []int{7}}
	hit := 1
	if msg := g.act(&p, 1, arcadeRequest{X: &hit}); msg != "" || p.Turn != 2 || p.Scores[0] != 0 {
		t.Fatal("bust must score zero and advance")
	}
	stand := 0
	if msg := g.act(&p, 2, arcadeRequest{X: &stand}); msg != "" || p.Winner != 2 || p.Scores[1] != 21 {
		t.Fatal("standing on 21 failed")
	}
}
