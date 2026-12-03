package puzzles

import (
	"math/bits"
	"reflect"
	"testing"
)

func TestPegSolitaireSeededBoardsReachCenter(t *testing.T) {
	for seed := range uint32(32) {
		g := Factories["pegsolitaire"](seed).(*pegGame)
		other := Factories["pegsolitaire"](seed)
		before := g.View()
		if g.Move(87) || !reflect.DeepEqual(g.View(), before) {
			t.Fatal("invalid square changed state")
		}
		if bits.OnesCount64(g.board) < 6 {
			t.Fatal("opening too small")
		}
		failed := map[uint64]bool{}
		var answer []pegJump
		var solve func(uint64) bool
		solve = func(b uint64) bool {
			if b == uint64(1)<<24 {
				return true
			}
			if failed[b] {
				return false
			}
			for _, j := range pegLines {
				if !j.canJump(b) {
					continue
				}
				answer = append(answer, j)
				if solve(b ^ j.mask()) {
					return true
				}
				answer = answer[:len(answer)-1]
			}
			failed[b] = true
			return false
		}
		if !solve(g.board) {
			t.Fatalf("unsolvable seed %d", seed)
		}
		for _, j := range answer {
			for _, act := range []int{j.from, j.to} {
				if !g.Move(act) || !other.Move(act) {
					t.Fatal("solution rejected")
				}
			}
		}
		v := g.View()
		if !v.Won || !v.Done || v.Score != 1000 || !reflect.DeepEqual(v, other.View()) {
			t.Fatal("endgame/replay mismatch")
		}
	}
}
