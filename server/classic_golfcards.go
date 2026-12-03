package main

import (
	"fmt"
	"slices"
	"strings"
)

type golfTable struct {
	pos                      *arcadePosition
	hands                    [][]int
	known                    [][4]bool
	stock                    []int
	up, drawn, caller, turns int
}

func init() { partyFactories["golfcards"] = newGolfCards }
func newGolfCards(_ string, n int, p *arcadePosition) partyModule {
	g := &golfTable{pos: p, hands: make([][]int, n), known: make([][4]bool, n), stock: classicDeck(), drawn: -1}
	for i := range n {
		g.hands[i] = slices.Clone(g.stock[:4])
		g.stock = g.stock[4:]
	}
	g.up = g.stock[0]
	g.stock = g.stock[1:]
	return g
}
func golfPenalty(cards []int) int {
	total := 0
	for col := range 2 {
		if cards[col]%13 == cards[col+2]%13 {
			continue
		}
		for _, idx := range []int{col, col + 2} {
			r := cards[idx] % 13
			switch r {
			case 12:
			case 1:
				total -= 2
			default:
				total += min(r+1, 10)
			}
		}
	}
	return total
}

type golfOption struct {
	kind string
	slot int
	name string
}

func (g *golfTable) options(side int) []golfOption {
	var opts []golfOption
	from := "明牌"
	if g.drawn >= 0 {
		from = "摸牌"
	}
	for slot := range 4 {
		opts = append(opts, golfOption{"swap", slot, fmt.Sprintf("用%s换第 %d 格", from, slot+1)})
	}
	if g.drawn < 0 {
		if len(g.stock) > 0 {
			opts = append(opts, golfOption{kind: "draw", name: "从牌堆摸一张"})
		}
	} else {
		for slot, known := range g.known[side-1] {
			if !known {
				opts = append(opts, golfOption{"reveal", slot, fmt.Sprintf("弃掉摸牌，翻开第 %d 格", slot+1)})
			}
		}
	}
	return opts
}
func (g *golfTable) snapshot(side int) any {
	v := classicView{Text: fmt.Sprintf("第 %d / 6 轮 · 明牌 %s。", min(g.turns/len(g.hands)+1, 6), classicCardName(g.up))}
	if g.caller > 0 {
		v.Text += fmt.Sprintf("玩家 %d 已全翻，进入末轮。", g.caller)
	}
	for seat, h := range g.hands {
		var row []string
		for i, c := range h {
			card := "暗牌"
			if g.known[seat][i] || (side == seat+1 && i < 2) || g.pos.Status != "playing" {
				card = classicCardName(c)
			}
			row = append(row, fmt.Sprintf("%d 格 %s", i+1, card))
		}
		line := fmt.Sprintf("玩家 %d · %s", seat+1, strings.Join(row, " / "))
		if seat+1 == side {
			line = "我的牌 · " + strings.Join(row, " / ")
		}
		if g.pos.Status != "playing" {
			line += fmt.Sprintf(" · 罚点 %d", golfPenalty(h))
		}
		v.Board = append(v.Board, line)
	}
	if g.pos.Status == "playing" && g.pos.Turn == side {
		if g.drawn >= 0 {
			v.Text += "你摸到了" + classicCardName(g.drawn) + "。"
		}
		for _, op := range g.options(side) {
			v.Choices = append(v.Choices, op.name)
		}
	}
	return v
}
func (g *golfTable) act(p *arcadePosition, side int, r arcadeRequest) string {
	if side < 1 || side > len(g.hands) {
		return "座位无效"
	}
	opts := g.options(side)
	idx, ok := classicIndex(p, side, r, len(opts))
	if !ok {
		return "请选择当前的换牌方式"
	}
	op := opts[idx]
	h := g.hands[side-1]
	switch op.kind {
	case "draw":
		g.drawn = g.stock[0]
		g.stock = g.stock[1:]
		return ""
	case "reveal":
		g.up = g.drawn
	case "swap":
		source := g.up
		if g.drawn >= 0 {
			source = g.drawn
		}
		g.up, h[op.slot] = h[op.slot], source
	}
	g.drawn = -1
	g.known[side-1][op.slot] = true
	known := g.known[side-1]
	if g.caller == 0 && !slices.Contains(known[:], false) {
		g.caller = side
	}
	g.turns++
	next := partyNext(side, len(g.hands))
	if next == g.caller || g.turns >= 6*len(g.hands) {
		penalties := make([]int, len(g.hands))
		for i, cards := range g.hands {
			penalties[i] = golfPenalty(cards)
		}
		best := slices.Min(penalties)
		for i, v := range penalties {
			if v == best {
				p.Scores[i] = 1
			}
		}
		partyFinishScores(p)
	} else {
		p.Turn = next
	}
	return ""
}
