package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
)

type shipDiceGame struct {
	pos                  *arcadePosition
	round, locked, rolls int
	free                 []int
	last                 string
}

func init() {
	partyFactories["shipdice"] = func(_ string, _ int, pos *arcadePosition) partyModule { return &shipDiceGame{pos: pos, round: 1} }
}

// Crew roles must be secured in order, including within a single throw.
func shipDiceLock(locked int, rolled []int) (int, []int) {
	for locked < 3 {
		needed := 6 - locked
		i := slices.Index(rolled, needed)
		if i < 0 {
			break
		}
		rolled = slices.Delete(rolled, i, i+1)
		locked++
	}
	return locked, rolled
}

func (g *shipDiceGame) snapshot(side int) any {
	role := []string{"尚未有船", "已有船", "已有船和船长", "船、船长、船员齐备"}[g.locked]
	v := classicView{Text: fmt.Sprintf("第 %d / 3 轮 · 已掷 %d / 3 次", g.round, g.rolls), Board: []string{role}}
	if len(g.free) > 0 {
		v.Board = append(v.Board, fmt.Sprintf("剩余骰子 %v", g.free))
	}
	if g.last != "" {
		v.Board = append(v.Board, g.last)
	}
	if g.pos.Status == "playing" && g.pos.Turn == side {
		if g.locked < 3 {
			v.Choices = []string{fmt.Sprintf("掷 %d 颗骰子", 5-g.locked)}
		} else {
			v.Choices = []string{fmt.Sprintf("收货 %d 分", g.free[0]+g.free[1]), fmt.Sprintf("重掷第一颗（%d 点）", g.free[0]), fmt.Sprintf("重掷第二颗（%d 点）", g.free[1]), "重掷两颗货物骰"}
		}
	}
	return v
}

func (g *shipDiceGame) finishHand(side int) {
	points := 0
	if g.locked == 3 {
		points = g.free[0] + g.free[1]
	}
	g.pos.Scores[side-1] += points
	g.last = fmt.Sprintf("玩家 %d 结束第 %d 轮，收货 %d 分。", side, g.round, points)
	if side == len(g.pos.Scores) && g.round == 3 {
		partyFinishScores(g.pos)
		return
	}
	if side == len(g.pos.Scores) {
		g.round++
	}
	g.pos.Turn = partyNext(side, len(g.pos.Scores))
	g.locked, g.rolls, g.free = 0, 0, nil
}

func (g *shipDiceGame) act(pos *arcadePosition, side int, req arcadeRequest) string {
	i, ok := classicIndex(pos, side, req, len(g.snapshot(side).(classicView).Choices))
	if !ok {
		return "请选择当前可用的掷骰或收货操作"
	}
	if g.locked == 3 && i == 0 {
		g.finishHand(side)
		return ""
	}
	g.rolls++
	if g.locked < 3 {
		rolled := make([]int, 5-g.locked)
		for j := range rolled {
			rolled[j] = rand.IntN(6) + 1
		}
		g.locked, g.free = shipDiceLock(g.locked, rolled)
	} else {
		for j := range g.free {
			if i == 3 || i == j+1 {
				g.free[j] = rand.IntN(6) + 1
			}
		}
	}
	if g.rolls == 3 {
		g.finishHand(side)
	}
	return ""
}
