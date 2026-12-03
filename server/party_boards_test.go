package main

import (
	"reflect"
	"testing"
)

func boardPosition(players int) *arcadePosition {
	return &arcadePosition{Turn: 1, Status: "playing", Scores: make([]int, players)}
}

func boardPoint(x, y int) arcadeRequest {
	return arcadeRequest{X: &x, Y: &y}
}

func boardAction(t *testing.T, pos *arcadePosition, game partyModule, req arcadeRequest) {
	t.Helper()
	if msg := game.act(pos, pos.Turn, req); msg != "" {
		t.Fatalf("rejected %v: %s", req, msg)
	}
}

func TestBoxesRoundsAndDoubleCapture(t *testing.T) {
	for n := 2; n <= 6; n++ {
		p := boardPosition(n)
		game := newBoardParty("boxes", n, p)
		// Outline two adjacent boxes, then add their common wall.
		for i, edge := range [][2]int{{1, 0}, {3, 0}, {1, 2}, {3, 2}, {0, 1}, {4, 1}} {
			boardAction(t, p, game, boardPoint(edge[0], edge[1]))
			if p.Turn != (i+1)%n+1 {
				t.Fatalf("%d players, edge %d: turn %d", n, i, p.Turn)
			}
		}
		side := p.Turn
		boardAction(t, p, game, boardPoint(2, 1))
		if p.Turn != side || p.Scores[side-1] != 2 {
			t.Fatalf("double capture: %+v", p)
		}
		before := game.snapshot(side)
		for _, req := range []arcadeRequest{boardPoint(2, 1), boardPoint(0, 0), boardPoint(1, 1), boardPoint(-1, 0), {}} {
			if game.act(p, side, req) == "" || !reflect.DeepEqual(before, game.snapshot(side)) {
				t.Fatalf("accepted an invalid edge: %+v", req)
			}
		}
		// Fill every remaining legal edge, then count independently from ownership.
		for y := 0; y < 9; y++ {
			for x := 0; x < 9; x++ {
				if (x+y)%2 == 1 && game.snapshot(1).(boxBoard).Cells[y*9+x] == 0 {
					boardAction(t, p, game, boardPoint(x, y))
				}
			}
		}
		totals := make([]int, n)
		for y := 1; y < 9; y += 2 {
			for x := 1; x < 9; x += 2 {
				owner := game.snapshot(1).(boxBoard).Cells[y*9+x]
				if owner < 1 || owner > n {
					t.Fatal("unclaimed box")
				}
				totals[owner-1]++
			}
		}
		if !reflect.DeepEqual(totals, p.Scores) || p.Turn != 0 || (p.Status != "won" && p.Status != "draw") {
			t.Fatalf("boxes completion: %+v, owners %v", p, totals)
		}
	}
}
