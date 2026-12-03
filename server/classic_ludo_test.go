package main

import "testing"

func TestLudoClassic(t *testing.T) { checkClassic(t, "ludo") }

func TestLudoMechanics(t *testing.T) {
	g := &ludoGame{pawns: [][2]int{{0, -1}, {-1, 13}}, die: 1}
	p := boardPosition(2)
	if err := g.act(p, 1, arcadeRequest{X: new(int)}); err != "" {
		t.Fatal(err)
	}
	if g.pawns[1][1] != -1 || g.pawns[0][0] != 1 {
		t.Fatalf("capture: %v", g.pawns)
	}
}
