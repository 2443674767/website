package puzzles

import (
	"fmt"
	"math/bits"
)

type sokoFrame struct {
	at     int
	crates uint64
}
type sokoGame struct {
	board, initial sokoFrame
	walls, goals   uint64
	history        []sokoFrame
}

var sokoLevels = [][7]string{
	{"#######", "#  .  #", "#  $  #", "#     #", "# @$ .#", "#     #", "#######"},
	{"#######", "#.  # #", "# $   #", "#  @  #", "# # $ #", "#   . #", "#######"},
	{"#######", "#. .  #", "# $  ##", "#  $  #", "# # @ #", "#     #", "#######"},
}
var sokoDeltas = [4]int{-7, 7, -1, 1}

func init() {
	Factories["sokoban"] = func(seed uint32) Game {
		g := &sokoGame{}
		layout := sokoLevels[int(seed%uint32(len(sokoLevels)))]
		transform := seed / uint32(len(sokoLevels)) % 8
		for row, line := range layout {
			for col, tile := range line {
				x, y := col, row
				if transform >= 4 {
					x = 6 - x
				}
				for i := uint32(0); i < transform%4; i++ {
					x, y = 6-y, x
				}
				at := y*7 + x
				mask := uint64(1) << at
				switch tile {
				case '#':
					g.walls |= mask
				case '.':
					g.goals |= mask
				case '$':
					g.board.crates |= mask
				case '@':
					g.board.at = at
				}
			}
		}
		g.initial = g.board
		return g
	}
}
func (g *sokoGame) step(b sokoFrame, dir int) (sokoFrame, bool) {
	if dir < 0 || dir >= 4 {
		return b, false
	}
	delta := sokoDeltas[dir]
	next := b.at + delta
	bit := uint64(1) << next
	// Every layout has a solid outer ring, so the player never leaves the interior.
	if g.walls&bit != 0 {
		return b, false
	}
	if b.crates&bit != 0 {
		beyond := uint64(1) << (next + delta)
		if (g.walls|b.crates)&beyond != 0 {
			return b, false
		}
		b.crates = b.crates ^ bit | beyond
	}
	b.at = next
	return b, true
}
func (g *sokoGame) Move(action int) bool {
	if g.board.crates == g.goals {
		return false
	}
	switch action {
	case 4:
		if len(g.history) == 0 {
			return false
		}
		last := len(g.history) - 1
		g.board = g.history[last]
		g.history = g.history[:last]
		return true
	case 5:
		if len(g.history) == 0 {
			return false
		}
		g.board = g.initial
		g.history = nil
		return true
	}
	next, ok := g.step(g.board, action)
	if !ok {
		return false
	}
	g.history = append(g.history, g.board)
	g.board = next
	return true
}
func (g *sokoGame) View() View {
	reached := bits.OnesCount64(g.board.crates & g.goals)
	v := View{Steps: len(g.history), Cols: 7, Message: fmt.Sprintf("已就位 %d / %d 箱 · 已走 %d 步", reached, bits.OnesCount64(g.goals), len(g.history))}
	v.Won = g.board.crates == g.goals
	v.Done = v.Won
	if v.Won {
		v.Score = max(1, 1000-len(g.history))
	}
	names := []string{"上", "下", "左", "右"}
	keys := []string{"ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight"}
	for at := range 49 {
		bit := uint64(1) << at
		cell := Cell{Kind: "floor", Label: "地面"}
		switch {
		case g.walls&bit != 0:
			cell = Cell{Kind: "wall", Text: "■", Label: "墙"}
		case g.board.at == at:
			cell = Cell{Kind: "player", Text: "人", Label: "搬运工"}
			if g.goals&bit != 0 {
				cell.Label += "站在目标上"
			}
		case g.board.crates&bit != 0 && g.goals&bit != 0:
			cell = Cell{Kind: "success", Text: "✓", Label: "已就位的箱子"}
		case g.board.crates&bit != 0:
			cell = Cell{Kind: "box", Text: "箱", Label: "箱子"}
		case g.goals&bit != 0:
			cell = Cell{Kind: "goal", Text: "◎", Label: "目标"}
		}
		for dir, delta := range sokoDeltas {
			if !v.Done && g.board.at+delta == at {
				if _, ok := g.step(g.board, dir); ok {
					cell.Active = true
					cell.Action = dir
					cell.Label += "，向" + names[dir] + "移动"
				}
			}
		}
		v.Cells = append(v.Cells, cell)
	}
	if !v.Done {
		for i := range names {
			if _, ok := g.step(g.board, i); ok {
				v.Actions = append(v.Actions, Action{Text: "向" + names[i], ID: i, Key: keys[i]})
			}
		}
		if len(g.history) > 0 {
			v.Actions = append(v.Actions, Action{Text: "撤销一步", ID: 4, Key: "z"}, Action{Text: "重开本关", ID: 5})
		}
	}
	return v
}
