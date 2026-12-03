package puzzles

import (
	"fmt"
	"math/bits"
	"math/rand"
)

func init() { Factories["lightsout"] = newLightsOut }

type lightsGame struct {
	lit       uint32
	presses   int
	done, won bool
}

func lightCross(i int) uint32 {
	mask := uint32(1) << i
	if i%5 > 0 {
		mask |= 1 << (i - 1)
	}
	if i%5 < 4 {
		mask |= 1 << (i + 1)
	}
	if i >= 5 {
		mask |= 1 << (i - 5)
	}
	if i < 20 {
		mask |= 1 << (i + 5)
	}
	return mask
}

func newLightsOut(seed uint32) Game {
	// Scramble from the all-off board. Pressing the same cells again solves it.
	g := &lightsGame{}
	mask := rand.New(rand.NewSource(int64(seed))).Uint32() & ((1 << 25) - 1)
	for i := 0; i < 25; i++ {
		if mask&(1<<i) != 0 {
			g.lit ^= lightCross(i)
		}
	}
	if g.lit == 0 {
		g.lit = lightCross(12)
	}
	return g
}

func (g *lightsGame) Move(i int) bool {
	if g.done || i < 0 || i >= 25 {
		return false
	}
	g.lit ^= lightCross(i)
	g.presses++
	g.won = g.lit == 0
	g.done = g.won || g.presses == 45
	return true
}

func (g *lightsGame) View() View {
	v := View{Cols: 5, Done: g.done, Won: g.won}
	v.Message = fmt.Sprintf("亮灯 %d / 25 · 剩余 %d 次按动", bits.OnesCount32(g.lit), 45-g.presses)
	if g.done {
		if g.won {
			v.Score = 600 - 8*g.presses
			v.Message = fmt.Sprintf("所有灯都熄灭了！用了 %d 步，获得 %d 分。", g.presses, v.Score)
		} else {
			v.Message = "45 步已用完，还有灯亮着，本局结束。"
		}
	}
	for i := 0; i < 25; i++ {
		c := Cell{Text: "○", Kind: "off", Label: "熄灭", Action: i, Active: !g.done}
		if g.lit&(1<<i) != 0 {
			c.Text, c.Kind, c.Label = "●", "lit", "亮着"
		}
		c.Label = fmt.Sprintf("%c%d，%s", 'A'+i%5, 1+i/5, c.Label)
		v.Cells = append(v.Cells, c)
	}
	return v
}
