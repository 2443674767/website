package main

import (
	"slices"
	"strings"
)

type sevensTable struct {
	pos   *arcadePosition
	hands [][]int
	lanes [4][13]bool
}

func init() { partyFactories["sevens"] = newSevens }
func newSevens(_ string, n int, p *arcadePosition) partyModule {
	g := &sevensTable{pos: p, hands: make([][]int, n)}
	for i, c := range classicDeck() {
		g.hands[i%n] = append(g.hands[i%n], c)
	}
	for _, h := range g.hands {
		slices.Sort(h)
	}
	return g
}
func (g *sevensTable) legal(c int) bool {
	r := c % 13
	lane := g.lanes[c/13]
	return r == 6 || (r < 6 && lane[r+1]) || (r > 6 && lane[r-1])
}
func (g *sevensTable) options(side int) []int {
	var opts []int
	for i, c := range g.hands[side-1] {
		if g.legal(c) {
			opts = append(opts, i)
		}
	}
	if len(opts) == 0 {
		return []int{-1}
	}
	return opts
}
func (g *sevensTable) snapshot(side int) any {
	h := g.hands[side-1]
	names := make([]string, len(h))
	for i, c := range h {
		names[i] = classicCardName(c)
	}
	v := classicView{Text: "你的手牌：" + strings.Join(names, "、")}
	for suit, lane := range g.lanes {
		cards := []string{}
		for i, shown := range lane {
			if shown {
				cards = append(cards, partyCardRanks[i])
			}
		}
		run := strings.Join(cards, " ")
		if run == "" {
			run = "等 7 开列"
		}
		v.Board = append(v.Board, partyCardSuits[suit]+" · "+run)
	}
	if g.pos.Status == "playing" && g.pos.Turn == side {
		for _, slot := range g.options(side) {
			if slot < 0 {
				v.Choices = append(v.Choices, "无牌可接，跳过")
			} else {
				v.Choices = append(v.Choices, "接 "+classicCardName(h[slot]))
			}
		}
	}
	return v
}
func (g *sevensTable) act(p *arcadePosition, side int, r arcadeRequest) string {
	if side < 1 || side > len(g.hands) {
		return "座位无效"
	}
	opts := g.options(side)
	idx, ok := classicIndex(p, side, r, len(opts))
	if !ok {
		return "请选择可接的牌"
	}
	slot := opts[idx]
	if slot >= 0 {
		h := g.hands[side-1]
		c := h[slot]
		g.lanes[c/13][c%13] = true
		g.hands[side-1] = slices.Delete(h, slot, slot+1)
		if len(g.hands[side-1]) == 0 {
			p.Scores[side-1] = 1
			p.finish(side)
			return ""
		}
	}
	p.Turn = partyNext(side, len(g.hands))
	return ""
}
