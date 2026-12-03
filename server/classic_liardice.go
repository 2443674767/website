package main

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
)

type bluffDice struct {
	pos               *arcadePosition
	dice              [][]int
	bid, face, bidder int
	count             int
	last              string
}

func init() {
	partyFactories["liardice"] = func(_ string, n int, pos *arcadePosition) partyModule {
		g := &bluffDice{pos: pos, dice: make([][]int, n)}
		for i := range g.dice {
			g.dice[i] = make([]int, 3)
		}
		g.roll()
		return g
	}
}

func (g *bluffDice) roll() {
	for _, hand := range g.dice {
		for i := range hand {
			hand[i] = 1 + rand.IntN(6)
		}
	}
	g.count, g.bid, g.face, g.bidder = 0, 0, 0, 0
}

type diceClaim struct {
	label       string
	count, face int
}

func (g *bluffDice) claims() []diceClaim {
	var options []diceClaim
	if g.count > 0 {
		for face := 1; face <= 6; face++ {
			if g.count > g.bid || face > g.face {
				options = append(options, diceClaim{fmt.Sprintf("%d 个 %d 点", g.count, face), g.count, face})
			}
		}
		return append(options, diceClaim{label: "重选个数", count: -1})
	}
	if g.bidder > 0 {
		options = append(options, diceClaim{label: "开盅质疑"})
	}
	total := 0
	for _, hand := range g.dice {
		total += len(hand)
	}
	for n := max(1, g.bid); n <= total; n++ {
		if n > g.bid || g.face < 6 {
			options = append(options, diceClaim{label: fmt.Sprintf("叫 %d 个", n), count: n})
		}
	}
	return options
}

func (g *bluffDice) snapshot(side int) any {
	v := classicView{Text: g.last}
	if g.bidder > 0 {
		v.Text += fmt.Sprintf(" 玩家 %d 叫了 %d 个 %d 点。", g.bidder, g.bid, g.face)
	}
	if side >= 1 && side <= len(g.dice) {
		var own []string
		for _, face := range g.dice[side-1] {
			own = append(own, strconv.Itoa(face))
		}
		v.Board = append(v.Board, "我的骰子："+strings.Join(own, "、"))
	}
	for i, hand := range g.dice {
		v.Board = append(v.Board, fmt.Sprintf("玩家 %d · %d 颗", i+1, len(hand)))
	}
	if g.pos.Status == "playing" && side == g.pos.Turn {
		for _, c := range g.claims() {
			v.Choices = append(v.Choices, c.label)
		}
	}
	return v
}

func (g *bluffDice) next(side int) int {
	for range g.dice {
		side = partyNext(side, len(g.dice))
		if len(g.dice[side-1]) > 0 {
			return side
		}
	}
	return 0
}

func (g *bluffDice) act(p *arcadePosition, side int, r arcadeRequest) string {
	choices := g.claims()
	i, ok := classicIndex(p, side, r, len(choices))
	if !ok {
		return "请选择有效的叫点或开盅"
	}
	c := choices[i]
	switch {
	case c.count < 0:
		g.count = 0
	case c.face > 0:
		g.count = 0
		g.bid, g.face, g.bidder = c.count, c.face, side
		p.Turn = g.next(side)
	case c.count > 0:
		g.count = c.count
	default:
		hits := 0
		for _, hand := range g.dice {
			for _, f := range hand {
				if f == g.face {
					hits++
				}
			}
		}
		loser := side
		if hits < g.bid {
			loser = g.bidder
		}
		g.last = fmt.Sprintf("开盅共有 %d 个 %d 点，玩家 %d 失去一颗骰子。", hits, g.face, loser)
		g.dice[loser-1] = g.dice[loser-1][:len(g.dice[loser-1])-1]
		next := g.next(loser)
		if g.next(next) == next {
			p.Scores[next-1] = 1
			p.finish(next)
			return ""
		}
		p.Turn = loser
		if len(g.dice[loser-1]) == 0 {
			p.Turn = next
		}
		g.roll()
	}
	return ""
}
