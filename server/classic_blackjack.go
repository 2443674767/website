package main

import "fmt"

type blackjackTable struct {
	pos   *arcadePosition
	hands [][]int
	stock []int
}

func init() { partyFactories["blackjack"] = newBlackjack }
func newBlackjack(_ string, n int, p *arcadePosition) partyModule {
	g := &blackjackTable{p, make([][]int, n), classicDeck()}
	for seat := range n {
		g.hands[seat] = append([]int{}, g.stock[:2]...)
		g.stock = g.stock[2:]
	}
	return g
}

func blackjackValue(hand []int) int {
	total, aces := 0, 0
	for _, card := range hand {
		total += min(card%13+1, 10)
		if card%13 == 0 {
			aces++
		}
	}
	if aces > 0 && total <= 11 {
		total += 10
	}
	return total
}
func (g *blackjackTable) snapshot(side int) any {
	hand := g.hands[side-1]
	points := blackjackValue(hand)
	v := classicView{Text: fmt.Sprintf("你的手牌合计 %d 点。", points)}
	for _, c := range hand {
		v.Board = append(v.Board, classicCardName(c))
	}
	if g.pos.Turn == side && g.pos.Status == "playing" {
		v.Choices = []string{"停牌"}
		if points < 21 && len(g.stock) > 0 {
			v.Choices = append(v.Choices, "再要一张")
		}
	}
	return v
}
func (g *blackjackTable) act(p *arcadePosition, side int, r arcadeRequest) string {
	count := 1
	if side >= 1 && side <= len(g.hands) && blackjackValue(g.hands[side-1]) < 21 && len(g.stock) > 0 {
		count++
	}
	i, ok := classicIndex(p, side, r, count)
	if !ok {
		return "请选择当前可用的操作"
	}
	hand := g.hands[side-1]
	if i == 1 {
		hand = append(hand, g.stock[0])
		g.stock = g.stock[1:]
		g.hands[side-1] = hand
		if blackjackValue(hand) < 21 {
			return ""
		}
	}
	points := blackjackValue(hand)
	if points <= 21 {
		p.Scores[side-1] = points
	}
	if side == len(g.hands) {
		partyFinishScores(p)
	} else {
		p.Turn++
	}
	return ""
}
