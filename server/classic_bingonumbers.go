package main

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
)

type bingoCard [25]int

type bingoNumbersGame struct {
	pos    *arcadePosition
	cards  []bingoCard
	bag    []int
	called [76]bool
	draws  int
	last   string
}

func newBingoCard() bingoCard {
	var card bingoCard
	for col := 0; col < 5; col++ {
		column := rand.Perm(15)
		for row := 0; row < 5; row++ {
			card[row*5+col] = col*15 + 1 + column[row]
		}
	}
	card[12] = 0 // The free square is always marked.
	return card
}

func init() {
	partyFactories["bingonumbers"] = func(_ string, n int, pos *arcadePosition) partyModule {
		g := &bingoNumbersGame{pos: pos, bag: rand.Perm(75)}
		g.called[0] = true
		for i := range g.bag {
			g.bag[i]++
		}
		seen := map[bingoCard]bool{}
		for len(g.cards) < n {
			c := newBingoCard()
			if !seen[c] {
				g.cards = append(g.cards, c)
				seen[c] = true
			}
		}
		return g
	}
}

func bingoLine(card bingoCard, called *[76]bool) bool {
	left, right := true, true
	for i := 0; i < 5; i++ {
		row, col := true, true
		for j := 0; j < 5; j++ {
			row = row && called[card[i*5+j]]
			col = col && called[card[j*5+i]]
		}
		if row || col {
			return true
		}
		left = left && called[card[i*5+i]]
		right = right && called[card[i*5+4-i]]
	}
	return left || right
}

func (g *bingoNumbersGame) snapshot(side int) any {
	message := "等待首次叫号"
	if g.draws > 0 {
		message = fmt.Sprintf("第 %d 次叫号 · 开出 %d", g.draws, g.bag[g.draws-1])
	}
	v := classicView{Text: message, Grid: 5, Board: []string{"B", "I", "N", "G", "O"}}
	if g.last != "" {
		v.Text += "\n" + g.last
	}
	if side > 0 && side <= len(g.cards) {
		for _, n := range g.cards[side-1] {
			label := strconv.Itoa(n)
			if n == 0 {
				label = "★ 免费"
			} else if g.called[n] {
				label = "✓ " + label
			}
			v.Board = append(v.Board, label)
		}
	}
	if g.pos.Status == "playing" && g.pos.Turn == side {
		v.Choices = []string{"从号码袋抽一球"}
	}
	return v
}

func (g *bingoNumbersGame) act(pos *arcadePosition, side int, req arcadeRequest) string {
	if _, ok := classicIndex(pos, side, req, 1); !ok {
		return "请在自己的回合抽取号码"
	}
	n := g.bag[g.draws]
	g.draws++
	g.called[n] = true
	var winners []string
	for i, c := range g.cards {
		if bingoLine(c, &g.called) {
			pos.Scores[i] = 1
			winners = append(winners, fmt.Sprintf("玩家 %d", i+1))
		}
	}
	if len(winners) > 0 {
		g.last = strings.Join(winners, "、") + " 完成宾果连线。"
		partyFinishScores(pos)
	} else {
		pos.Turn = partyNext(side, len(g.cards))
	}
	return ""
}
