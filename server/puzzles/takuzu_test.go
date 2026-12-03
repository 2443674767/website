package puzzles

import (
	"reflect"
	"testing"
)

func TestTakuzuRejectsFixedCellsAndHasUniqueCompletion(t *testing.T) {
	for seed := uint32(0); seed < uint32(len(takuzuPuzzles)*16); seed++ {
		g := Factories["takuzu"](seed).(*takuzuGame)
		initial := g.View()
		if !reflect.DeepEqual(initial, Factories["takuzu"](seed).View()) {
			t.Fatal("seed drift")
		}
		for i := range g.cells {
			if g.fixed[i] && g.Move(i) {
				t.Fatal("changed clue", i)
			}
		}
		if g.Move(-1) || g.Move(100) || !reflect.DeepEqual(initial, g.View()) {
			t.Fatal("invalid move changed puzzle", seed)
		}
		solutions := 0
		var answer [36]byte
		var solve func(int)
		solve = func(i int) {
			if i == 36 {
				solutions++
				answer = g.cells
				return
			}
			if g.fixed[i] {
				solve(i + 1)
				return
			}
			for _, v := range []byte{'0', '1'} {
				g.cells[i] = v
				if bad := takuzuErrors(g.cells); bad == [36]bool{} {
					solve(i + 1)
				}
			}
			g.cells[i] = '.'
		}
		solve(0)
		if solutions != 1 {
			t.Fatalf("seed %d has %d solutions", seed, solutions)
		}
		for i, v := range answer {
			if g.fixed[i] {
				continue
			}
			g.Move(36 + int(v-'0'))
			if !g.Move(i) {
				t.Fatal("solution rejected", seed, i)
			}
		}
		if v := g.View(); !v.Done || !v.Won || v.Score != 1000 || g.Move(38) {
			t.Fatal(seed, v)
		}
	}
}

func TestTakuzuMarksTriplesAndDuplicateLines(t *testing.T) {
	var board [36]byte
	for i := range board {
		board[i] = '.'
	}
	copy(board[:], "000...")
	e := takuzuErrors(board)
	if !e[0] || !e[1] || !e[2] {
		t.Fatal(e)
	}
	copy(board[:], "001101001101")
	e = takuzuErrors(board)
	for i := 0; i < 12; i++ {
		if !e[i] {
			t.Fatal("duplicate complete rows", e)
		}
	}
}
