package main

import (
	"slices"
	"testing"
)

func TestThirtyoneTable(t *testing.T) { checkClassic(t, "thirtyone") }
func TestThirtyoneSpecial(t *testing.T) {
	if thirtyoneValue([]int{0, 9, 12}) != 31 || thirtyoneValue([]int{0, 22, 25}) != 20 {
		t.Fatal("only a single suit counts")
	}
}

func TestThirtyonePrivateDrawAndKnock(t *testing.T) {
	p := arcadePosition{Turn: 1, Status: "playing", Scores: make([]int, 2)}
	g := &thirtyoneTable{pos: &p, hands: [][]int{{2, 15, 28}, {1, 14, 27}}, stock: []int{11}, up: 8, drawn: -1}
	draw := 3
	g.act(&p, 1, arcadeRequest{X: &draw})
	if p.Turn != 1 || !slices.Contains(g.snapshot(1).(classicView).Board, "刚摸到 "+classicCardName(11)) || slices.Contains(g.snapshot(2).(classicView).Board, "刚摸到 "+classicCardName(11)) {
		t.Fatal("draw must stay private until the discard")
	}
	g.act(&p, 1, arcadeRequest{X: &draw})
	knock := 3
	g.act(&p, 2, arcadeRequest{X: &knock})
	if p.Turn != 1 || g.knocker != 2 {
		t.Fatal("knocking must give the other player a final turn")
	}
	g.act(&p, 1, arcadeRequest{X: &knock})
	if p.Winner != 1 {
		t.Fatal("last turn should settle the same-suit scores")
	}
}
