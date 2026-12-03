package main

import "testing"

func TestClassicFarkleAllSeats(t *testing.T) { checkClassic(t, "farkle") }

func TestFarkleScoreOnlyValidSelections(t *testing.T) {
	for faces, want := range map[[7]int]int{{0, 3}: 1000, {0, 0, 0, 0, 4}: 800, {0, 1, 1}: 0, {0, 2, 0, 0, 0, 2}: 300} {
		if got := farklePoints(faces); got != want {
			t.Fatalf("%v got %d want %d", faces, got, want)
		}
	}
	if got := farkleKeeps([]int{2, 2, 3, 3, 4, 6}); len(got) != 0 {
		t.Fatal(got)
	}
	p := &arcadePosition{Turn: 1, Status: "playing", Scores: []int{0, 0}}
	g := &farkleGame{pos: p, round: 1, left: 2, keeps: []farkleKeep{{2, 150, "留 1 和 5"}}}
	i := 0
	if err := g.act(p, 1, arcadeRequest{X: &i}); err != "" || g.left != 6 || g.pot != 150 {
		t.Fatal(err, g)
	}
	if err := g.act(p, 1, arcadeRequest{X: &i}); err != "" || p.Scores[0] != 150 || p.Turn != 2 {
		t.Fatal(err, p)
	}
}
