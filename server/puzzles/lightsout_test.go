package puzzles

import (
	"math/bits"
	"reflect"
	"testing"
)

func TestLightsOutSeedCrossAndSolution(t *testing.T) {
	for _, seed := range []uint32{0, 23, 99} {
		g := newLightsOut(seed).(*lightsGame)
		if !reflect.DeepEqual(g.View(), newLightsOut(seed).View()) {
			t.Fatal("seed changed")
		}
		before := g.lit
		if g.Move(-1) || g.Move(25) || g.lit != before {
			t.Fatal("out-of-grid press")
		}
		g.Move(0)
		if before^g.lit != uint32(1<<0|1<<1|1<<5) {
			t.Fatal("corner wrapped")
		}
		g.Move(0)
		mask := solveLights(before)
		if mask == 0 {
			t.Fatalf("seed %d is unsolvable", seed)
		}
		for i := 0; i < 25; i++ {
			if mask&(1<<i) != 0 && !g.done {
				g.Move(i)
			}
		}
		if !g.done || !g.won || g.View().Score != 600-8*(2+bits.OnesCount32(mask)) {
			t.Fatal("seeded puzzle not solved")
		}
	}
}
func TestLightsOutTurnLimit(t *testing.T) {
	g := &lightsGame{lit: 1 << 24, presses: 44, width: 5, limit: 45}
	g.Move(0)
	if !g.done || g.won || g.View().Score != 0 || g.Move(0) {
		t.Fatal("press limit did not end challenge")
	}
}

// Once the top row of presses is chosen, each lower press is forced by
// the light immediately above it. Enumerate the 32 possible first rows.
func solveLights(board uint32) uint32 {
	for first := uint32(0); first < 32; first++ {
		var presses [5]uint32
		var prev uint32
		for row := 0; row < 5; row++ {
			if row == 0 {
				presses[row] = first
			} else {
				presses[row] = prev
			}
			need := (board >> uint(row*5)) & 31
			cur := presses[row]
			prev = (need ^ cur ^ (cur << 1) ^ (cur >> 1)) & 31
			if row > 0 {
				prev ^= presses[row-1]
			}
		}
		if prev == 0 {
			var result uint32
			for row, p := range presses {
				result |= p << uint(row*5)
			}
			return result
		}
	}
	return 0
}
