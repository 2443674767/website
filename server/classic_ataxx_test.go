package main

import "testing"

func TestAtaxxClassic(t *testing.T) { checkClassic(t, "ataxx") }

func TestAtaxxMechanics(t *testing.T) {
	p := boardPosition(2)
	g := &ataxxGame{pos: p, selected: -1}
	g.cells[0], g.cells[2], g.cells[35] = 1, 2, 2
	if msg := g.act(p, 1, arcadeRequest{X: new(int)}); msg != "" {
		t.Fatal(msg)
	}
	if msg := g.act(p, 1, arcadeRequest{X: new(int)}); msg != "" {
		t.Fatal(msg)
	}
	if g.cells[0] != 1 || g.cells[1] != 1 || g.cells[2] != 1 || p.Scores[0] != 3 {
		t.Fatalf("clone or conversion failed: %v", g.cells)
	}
}
