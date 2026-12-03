package main

import (
	"fmt"
	"strings"
)

type higherLowerGame struct {
	pos     *arcadePosition
	deck    []int
	current int
	round   int
	shown   []string
	last    string
}

func init() {
	partyFactories["higherlower"] = func(_ string, _ int, pos *arcadePosition) partyModule {
		deck := classicDeck()
		return &higherLowerGame{pos: pos, round: 1, current: deck[0], deck: deck[1:], shown: []string{classicCardName(deck[0])}}
	}
}

func (g *higherLowerGame) snapshot(side int) any {
	v := classicView{Text: fmt.Sprintf("第 %d / 5 轮 · 明牌 %s", g.round, classicCardName(g.current)), Board: []string{"已亮出的牌：" + strings.Join(g.shown, "、")}}
	if g.last != "" {
		v.Board = append(v.Board, g.last)
	}
	if g.pos.Status == "playing" && side == g.pos.Turn {
		v.Choices = []string{"下一张更大", "下一张更小"}
	}
	return v
}

func (g *higherLowerGame) act(pos *arcadePosition, side int, req arcadeRequest) string {
	i, ok := classicIndex(pos, side, req, 2)
	if !ok {
		return "请选择下一张牌更大或更小"
	}
	next := g.deck[0]
	diff := next%13 - g.current%13
	result := "猜错"
	if diff == 0 {
		result = "同点，未得分"
	} else if (i == 0 && diff > 0) || (i == 1 && diff < 0) {
		pos.Scores[side-1]++
		result = "猜中，得 1 分"
	}
	g.last = fmt.Sprintf("玩家 %d 从 %s 翻到 %s，%s。", side, classicCardName(g.current), classicCardName(next), result)
	g.shown = append(g.shown, classicCardName(next))
	g.current, g.deck = next, g.deck[1:]
	if side == len(pos.Scores) {
		if g.round == 5 {
			partyFinishScores(pos)
			return ""
		}
		g.round++
	}
	pos.Turn = partyNext(side, len(pos.Scores))
	return ""
}
