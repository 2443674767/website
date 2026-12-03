package puzzles

import (
	"fmt"
	"math/rand"
)

func init() { Factories["fifteen"] = newFifteen }

var fifteenGoal = [16]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 0}

type fifteenGame struct {
	tiles        [16]int
	blank, moves int
	done, won    bool
}

func fifteenAdjacent(i, j int) bool {
	if j < 0 || j >= 16 {
		return false
	}
	dx, dy := i%4-j%4, i/4-j/4
	return max(dx, -dx)+max(dy, -dy) == 1
}

func newFifteen(seed uint32) Game {
	r := rand.New(rand.NewSource(int64(seed)))
	g := &fifteenGame{tiles: fifteenGoal, blank: 15}
	last := -1
	// Every shuffle step is a legal slide. Reject direct reversals and
	// finish with several tiles out of place, even when the walk loops.
	for count := 0; ; count++ {
		if count >= 60 {
			misplaced := 0
			for i, n := range g.tiles {
				if n != 0 && n != fifteenGoal[i] {
					misplaced++
				}
			}
			if misplaced >= 7 {
				break
			}
		}
		var options []int
		for _, j := range []int{g.blank - 4, g.blank - 1, g.blank + 1, g.blank + 4} {
			if j != last && fifteenAdjacent(g.blank, j) {
				options = append(options, j)
			}
		}
		to := options[r.Intn(len(options))]
		last = g.blank
		g.tiles[g.blank], g.tiles[to] = g.tiles[to], 0
		g.blank = to
	}
	return g
}

func (g *fifteenGame) Move(i int) bool {
	if g.done || !fifteenAdjacent(g.blank, i) {
		return false
	}
	g.tiles[g.blank], g.tiles[i] = g.tiles[i], 0
	g.blank = i
	g.moves++
	g.won = g.tiles == fifteenGoal
	g.done = g.won || g.moves == 300
	return true
}
func (g *fifteenGame) View() View {
	v := View{Steps: g.moves, Cols: 4, Done: g.done, Won: g.won, Message: fmt.Sprintf("已移动 %d / 300 步。让空格回到右下角。", g.moves)}
	if g.done {
		if g.won {
			v.Score = 2000 - 5*g.moves
			v.Message = fmt.Sprintf("数字归位！共滑动 %d 步，获得 %d 分。", g.moves, v.Score)
		} else {
			v.Message = "300 步已用完，本局结束。"
		}
	}
	for i, n := range g.tiles {
		c := Cell{Text: fmt.Sprint(n), Kind: "tile", Label: fmt.Sprintf("数字 %d", n), Action: i, Active: !g.done && fifteenAdjacent(g.blank, i)}
		if n == 0 {
			c.Text, c.Kind, c.Label = "·", "empty", "空格"
		}
		v.Cells = append(v.Cells, c)
	}
	if !g.done {
		for _, d := range []struct {
			offset     int
			key, label string
		}{
			{-4, "ArrowUp", "空格向上"}, {4, "ArrowDown", "空格向下"}, {-1, "ArrowLeft", "空格向左"}, {1, "ArrowRight", "空格向右"},
		} {
			i := g.blank + d.offset
			if fifteenAdjacent(g.blank, i) {
				v.Actions = append(v.Actions, Action{Text: d.label, Key: d.key, ID: i})
			}
		}
	}
	return v
}
