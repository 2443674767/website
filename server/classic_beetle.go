package main

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

var beetlePart = [7]string{"", "眼睛", "触角", "腿", "翅膀", "头", "身体"}
var beetleLimit = [7]int{0, 2, 2, 6, 2, 1, 1}

type beetleGame struct {
	pos   *arcadePosition
	parts [][7]int
	last  string
}

func init() {
	partyFactories["beetle"] = func(_ string, n int, pos *arcadePosition) partyModule {
		return &beetleGame{pos: pos, parts: make([][7]int, n)}
	}
}

func (g *beetleGame) snapshot(side int) any {
	v := classicView{Text: "甲虫部位 · 每只共 14 个部位"}
	for i, p := range g.parts {
		var labels []string
		for face := 6; face >= 1; face-- {
			labels = append(labels, fmt.Sprintf("%s %d/%d", beetlePart[face], p[face], beetleLimit[face]))
		}
		v.Board = append(v.Board, fmt.Sprintf("玩家 %d · %s", i+1, strings.Join(labels, " · ")))
	}
	if g.last != "" {
		v.Board = append(v.Board, g.last)
	}
	if g.pos.Status == "playing" && g.pos.Turn == side {
		v.Choices = []string{"掷骰画甲虫"}
	}
	return v
}

func (g *beetleGame) applyDie(side, face int) {
	p := &g.parts[side-1]
	reason := ""
	switch {
	case face != 6 && p[6] == 0:
		reason = "还缺身体"
	case face <= 2 && p[5] == 0:
		reason = "还缺头部"
	case p[face] == beetleLimit[face]:
		reason = "该部位已画齐"
	default:
		p[face]++
		g.pos.Scores[side-1]++
		reason = "画上" + beetlePart[face]
	}
	g.last = fmt.Sprintf("玩家 %d 掷出 %d，%s。", side, face, reason)
	if g.pos.Scores[side-1] == 14 {
		g.pos.finish(side)
		return
	}
	g.pos.Turn = partyNext(side, len(g.parts))
}

func (g *beetleGame) act(pos *arcadePosition, side int, req arcadeRequest) string {
	if _, ok := classicIndex(pos, side, req, 1); !ok {
		return "请在自己的回合掷骰"
	}
	g.applyDie(side, rand.IntN(6)+1)
	return ""
}
