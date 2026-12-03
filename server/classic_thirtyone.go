package main

import (
	"fmt"
	"slices"
)

type thirtyoneTable struct {
	pos                       *arcadePosition
	hands                     [][]int
	stock                     []int
	up, drawn, knocker, turns int
}

func init() { partyFactories["thirtyone"] = newThirtyone }
func newThirtyone(_ string, n int, p *arcadePosition) partyModule {
	g := &thirtyoneTable{pos: p, hands: make([][]int, n), stock: classicDeck(), drawn: -1}
	for i := range n {
		g.hands[i] = slices.Clone(g.stock[:3])
		g.stock = g.stock[3:]
	}
	g.up = g.stock[0]
	g.stock = g.stock[1:]
	return g
}
func thirtyoneValue(cards []int) int {
	var suits [4]int
	for _, c := range cards {
		v := min(c%13+1, 10)
		if c%13 == 0 {
			v = 11
		}
		suits[c/13] += v
	}
	return slices.Max(suits[:])
}
func (g *thirtyoneTable) options(side int) []string {
	h := g.hands[side-1]
	var choices []string
	if g.drawn >= 0 {
		for _, c := range h {
			choices = append(choices, "弃"+classicCardName(c))
		}
		return append(choices, "弃刚摸的"+classicCardName(g.drawn))
	}
	for _, c := range h {
		choices = append(choices, "以"+classicCardName(c)+"换明牌")
	}
	if len(g.stock) > 0 {
		choices = append(choices, "摸一张暗牌")
	}
	if g.knocker == 0 {
		return append(choices, "敲桌收尾")
	}
	return append(choices, "保留手牌并结束回合")
}
func (g *thirtyoneTable) snapshot(side int) any {
	h := g.hands[side-1]
	v := classicView{Text: fmt.Sprintf("第 %d / 4 轮 · 明牌 %s · 你的最高同花 %d 点。", min(g.turns/len(g.hands)+1, 4), classicCardName(g.up), thirtyoneValue(h))}
	if g.knocker > 0 {
		v.Text += fmt.Sprintf("玩家 %d 已敲桌。", g.knocker)
	}
	for _, c := range h {
		v.Board = append(v.Board, classicCardName(c))
	}
	if g.pos.Status == "playing" && g.pos.Turn == side {
		v.Choices = g.options(side)
		if g.drawn >= 0 {
			v.Board = append(v.Board, "刚摸到 "+classicCardName(g.drawn))
		}
	}
	return v
}
func (g *thirtyoneTable) act(p *arcadePosition, side int, r arcadeRequest) string {
	if side < 1 || side > len(g.hands) {
		return "座位无效"
	}
	choices := g.options(side)
	i, ok := classicIndex(p, side, r, len(choices))
	if !ok {
		return "请选择当前的换牌操作"
	}
	h := g.hands[side-1]
	switch {
	case g.drawn >= 0:
		g.up = g.drawn
		if i < len(h) {
			g.up, h[i] = h[i], g.drawn
		}
		g.drawn = -1
	case i < len(h):
		g.up, h[i] = h[i], g.up
	case i == len(h) && len(g.stock) > 0:
		g.drawn = g.stock[0]
		g.stock = g.stock[1:]
		return ""
	default:
		if g.knocker == 0 {
			g.knocker = side
		}
	}
	g.turns++
	next := partyNext(side, len(g.hands))
	if thirtyoneValue(h) == 31 || next == g.knocker || g.turns >= 4*len(g.hands) {
		for seat, hand := range g.hands {
			p.Scores[seat] = thirtyoneValue(hand)
		}
		partyFinishScores(p)
	} else {
		p.Turn = next
	}
	return ""
}
