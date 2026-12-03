package puzzles

import (
	"fmt"
	"math/rand"
)

func init() { Factories["minesweeper"] = newMinesweeper }

type minesweeperGame struct {
	difficulty                  difficulty
	mines                       int
	seed                        uint32
	mine, open, flag            [64]bool
	started, marking, done, won bool
	flags, cleared, moves       int
}

func newMinesweeper(seed uint32) Game { return &minesweeperGame{seed: seed, mines: 10} }

func mineNeighbors(i int) []int {
	var neighbors []int
	x, y := i%8, i/8
	for row := max(0, y-1); row <= min(7, y+1); row++ {
		for col := max(0, x-1); col <= min(7, x+1); col++ {
			if j := row*8 + col; j != i {
				neighbors = append(neighbors, j)
			}
		}
	}
	return neighbors
}

func (g *minesweeperGame) placeMines(first int) {
	var safe [64]bool
	safe[first] = true
	for _, i := range mineNeighbors(first) {
		safe[i] = true
	}
	rng := rand.New(rand.NewSource(int64(g.seed)))
	count := 0
	for _, i := range rng.Perm(64) {
		if safe[i] {
			continue
		}
		g.mine[i] = true
		count++
		if count == g.mines {
			break
		}
	}
	g.started = true
}

func (g *minesweeperGame) adjacentMines(i int) int {
	count := 0
	for _, other := range mineNeighbors(i) {
		if g.mine[other] {
			count++
		}
	}
	return count
}

func (g *minesweeperGame) Move(action int) bool {
	if g.done || action < 0 || action > 64 {
		return false
	}
	if action == 64 {
		g.marking = !g.marking
		return true
	}
	if g.open[action] {
		return false
	}
	if g.marking {
		if g.flag[action] {
			g.flags--
		} else if g.flags < g.mines {
			g.flags++
		} else {
			return false
		}
		g.flag[action] = !g.flag[action]
		g.moves++
		return true
	}
	if g.flag[action] {
		return false
	}
	if !g.started {
		g.placeMines(action)
	}
	g.moves++
	g.open[action] = true
	if g.mine[action] {
		g.done = true
		return true
	}
	queue := []int{action}
	for j := 0; j < len(queue); j++ {
		if g.adjacentMines(queue[j]) != 0 {
			continue
		}
		for _, next := range mineNeighbors(queue[j]) {
			if !g.open[next] && !g.flag[next] {
				g.open[next] = true
				queue = append(queue, next)
			}
		}
	}
	g.cleared += len(queue)
	if g.cleared == len(g.open)-g.mines {
		g.done, g.won = true, true
	}
	return true
}

func (g *minesweeperGame) View() View {
	v := View{Steps: g.moves, Cols: 8, Done: g.done, Won: g.won}
	mode, toggle := "探查", "切换到标旗"
	if g.marking {
		mode, toggle = "标旗", "切换到探查"
	}
	v.Message = fmt.Sprintf("%s模式 · 已标 %d / %d 面旗 · 安全格 %d / %d", mode, g.flags, g.mines, g.cleared, len(g.open)-g.mines)
	if g.done {
		if g.won {
			v.Score = g.difficulty.score(max(1, 1000-5*g.moves))
			v.Message = fmt.Sprintf("已清空雷区！共操作 %d 次，获得 %d 分。", g.moves, v.Score)
		} else {
			v.Message = "踩到了雷，本局结束。所有雷位已标出。"
		}
	} else {
		v.Actions = []Action{{ID: 64, Text: toggle, Key: "f"}}
	}
	for i := range g.open {
		c := Cell{Text: "□", Kind: "covered", Label: "未开格", Action: i, Active: !g.done && !g.open[i] && (g.marking && (g.flag[i] || g.flags < g.mines) || !g.marking && !g.flag[i])}
		switch {
		case g.done && g.mine[i]:
			c.Text, c.Kind, c.Label = "✹", "danger", "雷"
		case g.done && g.flag[i] && !g.mine[i]:
			c.Text, c.Kind, c.Label = "×", "danger", "误标"
		case g.flag[i]:
			c.Text, c.Kind, c.Label = "⚑", "marked", "旗子"
		case g.open[i]:
			n := g.adjacentMines(i)
			c.Text, c.Kind, c.Label = "·", "open", "周围无雷"
			if n > 0 {
				c.Text, c.Label = fmt.Sprint(n), fmt.Sprintf("周围 %d 颗雷", n)
			}
		}
		c.Label = fmt.Sprintf("%c%d，%s", 'A'+i%8, 1+i/8, c.Label)
		v.Cells = append(v.Cells, c)
	}
	return v
}
