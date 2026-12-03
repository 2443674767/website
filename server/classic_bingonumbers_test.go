package main

import "testing"

func TestClassicBingonumbersAllSeats(t *testing.T) { checkClassic(t, "bingonumbers") }

func TestBingoFreeSquareDiagonalAndSimultaneousWinners(t *testing.T) {
	var card bingoCard
	for i := range card {
		card[i] = i + 1
	}
	card[12] = 0
	p := &arcadePosition{Status: "playing", Turn: 1, Scores: []int{0, 0}}
	g := &bingoNumbersGame{pos: p, cards: []bingoCard{card, card}, bag: []int{25}}
	for _, n := range []int{0, 1, 7, 19} {
		g.called[n] = true
	}
	if bingoLine(card, &g.called) {
		t.Fatal("incomplete diagonal")
	}
	i := 0
	if err := g.act(p, 1, arcadeRequest{X: &i}); err != "" || p.Status != "draw" || p.Scores[0] != 1 || p.Scores[1] != 1 {
		t.Fatal(err, p)
	}
	for range 25 {
		card := newBingoCard()
		seen := map[int]bool{}
		for i, n := range card {
			if i == 12 && n == 0 {
				continue
			}
			if n < 1+(i%5)*15 || n > 15+(i%5)*15 || seen[n] {
				t.Fatalf("invalid card %v", card)
			}
			seen[n] = true
		}
	}
}
