package puzzles

import (
	"reflect"
	"testing"
)

func TestSudokuSeedAndImmutableClues(t *testing.T) {
	for _, seed := range []uint32{1, 25, 715} {
		g := newSudoku(seed).(*sudokuGame)
		if !reflect.DeepEqual(g.View(), newSudoku(seed).View()) {
			t.Fatal("seed replay differs")
		}
		if g.blanks < 38 || g.blanks > 46 {
			t.Fatalf("unexpected blank count %d", g.blanks)
		}
		if sudokuSolutions(g.board, 2) != 1 {
			t.Fatal("ambiguous clues")
		}
		for i, given := range g.given {
			if given {
				v := g.View()
				if g.Move(i) || !reflect.DeepEqual(v, g.View()) {
					t.Fatal("clue editable")
				}
				break
			}
		}
	}
}
func TestSudokuNumberPadEraseAndWin(t *testing.T) {
	g := newSudoku(12).(*sudokuGame)
	for i, given := range g.given {
		if given {
			continue
		}
		if g.selected != i && !g.Move(i) {
			t.Fatal("select")
		}
		if !g.Move(81 + int(g.answer[i])) {
			t.Fatal("correct digit rejected")
		}
		if g.edits == 1 {
			if !g.Move(81) || g.board[i] != 0 || !g.Move(81+int(g.answer[i])) {
				t.Fatal("cannot correct an entry")
			}
		}
	}
	v := g.View()
	if !v.Done || !v.Won || v.Score != 984 || g.Move(91) {
		t.Fatalf("terminal sudoku score %d", v.Score)
	}
}
func TestSudokuRevealAndRejectConflict(t *testing.T) {
	g := newSudoku(22).(*sudokuGame)
	for i, d := range g.board {
		if d > 0 && i/9 == g.selected/9 {
			v := g.View()
			if g.Move(81+int(d)) || !reflect.DeepEqual(v, g.View()) {
				t.Fatal("conflicting edit changed board")
			}
			break
		}
	}
	if !g.Move(91) || !g.View().Done || g.View().Won || g.View().Score != 0 || g.board != g.answer {
		t.Fatal("revealed answer must end unranked")
	}
}
