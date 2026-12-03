package main

import (
	"strings"
	"testing"
)

func TestBattleshipsClassic(t *testing.T) { checkClassic(t, "battleships") }

func TestBattleshipsMechanics(t *testing.T) {
	p := boardPosition(3)
	g := newFleetGame("", 3, p).(*fleetGame)
	for _, sea := range g.fleet {
		total := 0
		for _, s := range sea {
			if s {
				total++
			}
		}
		if total != 5 {
			t.Fatal("incomplete fleet")
		}
	}
	g.target = 2
	v := g.snapshot(1).(classicView)
	for _, cell := range v.Board {
		if strings.Contains(cell, "舰") {
			t.Fatal("enemy fleet leaked")
		}
	}
	if err := g.act(p, 1, arcadeRequest{X: new(int)}); err != "" || !g.fired[1][0] || p.Turn != 2 {
		t.Fatalf("shot: %s, turn %d", err, p.Turn)
	}
}
