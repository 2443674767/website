package main

import "fmt"

var handSigns = [...]string{"石头", "剪刀", "布"}

func init() {
	partyFactories["rps"] = func(_ string, n int, pos *arcadePosition) partyModule {
		return &handGame{pos: pos, signs: make([]int, n), round: 1}
	}
}

type handGame struct {
	pos   *arcadePosition
	signs []int
	round int
	last  []string
}

func (g *handGame) snapshot(side int) any {
	v := classicView{Text: fmt.Sprintf("第 %d / 5 轮，所有人选好后一起亮拳。", g.round), Board: g.last}
	if g.pos.Status == "playing" && g.pos.Turn == side {
		v.Choices = handSigns[:]
	} else if g.pos.Status == "playing" && side >= 1 && side < g.pos.Turn {
		v.Text += "你已选：" + handSigns[g.signs[side-1]] + "。"
	}
	if g.pos.Status != "playing" {
		v.Text = "五轮结束，最后一轮亮拳结果如下。"
	}
	return v
}

func (g *handGame) act(p *arcadePosition, side int, req arcadeRequest) string {
	sign, ok := classicIndex(p, side, req, len(handSigns))
	if !ok {
		return "请在自己的回合选择手势"
	}
	g.signs[side-1] = sign
	if side < len(g.signs) {
		p.Turn++
		return ""
	}
	g.last = nil
	for i, a := range g.signs {
		points := 0
		for _, b := range g.signs {
			if (a+1)%3 == b {
				points++
			}
		}
		p.Scores[i] += points
		g.last = append(g.last, fmt.Sprintf("玩家 %d · %s · +%d", i+1, handSigns[a], points))
	}
	if g.round == 5 {
		partyFinishScores(p)
	} else {
		g.round++
		p.Turn = 1
	}
	return ""
}
