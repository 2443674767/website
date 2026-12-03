package main

import (
	"fmt"
	"slices"
	"strings"
)

type warTable struct {
	pos        *arcadePosition
	hands      [][]int
	played     []int
	round, pot int
	last       string
}

func init() { partyFactories["warcards"] = newWarCards }
func newWarCards(_ string, n int, p *arcadePosition) partyModule {
	g := &warTable{pos: p, hands: make([][]int, n), played: make([]int, n), round: 1, pot: 1}
	d := classicDeck()
	for i := range n {
		g.hands[i] = slices.Clone(d[i*8 : (i+1)*8])
	}
	return g
}
func warRank(c int) int { return (c%13 + 12) % 13 }
func (g *warTable) snapshot(side int) any {
	v := classicView{Text: fmt.Sprintf("第 %d / 8 轮 · 本轮积奖 %d 分。%s", g.round, g.pot, g.last)}
	for _, c := range g.hands[side-1] {
		name := classicCardName(c)
		v.Board = append(v.Board, name)
		if g.pos.Turn == side && g.pos.Status == "playing" {
			v.Choices = append(v.Choices, "暗扣"+name)
		}
	}
	return v
}
func (g *warTable) act(p *arcadePosition, side int, r arcadeRequest) string {
	if side < 1 || side > len(g.hands) {
		return "座位无效"
	}
	h := g.hands[side-1]
	i, ok := classicIndex(p, side, r, len(h))
	if !ok {
		return "请选择手中的一张牌"
	}
	g.played[side-1] = h[i]
	g.hands[side-1] = slices.Delete(h, i, i+1)
	if side < len(g.hands) {
		p.Turn++
		return ""
	}
	var reveal []string
	best := -1
	var winners []int
	for seat, c := range g.played {
		reveal = append(reveal, fmt.Sprintf("%d 号 %s", seat+1, classicCardName(c)))
		v := warRank(c)
		if v > best {
			best = v
			winners = nil
		}
		if v == best {
			winners = append(winners, seat)
		}
	}
	g.last = "刚结束的比牌：" + strings.Join(reveal, "、") + "。"
	if len(winners) == 1 || g.round == 8 {
		for _, seat := range winners {
			p.Scores[seat] += g.pot
		}
		g.pot = 1
	} else {
		g.pot++
	}
	if g.round == 8 {
		partyFinishScores(p)
	} else {
		g.round++
		p.Turn = 1
	}
	return ""
}
