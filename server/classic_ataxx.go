package main

import "fmt"

func init() { partyFactories["ataxx"] = newAtaxxGame }

type ataxxGame struct {
	pos             *arcadePosition
	cells           [36]int
	selected, turns int
	last            string
}

func newAtaxxGame(_ string, n int, p *arcadePosition) partyModule {
	g := &ataxxGame{pos: p, selected: -1}
	edges := [6]int{0, 3, 11, 35, 32, 24}
	for seat := 0; seat < n; seat++ {
		g.cells[edges[seat*6/n]] = seat + 1
		p.Scores[seat] = 1
	}
	return g
}
func ataxxCoord(i int) string { return fmt.Sprintf("%c%d", 'A'+i%6, i/6+1) }
func ataxxDistance(a, b int) int {
	dx, dy := a%6-b%6, a/6-b/6
	return max(dx, -dx, dy, -dy)
}
func (g *ataxxGame) destinations(start int) []int {
	var choices []int
	for i, piece := range g.cells {
		if piece == 0 && ataxxDistance(start, i) <= 2 {
			choices = append(choices, i)
		}
	}
	return choices
}
func (g *ataxxGame) sources(side int) []int {
	var choices []int
	for i, owner := range g.cells {
		if owner == side && len(g.destinations(i)) > 0 {
			choices = append(choices, i)
		}
	}
	return choices
}
func (g *ataxxGame) snapshot(side int) any {
	v := classicView{Grid: 6, Text: g.last}
	for i, owner := range g.cells {
		s := ataxxCoord(i)
		if owner > 0 {
			s += fmt.Sprintf(" P%d", owner)
		} else {
			s += " ·"
		}
		if i == g.selected {
			s += " ◉"
		}
		v.Board = append(v.Board, s)
	}
	if g.pos.Turn == side && g.pos.Status == "playing" {
		if g.selected < 0 {
			v.Text += " 请选择一枚棋子。"
			for _, i := range g.sources(side) {
				v.Cells = append(v.Cells, i)
				v.Choices = append(v.Choices, "选择 "+ataxxCoord(i))
			}
		} else {
			v.Text += " 为 " + ataxxCoord(g.selected) + " 选择落点。"
			for _, to := range g.destinations(g.selected) {
				kind := "复制"
				if ataxxDistance(g.selected, to) == 2 {
					kind = "跳到"
				}
				v.Cells = append(v.Cells, to)
				v.Choices = append(v.Choices, kind+" "+ataxxCoord(to))
			}
			v.Cells = append(v.Cells, g.selected)
			v.Choices = append(v.Choices, "重选棋子")
		}
	}
	return v
}
func (g *ataxxGame) act(p *arcadePosition, side int, req arcadeRequest) string {
	if g.selected < 0 {
		opts := g.sources(side)
		k, ok := classicIndex(p, side, req, len(opts))
		if !ok {
			return "请选择可以行动的己方棋子"
		}
		g.selected = opts[k]
		return ""
	}
	opts := g.destinations(g.selected)
	k, ok := classicIndex(p, side, req, len(opts)+1)
	if !ok {
		return "请选择落点"
	}
	if k == len(opts) {
		g.selected = -1
		return ""
	}
	to := opts[k]
	if ataxxDistance(to, g.selected) == 2 {
		g.cells[g.selected] = 0
	}
	g.cells[to] = side
	converted := 0
	for i, owner := range g.cells {
		if owner != 0 && owner != side && ataxxDistance(to, i) == 1 {
			g.cells[i] = side
			converted++
		}
	}
	g.last = fmt.Sprintf("P%d 从 %s 落至 %s，同化 %d 枚。", side, ataxxCoord(g.selected), ataxxCoord(to), converted)
	g.selected = -1
	g.turns++
	clear(p.Scores)
	for _, owner := range g.cells {
		if owner > 0 {
			p.Scores[owner-1]++
		}
	}
	alive := 0
	for _, pieces := range p.Scores {
		if pieces > 0 {
			alive++
		}
	}
	if alive == 1 || g.turns >= 20*len(p.Scores) {
		partyFinishScores(p)
		return ""
	}
	next := side
	for range p.Scores {
		next = partyNext(next, len(p.Scores))
		if len(g.sources(next)) > 0 {
			p.Turn = next
			return ""
		}
	}
	partyFinishScores(p)
	return ""
}
