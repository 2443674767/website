package puzzles

import (
	"reflect"
	"testing"
)

func TestHanoiMovesAndOptimalSolutions(t *testing.T) {
	for seed := range uint32(6) {
		g := Factories["hanoi"](seed).(*hanoiGame)
		replay := Factories["hanoi"](seed)
		before := g.View()
		if g.Move(1) || !reflect.DeepEqual(before, g.View()) {
			t.Fatal("empty peg selected")
		}
		var solve func(int, int, int, int)
		solve = func(n, from, to, spare int) {
			if n == 0 {
				return
			}
			solve(n-1, from, spare, to)
			for _, action := range []int{from, to} {
				if !g.Move(action) || !replay.Move(action) {
					t.Fatal("transfer rejected")
				}
			}
			solve(n-1, spare, to, from)
		}
		solve(g.disks, 0, 2, 1)
		if v := g.View(); !v.Done || !v.Won || v.Score != 1000 || !reflect.DeepEqual(v, replay.View()) {
			t.Fatal("optimal win failed")
		}
	}
	g := Factories["hanoi"](0)
	for _, i := range []int{0, 2, 0} {
		g.Move(i)
	}
	before := g.View()
	if g.Move(2) || !reflect.DeepEqual(before, g.View()) {
		t.Fatal("placed larger disk on smaller disk")
	}
}
