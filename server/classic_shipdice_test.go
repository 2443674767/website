package main

import "testing"

func TestClassicShipdiceAllSeats(t *testing.T) { checkClassic(t, "shipdice") }

func TestShipDiceRolesAreOrderedAndOnlyCargoScores(t *testing.T) {
	locked, left := shipDiceLock(0, []int{4, 5, 4, 3, 2})
	if locked != 0 || len(left) != 5 {
		t.Fatal(locked, left)
	}
	locked, left = shipDiceLock(0, []int{4, 2, 5, 6, 3})
	if locked != 3 || len(left) != 2 || left[0] != 2 || left[1] != 3 {
		t.Fatal(locked, left)
	}
	p := &arcadePosition{Status: "playing", Turn: 1, Scores: []int{0, 0}}
	g := &shipDiceGame{pos: p, round: 1, locked: 3, free: left, rolls: 1}
	i := 0
	if err := g.act(p, 1, arcadeRequest{X: &i}); err != "" || p.Turn != 2 || p.Scores[0] != 5 {
		t.Fatal(err, p)
	}
}
