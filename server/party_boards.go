package main

import (
	"math/rand/v2"
	"time"
)

func newBoardParty(game string, _ int, _ *arcadePosition) partyModule {
	switch game {
	case "boxes":
		return &boxBoard{}
	case "pairs":
		b := &pairBoard{first: -1}
		for i := range b.deck {
			b.deck[i] = i/2 + 1
		}
		rand.Shuffle(len(b.deck), func(i, j int) {
			b.deck[i], b.deck[j] = b.deck[j], b.deck[i]
		})
		return b
	case "ladders":
		return &ladderBoard{Jumps: [37]int{3: 12, 8: 17, 15: 26, 23: 32, 14: 6, 21: 11, 29: 18, 34: 24}}
	}
	return nil
}

// Rows and columns alternate between dots, selectable edges and box interiors.
type boxBoard struct {
	Cells [81]int `json:"cells"`
}

func (b *boxBoard) snapshot(_ int) any { return *b }

func (b *boxBoard) act(pos *arcadePosition, side int, req arcadeRequest) string {
	if req.X == nil || req.Y == nil {
		return "请选择一条虚线"
	}
	x, y := *req.X, *req.Y
	if x < 0 || x > 8 || y < 0 || y > 8 || (x+y)%2 != 1 {
		return "请选择两点之间的一条边"
	}
	i := y*9 + x
	if b.Cells[i] != 0 {
		return "这条边已经画过了"
	}
	b.Cells[i] = side
	captured := 0
	for row := 1; row < 9; row += 2 {
		for col := 1; col < 9; col += 2 {
			cell := row*9 + col
			if b.Cells[cell] == 0 && b.Cells[cell-1] > 0 && b.Cells[cell+1] > 0 && b.Cells[cell-9] > 0 && b.Cells[cell+9] > 0 {
				b.Cells[cell] = side
				captured++
			}
		}
	}
	if captured == 0 {
		pos.Turn = partyNext(side, len(pos.Scores))
		return ""
	}
	pos.Scores[side-1] += captured
	total := 0
	for _, score := range pos.Scores {
		total += score
	}
	if total == 16 {
		partyFinishScores(pos)
	}
	return ""
}

type pairBoard struct {
	deck      [20]int
	owners    [20]int
	first     int
	miss      [2]int
	showUntil time.Time
}

type pairView struct {
	Faces       [20]int `json:"faces"`
	Owners      [20]int `json:"owners"`
	ShowingMiss bool    `json:"showingMiss"`
}

func (b *pairBoard) snapshot(_ int) any {
	v := pairView{Owners: b.owners, ShowingMiss: time.Now().Before(b.showUntil)}
	for i, owner := range b.owners {
		if owner > 0 || i == b.first || (v.ShowingMiss && (i == b.miss[0] || i == b.miss[1])) {
			v.Faces[i] = b.deck[i]
		}
	}
	return v
}

func (b *pairBoard) act(pos *arcadePosition, side int, req arcadeRequest) string {
	if time.Now().Before(b.showUntil) {
		return "请等这两张牌盖回去"
	}
	if req.X == nil || req.Y == nil || *req.X < 0 || *req.X >= 5 || *req.Y < 0 || *req.Y >= 4 {
		return "请选择牌桌上的一张牌"
	}
	index := *req.Y*5 + *req.X
	if b.owners[index] != 0 || index == b.first {
		return "请选择另一张未翻开的牌"
	}
	if b.first < 0 {
		b.first = index
		return ""
	}
	first := b.first
	b.first = -1
	if b.deck[first] != b.deck[index] {
		b.miss = [2]int{first, index}
		// The room polls for changes, so the next player must leave this
		// reveal visible long enough for the other seats to observe it.
		b.showUntil = time.Now().Add(3 * time.Second)
		pos.Turn = partyNext(side, len(pos.Scores))
		return ""
	}
	b.owners[first], b.owners[index] = side, side
	pos.Scores[side-1]++
	for _, owner := range b.owners {
		if owner == 0 {
			return ""
		}
	}
	partyFinishScores(pos)
	return ""
}

type ladderBoard struct {
	Jumps    [37]int `json:"jumps"`
	LastSide int     `json:"lastSide"`
	From     int     `json:"from"`
	Landing  int     `json:"landing"`
	End      int     `json:"end"`
}

func (b *ladderBoard) snapshot(_ int) any { return *b }

func (b *ladderBoard) act(pos *arcadePosition, side int, req arcadeRequest) string {
	if req.Choice != "roll" {
		return "请掷骰子前进"
	}
	b.advance(pos, side, rand.IntN(6)+1)
	return ""
}

func (b *ladderBoard) advance(pos *arcadePosition, side, die int) {
	b.LastSide, b.From, pos.Die = side, pos.Scores[side-1], die
	b.Landing = min(36, b.From+die)
	b.End = b.Landing
	if next := b.Jumps[b.Landing]; next != 0 {
		b.End = next
	}
	pos.Scores[side-1] = b.End
	if b.End == 36 {
		pos.finish(side)
	} else {
		pos.Turn = partyNext(side, len(pos.Scores))
	}
}
