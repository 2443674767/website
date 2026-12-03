package puzzles

import (
	"reflect"
	"testing"
)

func TestWaterPourKnownShortestPathAndRejectedMoves(t *testing.T) {
	g := Factories["waterpour"](0)
	initial := g.View()
	for _, id := range []int{-1, 2, 3, 4, 5, 6} {
		if g.Move(id) || !reflect.DeepEqual(g.View(), initial) {
			t.Fatal(id)
		}
	}
	// 5 L → 3 L, empty 3 L, move the remaining 2 L, fill 5 L, top up 3 L.
	for _, id := range []int{1, 5, 2, 5, 1, 5} {
		if !g.Move(id) {
			t.Fatal(id, g.View())
		}
	}
	if v := g.View(); !v.Done || !v.Won || v.Score != 1000 || g.Move(0) {
		t.Fatal(v)
	}
}

func TestWaterPourEveryLevelHasAdvertisedOptimum(t *testing.T) {
	for i := 0; i < len(waterLevels)*2; i++ {
		g := Factories["waterpour"](uint32(i)).(*waterGame)
		type node struct {
			g     waterGame
			depth int
		}
		q := []node{{*g, 0}}
		seen := map[[2]int]bool{g.water: true}
		found := false
		for len(q) > 0 && !found {
			cur := q[0]
			q = q[1:]
			for _, action := range cur.g.View().Actions {
				next := cur.g
				if !next.Move(action.ID) {
					t.Fatal("advertised unavailable action")
				}
				if next.done {
					if cur.depth+1 != g.level.optimum || next.View().Score != 1000 {
						t.Fatal(i, cur.depth, g.level)
					}
					found = true
					break
				}
				if !seen[next.water] {
					seen[next.water] = true
					q = append(q, node{next, cur.depth + 1})
				}
			}
		}
		if !found {
			t.Fatal("unsolvable level", i)
		}
	}
}
