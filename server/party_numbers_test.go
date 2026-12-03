package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func numberTestPosition(players int) *arcadePosition {
	return &arcadePosition{Status: "playing", Turn: 1, Scores: make([]int, players)}
}

func numberAction(choice string, x, y int) arcadeRequest {
	return arcadeRequest{Choice: choice, X: &x, Y: &y}
}

func TestNumberBombRangePrivacyAndRounds(t *testing.T) {
	for players := 2; players <= 6; players++ {
		p := numberTestPosition(players)
		b := newNumberParty("numberbomb", players, p).(*numberBomb)
		b.secret = 73
		for seat := 1; seat <= players; seat++ {
			raw, _ := json.Marshal(b.snapshot(seat))
			if strings.Contains(string(raw), "73") || strings.Contains(string(raw), "secret") {
				t.Fatalf("seat %d sees bomb: %s", seat, raw)
			}
		}
		if err := b.act(p, 1, numberAction("guess", 70, 0)); err != "" || b.view.Low != 71 || p.Turn != 2 {
			t.Fatalf("lower guess failed: %s %+v", err, b.view)
		}
		before := b.view
		if b.act(p, 2, numberAction("guess", 70, 0)) == "" || before != b.view || p.Turn != 2 {
			t.Fatal("out-of-range guess changed state")
		}
		if err := b.act(p, 2, numberAction("guess", 75, 0)); err != "" || b.view.High != 74 {
			t.Fatalf("upper guess failed: %s %+v", err, b.view)
		}
		for round := 1; round <= players; round++ {
			hit := p.Turn
			old := append([]int(nil), p.Scores...)
			bomb := b.secret
			if err := b.act(p, hit, numberAction("guess", bomb, 0)); err != "" || b.view.Revealed != bomb {
				t.Fatalf("round %d failed: %s %+v", round, err, b.view)
			}
			for i, score := range p.Scores {
				want := old[i]
				if i+1 != hit {
					want++
				}
				if score != want {
					t.Fatal("survivor score", p.Scores, old, hit)
				}
			}
			if round < players && (p.Turn != round+1 || b.view.Low != 1 || b.view.High != 100 || b.view.Round != round+1) {
				t.Fatal("next round", p, b.view)
			}
		}
		if players == 2 && (p.Status != "draw" || p.Winner != 0) {
			t.Fatal("the two seats each detonated once", p)
		}
		if players > 2 && (p.Status != "won" || p.Winner != 1) {
			t.Fatal("only seat 1 avoided every bomb", players, p)
		}
		if p.Turn != 0 {
			t.Fatal("game did not end", players, p)
		}
	}
}

func TestNimRotatesAndLastStoneWins(t *testing.T) {
	for players := 2; players <= 6; players++ {
		p := numberTestPosition(players)
		n := newNumberParty("nim", players, p).(*nimParty)
		before := n.view
		for _, bad := range []arcadeRequest{numberAction("take", 1, 4), numberAction("take", 4, 1), numberAction("take", 1, 0), {Choice: "take"}} {
			if n.act(p, 1, bad) == "" || before != n.view || p.Turn != 1 {
				t.Fatal("invalid take accepted", bad)
			}
		}
		seat := 1
		for heap, size := range []int{1, 3, 5, 7} {
			for left := size; left > 0; left-- {
				if p.Turn != seat {
					t.Fatal("wrong seat", p.Turn, seat)
				}
				if err := n.act(p, seat, numberAction("take", heap, 1)); err != "" {
					t.Fatal(err)
				}
				if heap == 3 && left == 1 {
					if p.Winner != seat || p.Scores[seat-1] != 1 || p.Status != "won" {
						t.Fatal("last stone winner", p)
					}
				}
				seat = seat%players + 1
			}
		}
	}
}
