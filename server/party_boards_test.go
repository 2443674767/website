package main

import (
	"reflect"
	"testing"
	"time"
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

func TestPairsPrivateFacesAndMissWindow(t *testing.T) {
	for n := 2; n <= 6; n++ {
		p := boardPosition(n)
		g := newBoardParty("pairs", n, p).(*pairBoard)
		indices := make(map[int][]int)
		for i, face := range g.deck {
			indices[face] = append(indices[face], i)
		}
		if len(indices) != 10 {
			t.Fatalf("invalid deck: %v", indices)
		}
		for face, pair := range indices {
			if face < 1 || face > 10 || len(pair) != 2 {
				t.Fatalf("invalid pair: %v", indices)
			}
		}
		first, different := indices[1][0], indices[2][0]
		pick := func(index int) arcadeRequest { return boardPoint(index%5, index/5) }
		for i := 0; i < n; i++ {
			side := p.Turn
			boardAction(t, p, g, pick(first))
			view := g.snapshot(n).(pairView)
			for k, face := range view.Faces {
				if (k == first && face != 1) || (k != first && face != 0) {
					t.Fatalf("leaked or missing face %v", view.Faces)
				}
			}
			if g.act(p, side, pick(first)) == "" || p.Turn != side {
				t.Fatal("duplicated card")
			}
			boardAction(t, p, g, pick(different))
			view = g.snapshot(n).(pairView)
			if p.Turn != (i+1)%n+1 || !view.ShowingMiss || view.Faces[first] != 1 || view.Faces[different] != 2 {
				t.Fatalf("mismatch not visible to next player: %+v", view)
			}
			if g.act(p, p.Turn, pick(indices[3][0])) == "" {
				t.Fatal("move erased the mismatch before others could see it")
			}
			g.showUntil = time.Now().Add(-time.Second)
		}
		for face := 1; face <= 10; face++ {
			indicesForFace := indices[face]
			boardAction(t, p, g, pick(indicesForFace[0]))
			boardAction(t, p, g, pick(indicesForFace[1]))
			if p.Scores[0] != face {
				t.Fatalf("missing pair score: %v", p.Scores)
			}
			if face != 10 && (p.Turn != 1 || g.act(p, 1, pick(indicesForFace[0])) == "") {
				t.Fatal("matched cards or retained turn invalid")
			}
		}
		if p.Winner != 1 || p.Status != "won" {
			t.Fatalf("pairs completion: %+v", p)
		}
	}
}

func TestLadderRotationJumpsAndFinish(t *testing.T) {
	for n := 2; n <= 6; n++ {
		p := boardPosition(n)
		g := newBoardParty("ladders", n, p).(*ladderBoard)
		if g.act(p, 1, arcadeRequest{Choice: "bank"}) == "" || p.Die != 0 {
			t.Fatal("invalid roll action")
		}
		for i := 1; i <= n; i++ {
			boardAction(t, p, g, arcadeRequest{Choice: "roll"})
			if p.Die < 1 || p.Die > 6 || p.Scores[i-1] < 1 || p.Turn != i%n+1 {
				t.Fatalf("rotation: %+v", p)
			}
		}
		p.Scores[0] = 2
		g.advance(p, 1, 1)
		if p.Scores[0] != 12 {
			t.Fatalf("missed ladder: %v", p.Scores)
		}
		p.Scores[1] = 13
		g.advance(p, 2, 1)
		if p.Scores[1] != 6 {
			t.Fatalf("missed snake: %v", p.Scores)
		}
		side := p.Turn
		p.Scores[side-1] = 35
		g.advance(p, side, 6)
		if p.Winner != side || p.Status != "won" || p.Scores[side-1] != 36 {
			t.Fatalf("finish: %+v", p)
		}
	}
}
