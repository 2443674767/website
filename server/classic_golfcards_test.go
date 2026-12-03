package main

import (
	"strings"
	"testing"
)

func TestGolfcardsTable(t *testing.T) { checkClassic(t, "golfcards") }
func TestGolfcardsSpecial(t *testing.T) {
	if golfPenalty([]int{0, 1, 13, 12}) != -2 {
		t.Fatal("paired column cancels, two scores -2, king scores zero")
	}
}

func TestGolfPrivatePeekAndReveal(t *testing.T) {
	p := arcadePosition{Turn: 1, Status: "playing", Scores: make([]int, 2)}
	g := &golfTable{pos: &p, hands: [][]int{{2, 3, 4, 5}, {15, 16, 17, 18}}, known: make([][4]bool, 2), stock: []int{12}, up: 9, drawn: -1}
	owner, guest := g.snapshot(1).(classicView), g.snapshot(2).(classicView)
	if !strings.Contains(owner.Board[0], classicCardName(2)) || strings.Contains(owner.Board[0], classicCardName(4)) || strings.Contains(guest.Board[0], classicCardName(2)) {
		t.Fatal("private peek exposed wrong cards")
	}
	draw := 4
	g.act(&p, 1, arcadeRequest{X: &draw})
	flipThird := 6
	g.act(&p, 1, arcadeRequest{X: &flipThird})
	if g.up != 12 || !g.known[0][2] || !strings.Contains(g.snapshot(2).(classicView).Board[0], classicCardName(4)) {
		t.Fatal("discard-and-reveal failed")
	}
}
