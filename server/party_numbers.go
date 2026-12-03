package main

import (
	"fmt"
	"math/rand/v2"
)

func newNumberParty(game string, players int, _ *arcadePosition) partyModule {
	switch game {
	case "numberbomb":
		return &numberBomb{
			secret: rand.IntN(100) + 1,
			view:   bombView{Round: 1, Rounds: players, Low: 1, High: 100},
		}
	case "nim":
		return &nimParty{view: nimView{Heaps: [4]int{1, 3, 5, 7}}}
	case "shutbox":
		return &shutBox{view: boxView{Open: allBoxTiles}}
	}
	return nil
}

type bombView struct {
	Low      int    `json:"low"`
	High     int    `json:"high"`
	Round    int    `json:"round"`
	Rounds   int    `json:"rounds"`
	Revealed int    `json:"revealed,omitempty"` // Most recently detonated bomb.
	HitSide  int    `json:"hitSide,omitempty"`
	Last     string `json:"last,omitempty"`
}

type numberBomb struct {
	secret int
	view   bombView
}

func (b *numberBomb) snapshot(_ int) any { return b.view }

func (b *numberBomb) act(pos *arcadePosition, side int, req arcadeRequest) string {
	v := &b.view
	if req.Choice != "guess" || req.X == nil || *req.X < v.Low || *req.X > v.High {
		return fmt.Sprintf("请输入 %d 到 %d 之间的整数", v.Low, v.High)
	}
	guess := *req.X
	if guess != b.secret {
		hint := "偏大"
		if guess < b.secret {
			hint = "偏小"
			v.Low = guess + 1
		} else {
			v.High = guess - 1
		}
		v.Last = fmt.Sprintf("玩家 %d 猜了 %d，%s。", side, guess, hint)
		pos.Turn = partyNext(side, v.Rounds)
		return ""
	}

	v.Revealed, v.HitSide, v.Last = guess, side, ""
	for i := range pos.Scores {
		if i != side-1 {
			pos.Scores[i]++
		}
	}
	if v.Round == v.Rounds {
		partyFinishScores(pos)
		return ""
	}
	v.Round++
	v.Low, v.High = 1, 100
	b.secret = rand.IntN(100) + 1
	pos.Turn = v.Round // Each seat starts exactly one round.
	return ""
}

type nimView struct {
	Heaps [4]int `json:"heaps"`
	Last  string `json:"last,omitempty"`
}

type nimParty struct{ view nimView }

func (n *nimParty) snapshot(_ int) any { return n.view }

func (n *nimParty) act(pos *arcadePosition, side int, req arcadeRequest) string {
	if req.Choice != "take" || req.X == nil || req.Y == nil || *req.X < 0 || *req.X >= len(n.view.Heaps) {
		return "请选择一堆石子和要取的数量"
	}
	heap, count := *req.X, *req.Y
	if count < 1 || count > n.view.Heaps[heap] {
		return "取石数量须在 1 和本堆剩余数量之间"
	}
	n.view.Heaps[heap] -= count
	n.view.Last = fmt.Sprintf("玩家 %d 从第 %d 堆取走了 %d 颗。", side, heap+1, count)
	if n.view.Heaps == [4]int{} {
		pos.Scores[side-1] = 1
		pos.finish(side)
	} else {
		pos.Turn = partyNext(side, len(pos.Scores))
	}
	return ""
}

const allBoxTiles = 1<<9 - 1

type boxView struct {
	Open int    `json:"open"` // Bit 0 is tile 1.
	Dice [2]int `json:"dice"` // A zero second die denotes a single-die roll.
	Last string `json:"last,omitempty"`
}

type shutBox struct{ view boxView }

func (b *shutBox) snapshot(_ int) any { return b.view }

func boxTileSum(mask int) int {
	total := 0
	for tile := 1; mask > 0; tile++ {
		if mask&1 != 0 {
			total += tile
		}
		mask >>= 1
	}
	return total
}

func (b *shutBox) act(pos *arcadePosition, side int, req arcadeRequest) string {
	v := &b.view
	switch req.Choice {
	case "roll":
		if v.Dice[0] != 0 {
			return "请先根据点数关门"
		}
		dice := [2]int{rand.IntN(6) + 1, 0}
		if v.Open>>6 != 0 {
			dice[1] = rand.IntN(6) + 1
		}
		b.resolveRoll(pos, side, dice)
	case "close":
		if v.Dice[0] == 0 {
			return "请先掷骰"
		}
		if req.X == nil || *req.X <= 0 || *req.X&v.Open != *req.X {
			return "请选择尚未关闭的门牌"
		}
		points := v.Dice[0] + v.Dice[1]
		if boxTileSum(*req.X) != points {
			return fmt.Sprintf("所选门牌之和须为 %d", points)
		}
		v.Open &^= *req.X
		v.Dice = [2]int{}
		pos.Scores[side-1] += points
		v.Last = fmt.Sprintf("玩家 %d 关门获得 %d 分。", side, points)
		if v.Open == 0 {
			v.Last = fmt.Sprintf("玩家 %d 关上了全部门牌，得到满分 45 分。", side)
			b.finishSeat(pos, side)
		}
	default:
		return "请选择掷骰或关门"
	}
	return ""
}

func (b *shutBox) resolveRoll(pos *arcadePosition, side int, dice [2]int) {
	v := &b.view
	v.Dice = dice
	target := dice[0] + dice[1]
	// Enumerate only subsets of the currently open tiles.
	for mask := v.Open; mask != 0; mask = (mask - 1) & v.Open {
		if boxTileSum(mask) == target {
			return
		}
	}
	v.Last = fmt.Sprintf("玩家 %d 掷出 %d 点，无门可关，本轮得 %d 分。", side, target, pos.Scores[side-1])
	b.finishSeat(pos, side)
}

func (b *shutBox) finishSeat(pos *arcadePosition, side int) {
	if side == len(pos.Scores) {
		partyFinishScores(pos)
		return
	}
	pos.Turn = side + 1
	b.view.Open = allBoxTiles
	b.view.Dice = [2]int{}
}
