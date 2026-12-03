package puzzles

import "fmt"

type hanoiGame struct {
	difficulty             difficulty
	disks, selected, moves int
	pegs                   [3][]int
}

func init() {
	Factories["hanoi"] = func(seed uint32) Game {
		return newHanoi(3+int(seed%3), "")
	}
}
func newHanoi(disks int, d difficulty) *hanoiGame {
	g := &hanoiGame{disks: disks, difficulty: d}
	g.reset()
	return g
}

func (g *hanoiGame) reset() {
	g.pegs = [3][]int{}
	g.moves = 0
	g.selected = -1
	for disk := g.disks; disk > 0; disk-- {
		g.pegs[0] = append(g.pegs[0], disk)
	}
}
func (g *hanoiGame) canSelect(peg int) bool {
	if peg < 0 || peg >= 3 {
		return false
	}
	if g.selected < 0 {
		return len(g.pegs[peg]) > 0
	}
	if g.selected == peg || len(g.pegs[peg]) == 0 {
		return true
	}
	source, target := g.pegs[g.selected], g.pegs[peg]
	return source[len(source)-1] < target[len(target)-1]
}
func (g *hanoiGame) Move(action int) bool {
	if len(g.pegs[2]) == g.disks {
		return false
	}
	if action == 3 {
		if g.moves == 0 && g.selected < 0 {
			return false
		}
		g.reset()
		return true
	}
	if !g.canSelect(action) {
		return false
	}
	switch {
	case g.selected < 0:
		g.selected = action
	case g.selected == action:
		g.selected = -1
	default:
		source := g.pegs[g.selected]
		g.pegs[action] = append(g.pegs[action], source[len(source)-1])
		g.pegs[g.selected] = source[:len(source)-1]
		g.selected = -1
		g.moves++
	}
	return true
}
func (g *hanoiGame) View() View {
	v := View{Steps: g.moves, Cols: 3, Done: len(g.pegs[2]) == g.disks}
	v.Won = v.Done
	optimal := (1 << g.disks) - 1
	v.Message = fmt.Sprintf("目标是右柱 · 已移动 %d 步 · 最短 %d 步。", g.moves, optimal)
	if v.Done {
		v.Score = g.difficulty.score(max(1, 1000-10*(g.moves-optimal)))
	} else if g.selected >= 0 {
		v.Message += fmt.Sprintf("已拿起第 %d 柱顶盘，选择落点。", g.selected+1)
	} else {
		v.Message += "先选择一根有盘的柱子。"
	}
	for level := g.disks - 1; level >= 0; level-- {
		for peg, tower := range g.pegs {
			cell := Cell{Text: "│", Label: fmt.Sprintf("第 %d 柱，空位", peg+1), Kind: "floor", Active: !v.Done && g.canSelect(peg), Action: peg}
			if level < len(tower) {
				n := tower[level]
				cell.Text = fmt.Sprintf("%d", n)
				cell.Label = fmt.Sprintf("第 %d 柱，%d 号圆盘", peg+1, n)
				cell.Kind = "piece"
				if peg == g.selected && level == len(tower)-1 {
					cell.Kind = "selected"
					cell.Text += " ●"
				}
			}
			v.Cells = append(v.Cells, cell)
		}
	}
	if !v.Done {
		for peg, name := range []string{"左柱", "中柱", "右柱"} {
			if g.canSelect(peg) {
				v.Actions = append(v.Actions, Action{Text: name, ID: peg, Key: fmt.Sprint(peg + 1)})
			}
		}
		if g.moves > 0 || g.selected >= 0 {
			v.Actions = append(v.Actions, Action{Text: "重开本局", ID: 3})
		}
	}
	return v
}
