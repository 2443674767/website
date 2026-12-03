package main

import "testing"

func TestHalmaClassic(t *testing.T) { checkClassic(t, "halma") }

func TestHalmaMechanics(t *testing.T) {
	g := &halmaGame{}
	g.board[0], g.board[1], g.board[3] = 1, 2, 2
	var jumped bool
	for _, m := range g.moves(1) {
		if m == [2]int{0, 4} {
			jumped = true
		}
		if m[1] == 1 || m[1] == 3 {
			t.Fatal("occupied landing")
		}
	}
	if !jumped {
		t.Fatal("two-hop route missing")
	}
}
