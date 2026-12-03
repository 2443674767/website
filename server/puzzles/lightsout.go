package puzzles

import (
	"fmt"
	"math/bits"
	"math/rand"
)

func init() { Factories["lightsout"] = newLightsOut }

type lightsGame struct {
	difficulty   difficulty
	width, limit int
	lit          uint32
	presses      int
	done, won    bool
}

func lightCross(i, width int) uint32 {
	mask := uint32(1) << i
	if i%width > 0 {
		mask |= 1 << (i - 1)
	}
	if i%width < width-1 {
		mask |= 1 << (i + 1)
	}
	if i >= width {
		mask |= 1 << (i - width)
	}
	if i < width*(width-1) {
		mask |= 1 << (i + width)
	}
	return mask
}

func newLightsOut(seed uint32) Game { return newLights(seed, 5, 45, "") }

func newLights(seed uint32, width, limit int, d difficulty) *lightsGame {
	// Scramble from the all-off board. Pressing the same cells again solves it.
	g := &lightsGame{width: width, limit: limit, difficulty: d}
	mask := rand.New(rand.NewSource(int64(seed))).Uint32() & ((1 << (width * width)) - 1)
	for i := 0; i < g.width*g.width; i++ {
		if mask&(1<<i) != 0 {
			g.lit ^= lightCross(i, g.width)
		}
	}
	if g.lit == 0 {
		g.lit = lightCross(width*width/2, width)
	}
	return g
}

func (g *lightsGame) Move(i int) bool {
	if g.done || i < 0 || i >= g.width*g.width {
		return false
	}
	g.lit ^= lightCross(i, g.width)
	g.presses++
	g.won = g.lit == 0
	g.done = g.won || g.presses == g.limit
	return true
}

func (g *lightsGame) View() View {
	v := View{Steps: g.presses, Cols: g.width, Done: g.done, Won: g.won}
	v.Message = fmt.Sprintf("亮灯 %d / %d · 剩余 %d 次按动", bits.OnesCount32(g.lit), g.width*g.width, g.limit-g.presses)
	if g.done {
		if g.won {
			v.Score = g.difficulty.score(600 - 8*g.presses)
			v.Message = fmt.Sprintf("所有灯都熄灭了！用了 %d 步，获得 %d 分。", g.presses, v.Score)
		} else {
			v.Message = fmt.Sprintf("%d 步已用完，还有灯亮着，本局结束。", g.limit)
		}
	}
	for i := 0; i < g.width*g.width; i++ {
		c := Cell{Text: "○", Kind: "off", Label: "熄灭", Action: i, Active: !g.done}
		if g.lit&(1<<i) != 0 {
			c.Text, c.Kind, c.Label = "●", "lit", "亮着"
		}
		c.Label = fmt.Sprintf("%c%d，%s", 'A'+i%g.width, 1+i/g.width, c.Label)
		v.Cells = append(v.Cells, c)
	}
	return v
}
