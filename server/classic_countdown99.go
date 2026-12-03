package main

import (
	"fmt"
	"slices"
)

type countdownTable struct {
	pos              *arcadePosition
	hands            [][]int
	stock            []int
	out              []bool
	total, direction int
	last             string
}
type countdownPlay struct{ slot, ace, total int }

func init() { partyFactories["countdown99"] = newCountdown }
func newCountdown(_ string, n int, p *arcadePosition) partyModule {
	g := &countdownTable{pos: p, hands: make([][]int, n), out: make([]bool, n), direction: 1, stock: classicDeck()}
	for i := range n {
		g.hands[i] = slices.Clone(g.stock[:3])
		g.stock = g.stock[3:]
	}
	return g
}
func countdownTotal(total, c, ace int) int {
	switch c % 13 {
	case 0:
		return total + ace
	case 3, 8:
		return total
	case 9:
		return max(0, total-10)
	case 12:
		return 99
	default:
		return total + min(c%13+1, 10)
	}
}
func (g *countdownTable) options(side int) []countdownPlay {
	var opts []countdownPlay
	for i, c := range g.hands[side-1] {
		aces := []int{1}
		if c%13 == 0 {
			aces = append(aces, 11)
		}
		for _, ace := range aces {
			total := countdownTotal(g.total, c, ace)
			if total <= 99 {
				opts = append(opts, countdownPlay{i, ace, total})
			}
		}
	}
	if len(opts) == 0 {
		return []countdownPlay{{slot: -1}}
	}
	return opts
}
func (g *countdownTable) snapshot(side int) any {
	dir := "顺时针"
	if g.direction < 0 {
		dir = "逆时针"
	}
	v := classicView{Text: fmt.Sprintf("桌面 %d / 99 点 · %s · 牌堆剩 %d 张。%s", g.total, dir, len(g.stock), g.last)}
	for _, c := range g.hands[side-1] {
		v.Board = append(v.Board, classicCardName(c))
	}
	if g.out[side-1] {
		v.Board = append(v.Board, "你已出局")
	}
	if g.pos.Status == "playing" && g.pos.Turn == side {
		for _, play := range g.options(side) {
			if play.slot < 0 {
				v.Choices = append(v.Choices, "无法接牌，退出本局")
				continue
			}
			label := classicCardName(g.hands[side-1][play.slot])
			if g.hands[side-1][play.slot]%13 == 3 {
				label += "（反转）"
			}
			v.Choices = append(v.Choices, fmt.Sprintf("出%s → %d 点", label, play.total))
		}
	}
	return v
}
func (g *countdownTable) act(p *arcadePosition, side int, r arcadeRequest) string {
	if side < 1 || side > len(g.hands) {
		return "座位无效"
	}
	opts := g.options(side)
	idx, ok := classicIndex(p, side, r, len(opts))
	if !ok {
		return "请选择合法的接牌操作"
	}
	play := opts[idx]
	seat := side - 1
	if play.slot < 0 {
		g.out[seat] = true
		g.total = 0
		g.hands[seat] = nil
		g.last = fmt.Sprintf("玩家 %d 出局，桌面回到 0 点。", side)
	} else {
		h := g.hands[seat]
		c := h[play.slot]
		g.total = play.total
		g.last = fmt.Sprintf("玩家 %d 出了%s。", side, classicCardName(c))
		if c%13 == 3 {
			g.direction = -g.direction
		}
		g.hands[seat] = slices.Delete(h, play.slot, play.slot+1)
		if len(g.stock) > 0 {
			g.hands[seat] = append(g.hands[seat], g.stock[0])
			g.stock = g.stock[1:]
		}
		if len(g.hands[seat]) == 0 {
			p.Scores[seat] = 1
			p.finish(side)
			return ""
		}
	}
	active := 0
	for _, out := range g.out {
		if !out {
			active++
		}
	}
	next := seat
	for {
		next = (next + g.direction + len(g.hands)) % len(g.hands)
		if !g.out[next] {
			break
		}
	}
	if active == 1 {
		p.Scores[next] = 1
		p.finish(next + 1)
	} else {
		p.Turn = next + 1
	}
	return ""
}
