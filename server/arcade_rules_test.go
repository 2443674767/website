package main

import (
	"slices"
	"testing"
)

func playingArcadePosition(game string) arcadePosition {
	p := newArcadePosition(game)
	p.Status = "playing"
	return p
}

func TestArcadeConnect4GravityAndWin(t *testing.T) {
	for name, columns := range map[string][]int{
		"vertical":   {0, 1, 0, 1, 0, 1, 0},
		"horizontal": {0, 0, 1, 1, 2, 2, 3},
		"ascending":  {0, 1, 1, 2, 4, 2, 2, 3, 4, 3, 5, 3, 3},
		"descending": {6, 5, 5, 4, 2, 4, 4, 3, 2, 3, 1, 3, 3},
	} {
		t.Run(name, func(t *testing.T) {
			p := playingArcadePosition("connect4")
			for i, x := range columns {
				if code, msg := p.move("connect4", 2, &x, nil, ""); code != 200 {
					t.Fatalf("move %d: %d %s", i, code, msg)
				}
				if i == 0 && p.Board[35+x] != 1 {
					t.Fatal("first disc did not land on bottom row")
				}
			}
			if p.Status != "won" || p.Winner != 1 {
				t.Fatalf("final state %+v", p)
			}
		})
	}
}

func TestArcadeConnect4RejectsFullColumnAndDraws(t *testing.T) {
	p := playingArcadePosition("connect4")
	x := 0
	for i := 0; i < 6; i++ {
		if code, msg := p.move("connect4", 2, &x, nil, ""); code != 200 {
			t.Fatal(msg)
		}
	}
	before := slices.Clone(p.Board)
	if code, _ := p.move("connect4", 2, &x, nil, ""); code != 409 || p.Turn != 1 || !slices.Equal(p.Board, before) {
		t.Fatalf("full column %+v", p)
	}
	for i := range p.Board {
		p.Board[i] = 1 + (i%7/2+i/7)%2
	}
	p.Board[0] = 0
	if code, msg := p.move("connect4", 2, &x, nil, ""); code != 200 || p.Status != "draw" || p.Winner != 0 {
		t.Fatalf("draw %+v %s", p, msg)
	}
}

func TestArcadeReversiOpening(t *testing.T) {
	p := playingArcadePosition("reversi")
	if !slices.Equal(p.Legal, []int{19, 26, 37, 44}) || !slices.Equal(p.Scores, []int{2, 2}) {
		t.Fatalf("opening %+v", p)
	}
	x, y := 0, 0
	if code, _ := p.move("reversi", 2, &x, &y, ""); code != 409 || p.Turn != 1 {
		t.Fatal("accepted unbracketed move")
	}
	x, y = 3, 2
	if code, msg := p.move("reversi", 2, &x, &y, ""); code != 200 || p.Board[27] != 1 || p.Turn != 2 || !slices.Equal(p.Scores, []int{4, 1}) || !slices.Equal(p.Legal, []int{18, 20, 34}) {
		t.Fatalf("after opening %+v %s", p, msg)
	}
}

func TestArcadeReversiPassAndFinish(t *testing.T) {
	p := playingArcadePosition("reversi")
	clear(p.Board)
	copy(p.Board, []int{1, 2, 0, 1, 2, 0})
	x, y := 2, 0
	if code, msg := p.move("reversi", 2, &x, &y, ""); code != 200 || p.Turn != 1 || !slices.Equal(p.Legal, []int{5}) {
		t.Fatalf("forced pass %+v %s", p, msg)
	}
	x = 5
	if code, msg := p.move("reversi", 2, &x, &y, ""); code != 200 || p.Status != "won" || p.Winner != 1 || len(p.Legal) != 0 || !slices.Equal(p.Scores, []int{6, 0}) {
		t.Fatalf("win %+v %s", p, msg)
	}

	p = playingArcadePosition("reversi")
	clear(p.Board)
	copy(p.Board, []int{1, 2, 0, 0, 2, 2, 2})
	x = 2
	if code, msg := p.move("reversi", 2, &x, &y, ""); code != 200 || p.Status != "draw" || p.Winner != 0 || !slices.Equal(p.Scores, []int{3, 3}) {
		t.Fatalf("draw %+v %s", p, msg)
	}
}

func TestArcadeDiceBankBustAndWin(t *testing.T) {
	p := playingArcadePosition("dice")
	p.Scores = make([]int, 4)
	if code, _ := p.move("dice", 4, nil, nil, "bank"); code != 409 || p.Turn != 1 {
		t.Fatal("banked zero pot")
	}
	p.applyRoll(4, 4)
	p.applyRoll(6, 4)
	if p.Pot != 10 || p.Die != 6 || p.Turn != 1 || p.Scores[0] != 0 {
		t.Fatalf("rolls %+v", p)
	}
	if code, msg := p.move("dice", 4, nil, nil, "bank"); code != 200 || p.Turn != 2 || p.Scores[0] != 10 || p.Pot != 0 {
		t.Fatalf("bank %+v %s", p, msg)
	}
	p.Turn = 4
	p.applyRoll(5, 4)
	p.applyRoll(1, 4)
	if p.Turn != 1 || p.Pot != 0 || p.Die != 1 || p.Scores[3] != 0 {
		t.Fatalf("bust %+v", p)
	}
	p.Scores[0] = 27
	p.applyRoll(4, 4)
	if p.Status != "playing" {
		t.Fatal("unbanked points won")
	}
	if code, msg := p.move("dice", 4, nil, nil, "bank"); code != 200 || p.Winner != 1 || p.Status != "won" || p.Scores[0] != 31 {
		t.Fatalf("win %+v %s", p, msg)
	}
}
