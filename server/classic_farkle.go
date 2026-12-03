package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
)

type farkleKeep struct {
	count, points int
	label         string
}

type farkleGame struct {
	pos              *arcadePosition
	round, pot, left int
	dice             []int
	keeps            []farkleKeep
	last             string
}

func init() {
	partyFactories["farkle"] = func(_ string, _ int, pos *arcadePosition) partyModule {
		return &farkleGame{pos: pos, round: 1, left: 6}
	}
}

// Zero means the selection contains a die which cannot score.
func farklePoints(faces [7]int) int {
	points := 0
	for face := 1; face <= 6; face++ {
		n := faces[face]
		switch {
		case n >= 3:
			base := face * 100
			if face == 1 {
				base = 1000
			}
			points += base << (n - 3)
		case face == 1:
			points += n * 100
		case face == 5:
			points += n * 50
		case n != 0:
			return 0
		}
	}
	return points
}

func farkleKeeps(dice []int) []farkleKeep {
	var keeps []farkleKeep
	seen := map[[7]int]bool{}
	for mask := 1; mask < 1<<len(dice); mask++ {
		var faces [7]int
		var selected []int
		for i, die := range dice {
			if mask&(1<<i) != 0 {
				faces[die]++
				selected = append(selected, die)
			}
		}
		points := farklePoints(faces)
		if points == 0 || seen[faces] {
			continue
		}
		seen[faces] = true
		slices.Sort(selected)
		keeps = append(keeps, farkleKeep{len(selected), points, fmt.Sprintf("留 %v（%d 分）", selected, points)})
	}
	return keeps
}

func (g *farkleGame) snapshot(side int) any {
	v := classicView{Text: fmt.Sprintf("第 %d / 3 轮 · 暂存 %d 分 · 可掷 %d 骰", g.round, g.pot, g.left)}
	if len(g.dice) > 0 {
		v.Board = append(v.Board, fmt.Sprintf("桌上骰子 %v", g.dice))
	}
	if g.last != "" {
		v.Board = append(v.Board, g.last)
	}
	if g.pos.Status != "playing" || side != g.pos.Turn {
		return v
	}
	switch {
	case len(g.keeps) > 0:
		for _, k := range g.keeps {
			v.Choices = append(v.Choices, k.label)
		}
	case g.pot > 0:
		v.Choices = []string{"收分交棒", "继续掷骰"}
	default:
		v.Choices = []string{"掷六骰"}
	}
	return v
}

func (g *farkleGame) pass(side int) {
	g.pot, g.left, g.dice, g.keeps = 0, 6, nil, nil
	if side == len(g.pos.Scores) {
		if g.round == 3 {
			partyFinishScores(g.pos)
			return
		}
		g.round++
	}
	g.pos.Turn = partyNext(side, len(g.pos.Scores))
}

func (g *farkleGame) act(pos *arcadePosition, side int, req arcadeRequest) string {
	v := g.snapshot(side).(classicView)
	i, ok := classicIndex(pos, side, req, len(v.Choices))
	if !ok {
		return "请选择本回合的留骰、收分或掷骰操作"
	}
	if len(g.keeps) > 0 {
		k := g.keeps[i]
		g.pot += k.points
		g.left -= k.count
		if g.left == 0 {
			g.left = 6
		}
		g.last = fmt.Sprintf("玩家 %d %s。", side, k.label)
		g.keeps, g.dice = nil, nil
		return ""
	}
	if g.pot > 0 && i == 0 {
		pos.Scores[side-1] += g.pot
		g.last = fmt.Sprintf("玩家 %d 收下 %d 分。", side, g.pot)
		g.pass(side)
		return ""
	}
	g.dice = make([]int, g.left)
	for j := range g.dice {
		g.dice[j] = rand.IntN(6) + 1
	}
	g.keeps = farkleKeeps(g.dice)
	if len(g.keeps) == 0 {
		g.last = fmt.Sprintf("玩家 %d 掷出 %v，无得分骰，暂存 %d 分清零。", side, g.dice, g.pot)
		g.pass(side)
	}
	return ""
}
