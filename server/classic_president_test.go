package main

import "testing"

func TestPresidentTable(t *testing.T) { checkClassic(t, "president") }
func TestPresidentSpecial(t *testing.T) {
	if presidentRank(1) != 12 || presidentRank(0) != 11 || presidentRank(2) != 0 {
		t.Fatal("rank order must be 3 through 2")
	}
}

func TestPresidentPassesRestoreLeader(t *testing.T) {
	p := arcadePosition{Turn: 2, Status: "playing", Scores: make([]int, 3)}
	g := &presidentTable{pos: &p, hands: [][]int{{2}, {3}, {4}}, last: presidentPlay{rank: 10, count: 2}, leader: 1}
	zero := 0
	for _, side := range []int{2, 3} {
		if msg := g.act(&p, side, arcadeRequest{X: &zero}); msg != "" {
			t.Fatal(msg)
		}
	}
	if p.Turn != 1 || g.last.count != 0 || g.passes != 0 {
		t.Fatal("passing should return the lead")
	}
}
