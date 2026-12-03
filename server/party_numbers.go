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
