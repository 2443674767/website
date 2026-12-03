package main

import "fmt"

func init() { partyFactories["mancala"] = newSowingGame }

type sowingGame struct {
	pos   *arcadePosition
	pits  []int
	turns int
	last  string
}

func newSowingGame(_ string, n int, p *arcadePosition) partyModule {
	g := &sowingGame{pos: p, pits: make([]int, n*4)}
	for i := range g.pits {
		if i%4 != 3 {
			g.pits[i] = 3
		}
	}
	return g
}
func (g *sowingGame) sources(side int) []int {
	var ids []int
	for i := (side - 1) * 4; i < (side-1)*4+3; i++ {
		if g.pits[i] > 0 {
			ids = append(ids, i)
		}
	}
	return ids
}
func sowPit(i int) string {
	if i%4 == 3 {
		return fmt.Sprintf("P%d 仓", i/4+1)
	}
	return fmt.Sprintf("P%d %c", i/4+1, 'A'+i%4)
}
func (g *sowingGame) snapshot(side int) any {
	v := classicView{Grid: 4, Text: g.last}
	for i, seeds := range g.pits {
		v.Board = append(v.Board, fmt.Sprintf("%s · %d", sowPit(i), seeds))
	}
	if g.pos.Turn == side && g.pos.Status == "playing" {
		for _, i := range g.sources(side) {
			v.Cells = append(v.Cells, i)
			v.Choices = append(v.Choices, fmt.Sprintf("播 %c 坑（%d 粒）", 'A'+i%4, g.pits[i]))
		}
	}
	return v
}
func (g *sowingGame) act(p *arcadePosition, side int, req arcadeRequest) string {
	if side < 1 || side > len(p.Scores) {
		return "座位无效"
	}
	opts := g.sources(side)
	k, ok := classicIndex(p, side, req, len(opts))
	if !ok {
		return "请选择自己有种子的坑"
	}
	i := opts[k]
	n := g.pits[i]
	g.pits[i] = 0
	store := (side-1)*4 + 3
	for n > 0 {
		i = (i + 1) % len(g.pits)
		if i%4 == 3 && i != store {
			continue
		}
		g.pits[i]++
		n--
	}
	g.last = fmt.Sprintf("玩家 %d 的最后一粒落在 %s。", side, sowPit(i))
	if i/4 == side-1 && i != store && g.pits[i] == 1 {
		other := (i + 4) % len(g.pits)
		if g.pits[other] > 0 {
			g.last += fmt.Sprintf(" 收下 %d 粒。", g.pits[other]+1)
			g.pits[store] += 1 + g.pits[other]
			g.pits[i], g.pits[other] = 0, 0
		}
	}
	g.turns++
	done := g.turns >= 25*len(p.Scores)
	for seat := range p.Scores {
		if len(g.sources(seat+1)) == 0 {
			done = true
		}
	}
	for seat := range p.Scores {
		st := seat*4 + 3
		if done {
			for pit := st - 3; pit < st; pit++ {
				g.pits[st] += g.pits[pit]
				g.pits[pit] = 0
			}
		}
		p.Scores[seat] = g.pits[st]
	}
	if done {
		partyFinishScores(p)
	} else if i != store {
		p.Turn = partyNext(side, len(p.Scores))
	}
	return ""
}
