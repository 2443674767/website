package puzzles

import (
	"reflect"
	"testing"
)

func TestNonogramCluesAndSeededSolve(t *testing.T) {
	if nonogramClue(0b11011) != "2 2" || nonogramClue(0) != "0" {
		t.Fatal("run clues")
	}
	for seed := uint32(0); seed < 64; seed++ {
		g := Factories["nonogram"](seed).(*nonogramGame)
		initial := g.View()
		if !reflect.DeepEqual(initial, Factories["nonogram"](seed).View()) || len(initial.Cells) != 36 {
			t.Fatal(seed, initial)
		}
		for _, bad := range []int{-1, 25, 200} {
			if g.Move(bad) || !reflect.DeepEqual(g.View(), initial) {
				t.Fatal("invalid action", bad)
			}
		}
		for i := 0; i < 25; i++ {
			if g.rows[i/5]&(1<<(i%5)) != 0 && !g.Move(i) {
				t.Fatal(seed, i)
			}
		}
		v := g.View()
		if !v.Won || !v.Done || v.Score != 500 || g.Move(0) {
			t.Fatal(seed, v)
		}
	}
}

func TestNonogramEachClueSetHasOneSolution(t *testing.T) {
	for seed := range nonogramPictures {
		g := Factories["nonogram"](uint32(seed)).(*nonogramGame)
		var rows [5]uint8
		var count func(int) int
		count = func(row int) int {
			if row == 5 {
				for x := 0; x < 5; x++ {
					var col uint8
					for y, mask := range rows {
						col |= ((mask >> x) & 1) << y
					}
					if nonogramClue(col) != nonogramClue(g.cols[x]) {
						return 0
					}
				}
				return 1
			}
			n := 0
			for mask := uint8(0); mask < 32; mask++ {
				if nonogramClue(mask) == nonogramClue(g.rows[row]) {
					rows[row] = mask
					n += count(row + 1)
				}
			}
			return n
		}
		if n := count(0); n != 1 {
			t.Fatalf("puzzle %d has %d solutions", seed, n)
		}
	}
}
