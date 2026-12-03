package main

import (
	"fmt"
	"math/rand/v2"
)

type chicagoGame struct {
	pos    *arcadePosition
	target int
	last   string
}

func init() {
	partyFactories["chicago"] = func(_ string, _ int, pos *arcadePosition) partyModule { return &chicagoGame{pos: pos, target: 2} }
}

func (g *chicagoGame) snapshot(side int) any {
	v := classicView{Text: fmt.Sprintf("第 %d / 11 轮 · 目标 %d 点", g.target-1, g.target)}
	if g.last != "" {
		v.Board = []string{g.last}
	}
	if g.pos.Status == "playing" && g.pos.Turn == side {
		v.Choices = []string{"掷两颗骰子"}
	}
	return v
}

func (g *chicagoGame) scoreRoll(side, first, second int) {
	sum := first + second
	points := 0
	if sum == g.target {
		points = sum
		g.pos.Scores[side-1] += points
	}
	g.last = fmt.Sprintf("玩家 %d 掷出 %d + %d = %d，目标 %d，得 %d 分。", side, first, second, sum, g.target, points)
	if side == len(g.pos.Scores) {
		if g.target == 12 {
			partyFinishScores(g.pos)
			return
		}
		g.target++
	}
	g.pos.Turn = partyNext(side, len(g.pos.Scores))
}

func (g *chicagoGame) act(pos *arcadePosition, side int, req arcadeRequest) string {
	if _, ok := classicIndex(pos, side, req, 1); !ok {
		return "请在自己的回合掷骰"
	}
	g.scoreRoll(side, rand.IntN(6)+1, rand.IntN(6)+1)
	return ""
}
