package main

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

var yachtNames = [...]string{"一号格", "二号格", "三号格", "四号格", "五号格", "六号格", "四同号", "葫芦", "小顺子", "大顺子", "任选", "五同号"}

type yachtSheet struct {
	used   uint16
	scores [12]int
}
type yachtGame struct {
	pos         *arcadePosition
	sheets      []yachtSheet
	dice        [5]int
	held, rolls int
	last        string
}

func init() {
	partyFactories["yacht"] = func(_ string, n int, pos *arcadePosition) partyModule {
		g := &yachtGame{pos: pos, sheets: make([]yachtSheet, n)}
		g.nextHand()
		return g
	}
}

func yachtScore(category int, dice [5]int) int {
	var freq [7]int
	total := 0
	for _, d := range dice {
		freq[d]++
		total += d
	}
	if category < 6 {
		return freq[category+1] * (category + 1)
	}
	pair, triple := false, false
	for d := 1; d <= 6; d++ {
		switch category {
		case 6:
			if freq[d] >= 4 {
				return 4 * d
			}
		case 7:
			pair = pair || freq[d] == 2
			triple = triple || freq[d] == 3
		case 11:
			if freq[d] == 5 {
				return 50
			}
		}
	}
	switch category {
	case 7:
		if pair && triple {
			return total
		}
	case 8, 9:
		start := category - 7
		for d := start; d < start+5; d++ {
			if freq[d] != 1 {
				return 0
			}
		}
		return 30
	case 10:
		return total
	}
	return 0
}

func (g *yachtGame) roll() {
	for i := range g.dice {
		if g.held&(1<<i) == 0 {
			g.dice[i] = rand.IntN(6) + 1
		}
	}
	g.rolls++
}

func (g *yachtGame) nextHand() { g.held, g.rolls = 0, 0; g.roll() }

type yachtOption struct {
	label string
	code  int
}

func (g *yachtGame) options(side int) []yachtOption {
	if g.pos.Status != "playing" || g.pos.Turn != side {
		return nil
	}
	var options []yachtOption
	for c, name := range yachtNames {
		if g.sheets[side-1].used&(1<<c) == 0 {
			options = append(options, yachtOption{fmt.Sprintf("填%s · %d 分", name, yachtScore(c, g.dice)), c})
		}
	}
	if g.rolls < 3 {
		if g.held != 31 {
			options = append(options, yachtOption{"重掷未留骰", 12})
		}
		for i, d := range g.dice {
			verb := "保留"
			if g.held&(1<<i) != 0 {
				verb = "放开"
			}
			options = append(options, yachtOption{fmt.Sprintf("%s第 %d 颗（%d 点）", verb, i+1, d), 13 + i})
		}
	}
	return options
}

func (g *yachtGame) snapshot(side int) any {
	v := classicView{Text: fmt.Sprintf("第 %d / 3 掷 · 桌面 %v", g.rolls, g.dice)}
	if g.held != 0 {
		var held []string
		for i, d := range g.dice {
			if g.held&(1<<i) != 0 {
				held = append(held, fmt.Sprintf("第 %d 颗（%d 点）", i+1, d))
			}
		}
		v.Board = append(v.Board, "保留："+strings.Join(held, "、"))
	}
	if side > 0 && side <= len(g.sheets) {
		s := g.sheets[side-1]
		for i, name := range yachtNames {
			if s.used&(1<<i) != 0 {
				v.Board = append(v.Board, fmt.Sprintf("我的%s：%d 分", name, s.scores[i]))
			}
		}
	}
	if g.last != "" {
		v.Board = append(v.Board, g.last)
	}
	for _, o := range g.options(side) {
		v.Choices = append(v.Choices, o.label)
	}
	return v
}

func (g *yachtGame) act(pos *arcadePosition, side int, req arcadeRequest) string {
	opts := g.options(side)
	i, ok := classicIndex(pos, side, req, len(opts))
	if !ok {
		return "请选择空计分格或本回合可用的骰子操作"
	}
	code := opts[i].code
	switch {
	case code >= 13:
		g.held ^= 1 << (code - 13)
	case code == 12:
		g.roll()
	default:
		s := &g.sheets[side-1]
		score := yachtScore(code, g.dice)
		s.used |= 1 << code
		s.scores[code] = score
		pos.Scores[side-1] += score
		g.last = fmt.Sprintf("玩家 %d 填%s，得 %d 分。", side, yachtNames[code], score)
		if side == len(g.sheets) && s.used == (1<<12)-1 {
			partyFinishScores(pos)
			return ""
		}
		pos.Turn = partyNext(side, len(g.sheets))
		g.nextHand()
	}
	return ""
}
