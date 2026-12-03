package main

import (
	"strings"
	"testing"
)

func TestMinesClassic(t *testing.T) { checkClassic(t, "mines") }

func TestMinesMechanics(t *testing.T) {
	p := boardPosition(3)
	g := newMineGame("", 3, p).(*mineGame)
	if msg := g.act(p, 1, arcadeRequest{X: new(int)}); msg != "" {
		t.Fatal(msg)
	}
	if g.mines[0] || !g.open[0] || p.Scores[0] < 1 {
		t.Fatal("first click unsafe")
	}
	for _, cell := range g.snapshot(2).(classicView).Board {
		if strings.Contains(cell, "雷") {
			t.Fatal("hidden mine leak")
		}
	}
}
