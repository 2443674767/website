package puzzles

import (
	"fmt"
	"math/rand/v2"
)

type mazeGame struct {
	difficulty                difficulty
	width                     int
	dirs                      [4]int
	open, visited             []bool
	at, exit, steps, shortest int
}

func init() {
	Factories["maze"] = func(seed uint32) Game {
		return newMaze(seed, 11, "")
	}
}

func newMaze(seed uint32, width int, d difficulty) *mazeGame {
	g := &mazeGame{at: width + 1, width: width, difficulty: d, dirs: [4]int{-width, width, -1, 1}, open: make([]bool, width*width), visited: make([]bool, width*width)}
	rng := rand.New(rand.NewPCG(uint64(seed), 42307))
	// A randomized depth-first tree connects all rooms. In a tree the
	// generation distance is the unique route length from the entrance.
	var carve func(int, int)
	carve = func(at, distance int) {
		g.open[at] = true
		if distance > g.shortest {
			g.shortest = distance
			g.exit = at
		}
		order := g.dirs
		rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		for _, d := range order {
			mid := at + d
			next := mid + d
			if mid%g.width == 0 || mid%g.width == g.width-1 || mid/g.width == 0 || mid/g.width == g.width-1 || g.open[next] {
				continue
			}
			g.open[mid] = true
			carve(next, distance+2)
		}
	}
	carve(g.at, 0)
	g.visited[g.at] = true
	return g
}
func (g *mazeGame) Move(action int) bool {
	if g.at == g.exit {
		return false
	}
	if action == 4 {
		if g.steps == 0 {
			return false
		}
		g.at = g.width + 1
		g.steps = 0
		clear(g.visited)
		g.visited[g.at] = true
		return true
	}
	if action < 0 || action >= 4 {
		return false
	}
	next := g.at + g.dirs[action]
	if !g.open[next] {
		return false
	}
	g.at = next
	g.visited[next] = true
	g.steps++
	return true
}
func (g *mazeGame) View() View {
	v := View{Steps: g.steps, Cols: g.width, Done: g.at == g.exit, Message: fmt.Sprintf("已走 %d 步 · 走到「出」即可通关。", g.steps)}
	v.Won = v.Done
	if v.Done {
		v.Score = g.difficulty.score(max(1, 1000-5*(g.steps-g.shortest)))
		v.Message = fmt.Sprintf("到达出口，走了 %d 步，最短路线为 %d 步。", g.steps, g.shortest)
	}
	names := []string{"上", "下", "左", "右"}
	keys := []string{"ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight"}
	for at, open := range g.open {
		cell := Cell{Kind: "floor", Label: "通道"}
		switch {
		case !open:
			cell = Cell{Kind: "wall", Text: "■", Label: "墙"}
		case at == g.at:
			cell = Cell{Kind: "player", Text: "人", Label: "当前位置"}
		case at == g.exit:
			cell = Cell{Kind: "goal", Text: "出", Label: "出口"}
		case g.visited[at]:
			cell = Cell{Kind: "visited", Text: "·", Label: "已走通道"}
		}
		if open && !v.Done {
			for dir, d := range g.dirs {
				if g.at+d == at {
					cell.Active = true
					cell.Action = dir
					cell.Label += "，向" + names[dir] + "移动"
				}
			}
		}
		v.Cells = append(v.Cells, cell)
	}
	if !v.Done {
		for dir, d := range g.dirs {
			if g.open[g.at+d] {
				v.Actions = append(v.Actions, Action{Text: "向" + names[dir], ID: dir, Key: keys[dir]})
			}
		}
		if g.steps > 0 {
			v.Actions = append(v.Actions, Action{Text: "重走本图", ID: 4})
		}
	}
	return v
}
