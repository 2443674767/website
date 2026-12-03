package main

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

func init() { partyFactories["ludo"] = newLudoGame }

type ludoGame struct {
	pos        *arcadePosition
	pawns      [][2]int
	die, turns int
	last       string
}

func newLudoGame(_ string, n int, p *arcadePosition) partyModule {
	g := &ludoGame{pos: p, die: 1 + rand.IntN(6), pawns: make([][2]int, n)}
	for i := range g.pawns {
		g.pawns[i] = [2]int{-1, -1}
	}
	return g
}
func (g *ludoGame) legal(side int) []int {
	var ids []int
	for i, d := range g.pawns[side-1] {
		if d >= 0 && d < 24 || d < 0 && (g.die == 6 || g.die == 1) {
			ids = append(ids, i)
		}
	}
	return ids
}
func (g *ludoGame) square(seat, d int) int { return (seat*24/len(g.pawns) + d) % 24 }
func (g *ludoGame) snapshot(side int) any {
	v := classicView{Grid: 6, Text: g.last}
	places := make([][]string, 24)
	for seat, pieces := range g.pawns {
		for i, d := range pieces {
			if d >= 0 && d < 24 {
				j := g.square(seat, d)
				places[j] = append(places[j], fmt.Sprintf("P%d%c", seat+1, 'A'+i))
			}
		}
	}
	for i, pieces := range places {
		v.Board = append(v.Board, fmt.Sprintf("%02d %s", i+1, strings.Join(pieces, "/")))
	}
	for i, d := range g.pawns[side-1] {
		s := "机库"
		if d == 24 {
			s = "终点"
		} else if d >= 0 {
			s = fmt.Sprintf("第%d格", 1+g.square(side-1, d))
		}
		v.Text += fmt.Sprintf(" %c机：%s。", 'A'+i, s)
	}
	if g.pos.Status == "playing" {
		v.Text += fmt.Sprintf(" 玩家 %d 掷出 %d。", g.pos.Turn, g.die)
		if side == g.pos.Turn {
			for _, i := range g.legal(side) {
				action := "前进"
				if g.pawns[side-1][i] < 0 {
					action = "起飞"
				}
				v.Choices = append(v.Choices, fmt.Sprintf("%c机%s", 'A'+i, action))
			}
			if len(v.Choices) == 0 {
				v.Choices = []string{"没有可动飞机，交棒"}
			}
		}
	}
	return v
}
func (g *ludoGame) act(p *arcadePosition, side int, req arcadeRequest) string {
	if side < 1 || side > len(g.pawns) {
		return "座位无效"
	}
	ids := g.legal(side)
	k, ok := classicIndex(p, side, req, max(1, len(ids)))
	if !ok {
		return "请选择本回合的飞机"
	}
	g.last = fmt.Sprintf("玩家 %d 掷出 %d。", side, g.die)
	if len(ids) > 0 {
		i := ids[k]
		d := g.pawns[side-1][i]
		if d < 0 {
			d = 0
		} else {
			d = min(24, d+g.die)
		}
		g.pawns[side-1][i] = d
		if d < 24 {
			target := g.square(side-1, d)
			for seat, pieces := range g.pawns {
				if seat == side-1 {
					continue
				}
				for piece, progress := range pieces {
					if progress >= 0 && progress < 24 && g.square(seat, progress) == target {
						g.pawns[seat][piece] = -1
						g.last += fmt.Sprintf(" P%d%c 被送回机库。", seat+1, 'A'+piece)
					}
				}
			}
		}
	}
	for seat, pieces := range g.pawns {
		p.Scores[seat] = max(0, pieces[0]+1) + max(0, pieces[1]+1)
	}
	g.turns++
	switch {
	case g.pawns[side-1] == [2]int{24, 24}:
		p.finish(side)
	case g.turns >= 30*len(g.pawns):
		partyFinishScores(p)
	default:
		if g.die != 6 {
			p.Turn = partyNext(side, len(g.pawns))
		}
		g.die = 1 + rand.IntN(6)
	}
	return ""
}
