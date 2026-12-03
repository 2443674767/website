package main

import "testing"

func TestMancalaClassic(t *testing.T) { checkClassic(t, "mancala") }

func TestMancalaMechanics(t *testing.T) {
	p := boardPosition(2)
	g := &sowingGame{pits: []int{1, 0, 1, 0, 2, 2, 2, 0}, pos: p}
	i := 1
	if msg := g.act(p, 1, arcadeRequest{X: &i}); msg != "" {
		t.Fatal(msg)
	}
	if p.Turn != 1 || g.pits[3] != 1 {
		t.Fatal("last seed in store should retain turn")
	}
	if msg := g.act(p, 1, arcadeRequest{X: new(int)}); msg != "" {
		t.Fatal(msg)
	}
	if g.pits[3] != 4 || g.pits[5] != 0 {
		t.Fatalf("capture failed: %v", g.pits)
	}
}
