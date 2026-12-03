package puzzles

import "fmt"

// Each 6×6 template has twelve given cells and a unique completion.
var takuzuPuzzles = [...]string{
	"1..1.......11....0100..1..0..0....0.",
	".1.......0.1.1....1..1.11.1....11.0.",
	"10....1.0.1...0..1..11..0.......1.1.",
	"...0.0.1.1..00.1...1.....0..1.1..0..",
	"1...1.00..0..00.0.........1..110....",
}

type takuzuGame struct {
	cells              [36]byte
	fixed              [36]bool
	pen                byte
	corrections, edits int
	done               bool
}

func init() {
	Factories["takuzu"] = func(seed uint32) Game {
		g := &takuzuGame{pen: '0'}
		template := takuzuPuzzles[seed%uint32(len(takuzuPuzzles))]
		form := seed / uint32(len(takuzuPuzzles))
		for i := range g.cells {
			row, col := i/6, i%6
			if form&1 != 0 {
				row = 5 - row
			}
			if form&2 != 0 {
				col = 5 - col
			}
			if form&4 != 0 {
				row, col = col, row
			}
			n := template[row*6+col]
			if form&8 != 0 && n != '.' {
				if n == '0' {
					n = '1'
				} else {
					n = '0'
				}
			}
			g.cells[i] = n
			g.fixed[i] = n != '.'
		}
		return g
	}
}

func takuzuErrors(board [36]byte) [36]bool {
	var bad [36]bool
	for axis := 0; axis < 2; axis++ {
		var lines [6][6]int
		seen := map[[6]byte]int{}
		for line := 0; line < 6; line++ {
			var digits [6]byte
			var counts [2]int
			for i := 0; i < 6; i++ {
				idx := line*6 + i
				if axis == 1 {
					idx = i*6 + line
				}
				lines[line][i] = idx
				d := board[idx]
				digits[i] = d
				if d == '.' {
					continue
				}
				counts[d-'0']++
				if i >= 2 && d == digits[i-1] && d == digits[i-2] {
					for j := i - 2; j <= i; j++ {
						bad[lines[line][j]] = true
					}
				}
			}
			for i, d := range digits {
				if d != '.' && counts[d-'0'] > 3 {
					bad[lines[line][i]] = true
				}
			}
			if counts[0]+counts[1] == 6 {
				if prior, ok := seen[digits]; ok {
					for i := 0; i < 6; i++ {
						bad[lines[prior][i]], bad[lines[line][i]] = true, true
					}
				}
				seen[digits] = line
			}
		}
	}
	return bad
}

func (g *takuzuGame) Move(action int) bool {
	if g.done || action < 0 || action > 38 {
		return false
	}
	if action >= 36 {
		pen := [3]byte{'0', '1', '.'}[action-36]
		if g.pen == pen {
			return false
		}
		g.pen = pen
		return true
	}
	if g.fixed[action] || g.cells[action] == g.pen {
		return false
	}
	if g.cells[action] != '.' {
		g.corrections++
	}
	g.edits++
	g.cells[action] = g.pen
	for _, cell := range g.cells {
		if cell == '.' {
			return true
		}
	}
	g.done = takuzuErrors(g.cells) == [36]bool{}
	return true
}

func (g *takuzuGame) View() View {
	v := View{Steps: g.edits, Cols: 6, Done: g.done, Won: g.done}
	bad := takuzuErrors(g.cells)
	filled := 0
	for i, cell := range g.cells {
		text, kind, label := "·", "empty", "空格"
		if cell != '.' {
			text, kind, label = string(cell), "filled", string(cell)
			filled++
		}
		if g.fixed[i] {
			kind = "fixed"
			label += "，题目给定"
		}
		if bad[i] {
			kind = "error"
			text += "!"
			label += "，与规则冲突"
		}
		v.Cells = append(v.Cells, Cell{Text: text, Kind: kind, Label: fmt.Sprintf("第 %d 行第 %d 列，%s", i/6+1, i%6+1, label), Action: i, Active: !g.done && !g.fixed[i] && cell != g.pen})
	}
	if g.done {
		v.Score = max(1, 1000-15*g.corrections)
		v.Message = fmt.Sprintf("棋盘完成！共改写 %d 次，获得 %d 分。", g.corrections, v.Score)
		return v
	}
	selected := string(g.pen)
	if g.pen == '.' {
		selected = "擦除"
	}
	v.Message = fmt.Sprintf("当前工具：%s · 已填 %d / 36 格", selected, filled)
	if bad != [36]bool{} {
		v.Message += " · 标有 ! 的格子有冲突"
	}
	for i, tool := range []byte{'0', '1', '.'} {
		if tool != g.pen {
			v.Actions = append(v.Actions, Action{ID: 36 + i, Text: [3]string{"填写 0", "填写 1", "擦除"}[i], Key: [3]string{"0", "1", "Backspace"}[i]})
		}
	}
	return v
}
