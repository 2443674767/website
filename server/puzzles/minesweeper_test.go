package puzzles

import (
	"reflect"
	"testing"
)

func TestMinesweeperFirstSafeFloodAndFlags(t *testing.T) {
	for _, first := range []int{0, 7, 27, 63} {
		g := newMinesweeper(145).(*minesweeperGame)
		if !g.Move(64) || !g.Move(22) || !g.Move(64) {
			t.Fatal("flag mode")
		}
		before := g.View()
		if g.Move(22) || g.Move(99) || !reflect.DeepEqual(g.View(), before) {
			t.Fatal("opened a flagged cell or changed state on rejection")
		}
		if !g.Move(first) || g.adjacentMines(first) != 0 || g.cleared <= 1 || !g.flag[22] {
			t.Fatal("unsafe first reveal or failed flood fill")
		}
		other := newMinesweeper(145).(*minesweeperGame)
		other.Move(first)
		if g.mine != other.mine {
			t.Fatal("flags changed seeded layout")
		}
		count := 0
		for _, v := range g.mine {
			if v {
				count++
			}
		}
		if count != 10 {
			t.Fatal("wrong mine count")
		}
	}
}
func TestMinesweeperWinsAndLosses(t *testing.T) {
	for _, win := range []bool{false, true} {
		g := newMinesweeper(77).(*minesweeperGame)
		g.Move(25)
		for i, isMine := range g.mine {
			if !g.done && !g.open[i] && isMine != win {
				if !g.Move(i) {
					t.Fatal("valid square rejected")
				}
			}
		}
		v := g.View()
		if !v.Done || v.Won != win || (v.Score > 0) != win || g.Move(64) {
			t.Fatalf("wrong terminal state: %+v", v)
		}
	}
}
