package main

import (
	"fmt"
	"testing"
)

func checkClassic(t *testing.T, id string) {
	t.Helper()
	for seats := 2; seats <= 6; seats++ {
		t.Run(fmt.Sprintf("%d人", seats), func(t *testing.T) {
			p := arcadePosition{Turn: 1, Status: "playing", Scores: make([]int, seats)}
			game := partyFactories[id](id, seats, &p)
			index := 0
			for step := 0; p.Status == "playing"; step++ {
				if step >= 6000 || p.Turn < 1 || p.Turn > seats {
					t.Fatalf("invalid or nonterminating turn %d at step %d", p.Turn, step)
				}
				view := game.snapshot(p.Turn).(classicView)
				if len(view.Choices) == 0 {
					t.Fatalf("no legal choice for seat %d: %+v", p.Turn, view)
				}
				if step == 0 {
					bad := len(view.Choices)
					if msg := game.act(&p, p.Turn, arcadeRequest{X: &bad}); msg == "" {
						t.Fatal("accepted out-of-range choice")
					}
					observer := partyNext(p.Turn, seats)
					if len(game.snapshot(observer).(classicView).Choices) != 0 || game.act(&p, observer, arcadeRequest{X: &index}) == "" {
						t.Fatal("off-turn seat could play")
					}
				}
				if msg := game.act(&p, p.Turn, arcadeRequest{X: &index}); msg != "" {
					t.Fatalf("advertised choice %q failed: %s", view.Choices[index], msg)
				}
			}
			if p.Status != "draw" && (p.Status != "won" || p.Winner < 1 || p.Winner > seats) {
				t.Fatalf("invalid result: %+v", p)
			}
			for side := 1; side <= seats; side++ {
				if len(game.snapshot(side).(classicView).Choices) > 0 {
					t.Fatal("finished table still offers choices")
				}
			}
		})
	}
}
