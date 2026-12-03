package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
)

func init() { partyFactories["mastermind"] = newCodeGame }

var codeColors = [4]string{"红", "黄", "蓝", "绿"}

type codeGame struct {
	pos           *arcadePosition
	secret, guess [3]int
	filled        int
	history       []string
}

func newCodeGame(_ string, _ int, p *arcadePosition) partyModule {
	g := &codeGame{pos: p}
	for i := range g.secret {
		g.secret[i] = rand.IntN(len(codeColors))
	}
	return g
}
func colorClues(secret, guess [3]int) (int, int) {
	var missing, extra [4]int
	exact := 0
	for i, c := range secret {
		if c == guess[i] {
			exact++
		} else {
			missing[c]++
			extra[guess[i]]++
		}
	}
	near := 0
	for i := range missing {
		near += min(missing[i], extra[i])
	}
	return exact, near
}
func codePhrase(colors []int) string {
	var labels []string
	for _, c := range colors {
		labels = append(labels, codeColors[c])
	}
	return strings.Join(labels, " · ")
}
func (g *codeGame) snapshot(side int) any {
	v := classicView{Text: "每次提交三个颜色，可重复。", Board: slices.Clone(g.history)}
	if g.pos.Status != "playing" {
		v.Text = "本局密码：" + codePhrase(g.secret[:])
		return v
	}
	if g.pos.Turn == side {
		v.Text = fmt.Sprintf("选择第 %d 个颜色。", g.filled+1)
		if g.filled > 0 {
			v.Text += " 已选：" + codePhrase(g.guess[:g.filled])
		}
		v.Choices = append(v.Choices, codeColors[:]...)
	}
	return v
}
func (g *codeGame) act(p *arcadePosition, side int, req arcadeRequest) string {
	k, ok := classicIndex(p, side, req, 4)
	if !ok {
		return "请选择一种颜色"
	}
	g.guess[g.filled] = k
	g.filled++
	if g.filled < 3 {
		return ""
	}
	exact, near := colorClues(g.secret, g.guess)
	g.history = append(g.history, fmt.Sprintf("P%d · %s：%d 个全对，%d 个错位", side, codePhrase(g.guess[:]), exact, near))
	p.Scores[side-1] = max(p.Scores[side-1], 3*exact+near)
	g.filled = 0
	switch {
	case exact == 3:
		p.finish(side)
	case len(g.history) >= len(p.Scores)*6:
		partyFinishScores(p)
	default:
		p.Turn = partyNext(side, len(p.Scores))
	}
	return ""
}
