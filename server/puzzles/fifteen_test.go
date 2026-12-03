package puzzles

import (
	"reflect"
	"testing"
)

func TestFifteenSeedSolvablePermutation(t *testing.T) {
	for seed := uint32(0); seed < 20; seed++ {
		g := newFifteen(seed).(*fifteenGame)
		if !reflect.DeepEqual(g.View(), newFifteen(seed).View()) {
			t.Fatal("seed replay differs")
		}
		counts := [16]int{}
		inversions := 0
		for i, a := range g.tiles {
			counts[a]++
			for _, b := range g.tiles[i+1:] {
				if b != 0 && a > b {
					inversions++
				}
			}
		}
		for _, count := range counts {
			if count != 1 {
				t.Fatal("missing or duplicated tile")
			}
		}
		if (inversions+4-g.blank/4)%2 != 1 || g.tiles == fifteenGoal {
			t.Fatal("starting puzzle invalid")
		}
		v := g.View()
		if g.Move(g.blank) || g.Move(99) || !reflect.DeepEqual(v, g.View()) {
			t.Fatal("illegal move changed board")
		}
	}
}
func TestFifteenLimitsAndWin(t *testing.T) {
	g := &fifteenGame{tiles: fifteenGoal, blank: 14}
	g.tiles[14], g.tiles[15] = 0, 15
	if g.Move(3) || !g.Move(15) || !g.View().Won || g.View().Score != 1995 || g.Move(14) {
		t.Fatal("last tile did not win")
	}
	g = &fifteenGame{tiles: fifteenGoal, blank: 15, moves: 299}
	g.Move(14)
	if !g.View().Done || g.View().Won || g.View().Score != 0 {
		t.Fatal("move limit")
	}
}
