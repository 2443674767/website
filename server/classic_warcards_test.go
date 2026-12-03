package main

import (
	"strings"
	"testing"
)

func TestWarcardsTable(t *testing.T) { checkClassic(t, "warcards") }
func TestWarcardsSpecial(t *testing.T) {
	if warRank(0) <= warRank(12) || warRank(1) >= warRank(2) {
		t.Fatal("ace must beat king, two must lose to three")
	}
}

func TestWarcardsHiddenCommitAndCarriedPot(t *testing.T) {
	p := arcadePosition{Turn: 1, Status: "playing", Scores: make([]int, 2)}
	g := &warTable{pos: &p, hands: [][]int{{12, 0}, {25, 1}}, played: make([]int, 2), round: 7, pot: 1}
	zero := 0
	action := arcadeRequest{X: &zero}
	g.act(&p, 1, action)
	if strings.Contains(g.snapshot(2).(classicView).Text, classicCardName(12)) {
		t.Fatal("first player's secret commitment leaked")
	}
	g.act(&p, 2, action)
	if g.pot != 2 || p.Scores[0] != 0 || p.Scores[1] != 0 {
		t.Fatal("tied battle must carry the prize")
	}
	g.act(&p, 1, action)
	g.act(&p, 2, action)
	if p.Winner != 1 || p.Scores[0] != 2 {
		t.Fatal("ace should claim the carried prize")
	}
}
