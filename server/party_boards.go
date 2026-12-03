package main

import ()

func newBoardParty(game string, _ int, _ *arcadePosition) partyModule {
	switch game {
	case "boxes":
		return &boxBoard{}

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
