package puzzles

import (
	"reflect"
	"testing"
)

func TestDifficultyChangesRulesAndPreservesLegacy(t *testing.T) {
	for _, id := range []string{"minesweeper", "hanoi", "maze", "lightsout"} {
		if !reflect.DeepEqual(NewAtDifficulty(id, 23, "").View(), Factories[id](23).View()) {
			t.Fatalf("legacy changed: %s", id)
		}
		for i, level := range []string{"easy", "normal", "hard"} {
			g := NewAtDifficulty(id, 9, level)
			v := g.View()
			if !reflect.DeepEqual(v, NewAtDifficulty(id, 9, level).View()) {
				t.Fatal("nondeterministic difficulty")
			}
			switch id {
			case "minesweeper":
				b := g.(*minesweeperGame)
				b.Move(27)
				count := 0
				for _, m := range b.mine {
					if m {
						count++
					}
				}
				if count != []int{6, 10, 15}[i] || b.adjacentMines(27) != 0 {
					t.Fatal("wrong mine rules")
				}
			case "hanoi":
				if len(v.Cells) != 3*[]int{3, 4, 5}[i] {
					t.Fatal("wrong disk count")
				}
			case "maze":
				if v.Cols != []int{7, 11, 15}[i] || len(v.Cells) != v.Cols*v.Cols {
					t.Fatal("wrong maze")
				}
			case "lightsout":
				if v.Cols != []int{3, 4, 5}[i] || len(v.Cells) != v.Cols*v.Cols {
					t.Fatal("wrong light board")
				}
			}
		}
	}
	if NewAtDifficulty("sudoku", 1, "hard") != nil || NewAtDifficulty("maze", 1, "super") != nil {
		t.Fatal("unsupported difficulty accepted")
	}
}
