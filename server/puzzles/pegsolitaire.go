package puzzles

import (
	"fmt"
	"math/bits"
	"math/rand/v2"
)

type pegJump struct{ from, over, to int }

func (j pegJump) mask() uint64 { return uint64(1)<<j.from | uint64(1)<<j.over | uint64(1)<<j.to }
func (j pegJump) canJump(board uint64) bool {
	return board&j.mask() == (uint64(1)<<j.from | uint64(1)<<j.over)
}
func pegHole(x, y int) bool {
	return x >= 0 && x < 7 && y >= 0 && y < 7 && (x >= 2 && x <= 4 || y >= 2 && y <= 4)
}

var pegLines = func() []pegJump {
	var lines []pegJump
	for y := range 7 {
		for x := range 7 {
			if pegHole(x, y) {
				for _, d := range [][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
					dx, dy := d[0], d[1]
					if pegHole(x+dx, y+dy) && pegHole(x+2*dx, y+2*dy) {
						lines = append(lines, pegJump{y*7 + x, (y+dy)*7 + x + dx, (y+2*dy)*7 + x + 2*dx})
					}
				}
			}
		}
	}
	return lines
}()

type pegGame struct {
	board, initial  uint64
	selected, undos int
	history         []uint64
}

func init() {
	Factories["pegsolitaire"] = func(seed uint32) Game {
		rng := rand.New(rand.NewPCG(uint64(seed), 3027))
		// Reversing legal jumps from the exact winning state guarantees a solution.
		var expand func(uint64, int) (uint64, bool)
		expand = func(board uint64, remaining int) (uint64, bool) {
			if remaining == 0 {
				return board, true
			}
			var options []pegJump
			for _, j := range pegLines {
				if board&j.mask() == uint64(1)<<j.to {
					options = append(options, j)
				}
			}
			rng.Shuffle(len(options), func(i, j int) { options[i], options[j] = options[j], options[i] })
			for _, j := range options {
				if out, ok := expand(board^j.mask(), remaining-1); ok {
					return out, true
				}
			}
			return 0, false
		}
		board, _ := expand(uint64(1)<<24, 8+int(seed%5))
		return &pegGame{board: board, initial: board, selected: -1}
	}
}
func (g *pegGame) canSelect(at int) bool {
	for _, j := range pegLines {
		if j.from == at && j.canJump(g.board) {
			return true
		}
	}
	return false
}
func (g *pegGame) destination(at int) (pegJump, bool) {
	for _, j := range pegLines {
		if j.from == g.selected && j.to == at && j.canJump(g.board) {
			return j, true
		}
	}
	return pegJump{}, false
}
func (g *pegGame) Move(action int) bool {
	if g.board == uint64(1)<<24 {
		return false
	}
	switch action {
	case 49:
		if len(g.history) == 0 {
			return false
		}
		last := len(g.history) - 1
		g.board = g.history[last]
		g.history = g.history[:last]
		g.selected = -1
		g.undos++
		return true
	case 50:
		if len(g.history) == 0 && g.selected < 0 {
			return false
		}
		g.board = g.initial
		g.selected = -1
		g.history = nil
		g.undos = 0
		return true
	}
	if action < 0 || action >= 49 {
		return false
	}
	if action == g.selected {
		g.selected = -1
		return true
	}
	if j, ok := g.destination(action); ok {
		g.history = append(g.history, g.board)
		g.board ^= j.mask()
		g.selected = -1
		return true
	}
	if !g.canSelect(action) {
		return false
	}
	g.selected = action
	return true
}
func (g *pegGame) View() View {
	v := View{Steps: len(g.history), Cols: 7, Done: g.board == uint64(1)<<24}
	v.Won = v.Done
	v.Message = fmt.Sprintf("余 %d 枚棋子 · 目标是中心仅留一子。", bits.OnesCount64(g.board))
	if v.Done {
		v.Score = max(1, 1000-20*g.undos)
		v.Message = "中心留下了最后一枚棋子。"
	}
	available := false
	for at := range 49 {
		cell := Cell{Kind: "void"}
		x, y := at%7, at/7
		if pegHole(x, y) {
			cell = Cell{Text: "·", Kind: "floor", Label: fmt.Sprintf("第 %d 行第 %d 列，空孔", y+1, x+1), Action: at}
			if at == 24 {
				cell.Kind = "goal"
				cell.Text = "◎"
				cell.Label += "，中心"
			}
			if g.board&(uint64(1)<<at) != 0 {
				cell.Kind = "piece"
				cell.Text = "●"
				cell.Label = fmt.Sprintf("第 %d 行第 %d 列，棋子", y+1, x+1)
			}
			if !v.Done {
				if g.canSelect(at) {
					cell.Active = true
					available = true
				}
				if _, ok := g.destination(at); ok {
					cell.Active = true
					cell.Text = "＋"
					cell.Kind = "goal"
					cell.Label += "，可落子"
				}
				if g.selected == at {
					cell.Kind = "selected"
					cell.Text = "◉"
				}
			}
		}
		v.Cells = append(v.Cells, cell)
	}
	if !v.Done {
		if !available {
			v.Message += "暂无合法跳跃，可以撤销或重开。"
		} else if g.selected < 0 {
			v.Message += "请选择能跳跃的棋子。"
		} else {
			v.Message += "选择标有 ＋ 的落点。"
		}
		if len(g.history) > 0 {
			v.Actions = append(v.Actions, Action{Text: "撤销跳跃", ID: 49, Key: "z"})
		}
		if len(g.history) > 0 || g.selected >= 0 {
			v.Actions = append(v.Actions, Action{Text: "重开本局", ID: 50})
		}
	}
	return v
}
