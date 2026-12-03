package main

import (
	"fmt"
	"math/rand/v2"
)

func init() { partyFactories["mines"] = newMineGame }

type mineGame struct {
	pos         *arcadePosition
	mines, open [36]bool
	started     bool
	safe        int
	last        string
}

func newMineGame(_ string, _ int, p *arcadePosition) partyModule { return &mineGame{pos: p} }
func mineCoord(i int) string                                     { return fmt.Sprintf("%c%d", 'A'+i%6, i/6+1) }
func mineAround(i int) []int {
	var around []int
	x, y := i%6, i/6
	for row := max(0, y-1); row <= min(5, y+1); row++ {
		for col := max(0, x-1); col <= min(5, x+1); col++ {
			idx := row*6 + col
			if idx != i {
				around = append(around, idx)
			}
		}
	}
	return around
}
func (g *mineGame) clue(i int) int {
	n := 0
	for _, adj := range mineAround(i) {
		if g.mines[adj] {
			n++
		}
	}
	return n
}
func (g *mineGame) snapshot(side int) any {
	v := classicView{Grid: 6, Text: g.last}
	for i, isOpen := range g.open {
		label := "□"
		switch {
		case g.mines[i] && (isOpen || g.pos.Status != "playing"):
			label = "雷"
		case isOpen:
			label = fmt.Sprint(g.clue(i))
		}
		v.Board = append(v.Board, mineCoord(i)+" "+label)
		if g.pos.Status == "playing" && side == g.pos.Turn && !isOpen {
			v.Cells = append(v.Cells, i)
			v.Choices = append(v.Choices, "探索 "+mineCoord(i))
		}
	}
	return v
}
func (g *mineGame) act(p *arcadePosition, side int, req arcadeRequest) string {
	var opts []int
	for i, b := range g.open {
		if !b {
			opts = append(opts, i)
		}
	}
	k, ok := classicIndex(p, side, req, len(opts))
	if !ok {
		return "请选择尚未探索的方格"
	}
	start := opts[k]
	if !g.started {
		others := rand.Perm(35)
		for _, i := range others[:6] {
			if i >= start {
				i++
			}
			g.mines[i] = true
		}
		g.started = true
	}
	g.open[start] = true
	if g.mines[start] {
		p.Scores[side-1] -= 3
		g.last = fmt.Sprintf("玩家 %d 在 %s 触雷，扣 3 分。", side, mineCoord(start))
	} else {
		q := []int{start}
		for j := 0; j < len(q); j++ {
			if g.clue(q[j]) > 0 {
				continue
			}
			for _, adj := range mineAround(q[j]) {
				if !g.open[adj] && !g.mines[adj] {
					g.open[adj] = true
					q = append(q, adj)
				}
			}
		}
		g.safe += len(q)
		p.Scores[side-1] += len(q)
		g.last = fmt.Sprintf("玩家 %d 从 %s 揭开 %d 个安全格。", side, mineCoord(start), len(q))
	}
	if g.safe == 30 {
		partyFinishScores(p)
	} else {
		p.Turn = partyNext(side, len(p.Scores))
	}
	return ""
}
