package main

import (
	"fmt"
	"slices"
	"strings"
)

type presidentPlay struct{ rank, count int }

func presidentRank(c int) int { return (c%13 + 11) % 13 }
func (play presidentPlay) name() string {
	if play.count == 0 {
		return "过牌"
	}
	return fmt.Sprintf("出 %d 张 %s", play.count, partyCardRanks[(play.rank+2)%13])
}

type presidentTable struct {
	pos            *arcadePosition
	hands          [][]int
	last           presidentPlay
	leader, passes int
}

func init() { partyFactories["president"] = newPresident }
func newPresident(_ string, n int, p *arcadePosition) partyModule {
	g := &presidentTable{pos: p, hands: make([][]int, n)}
	for i, c := range classicDeck() {
		g.hands[i%n] = append(g.hands[i%n], c)
	}
	for _, h := range g.hands {
		slices.SortFunc(h, func(a, b int) int { return presidentRank(a) - presidentRank(b) })
	}
	return g
}
func (g *presidentTable) options(side int) []presidentPlay {
	var counts [13]int
	for _, c := range g.hands[side-1] {
		counts[presidentRank(c)]++
	}
	var opts []presidentPlay
	for rank, total := range counts {
		for count := 1; count <= total; count++ {
			if g.last.count == 0 || (rank > g.last.rank && count == g.last.count) {
				opts = append(opts, presidentPlay{rank, count})
			}
		}
	}
	if g.last.count > 0 {
		opts = append(opts, presidentPlay{})
	}
	return opts
}
func (g *presidentTable) snapshot(side int) any {
	v := classicView{Text: "新一轮，自由领出。"}
	if g.last.count > 0 {
		v.Text = fmt.Sprintf("玩家 %d %s，已有 %d 位连续过牌。", g.leader, g.last.name(), g.passes)
	}
	var own []string
	for _, c := range g.hands[side-1] {
		own = append(own, classicCardName(c))
	}
	v.Board = append(v.Board, "我的手牌："+strings.Join(own, "、"))
	for seat, h := range g.hands {
		v.Board = append(v.Board, fmt.Sprintf("%d 号 · %d 张", seat+1, len(h)))
	}
	if g.pos.Status == "playing" && g.pos.Turn == side {
		for _, op := range g.options(side) {
			v.Choices = append(v.Choices, op.name())
		}
	}
	return v
}
func (g *presidentTable) act(p *arcadePosition, side int, r arcadeRequest) string {
	if side < 1 || side > len(g.hands) {
		return "座位无效"
	}
	opts := g.options(side)
	idx, ok := classicIndex(p, side, r, len(opts))
	if !ok {
		return "请选择可出的牌组或过牌"
	}
	play := opts[idx]
	if play.count == 0 {
		g.passes++
		if g.passes == len(g.hands)-1 {
			g.last = presidentPlay{}
			g.passes = 0
			p.Turn = g.leader
			return ""
		}
	} else {
		left := play.count
		g.hands[side-1] = slices.DeleteFunc(g.hands[side-1], func(c int) bool {
			if left > 0 && presidentRank(c) == play.rank {
				left--
				return true
			}
			return false
		})
		g.last, g.leader, g.passes = play, side, 0
		if len(g.hands[side-1]) == 0 {
			p.Scores[side-1] = 1
			p.finish(side)
			return ""
		}
	}
	p.Turn = partyNext(side, len(g.hands))
	return ""
}
