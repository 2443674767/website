package puzzles

import (
	"fmt"
	"math/bits"
	"math/rand"
)

func init() { Factories["sudoku"] = newSudoku }

type sudokuGame struct {
	board, answer           [81]uint8
	given                   [81]bool
	selected, blanks, edits int
	done, won               bool
}

func sudokuAxis(r *rand.Rand) []int {
	var order []int
	for _, group := range r.Perm(3) {
		for _, n := range r.Perm(3) {
			order = append(order, 3*group+n)
		}
	}
	return order
}

// Digit, band, stack, row and column permutations preserve a complete Sudoku.
func newSudoku(seed uint32) Game {
	r := rand.New(rand.NewSource(int64(seed)))
	g := &sudokuGame{selected: -1}
	rows, cols, digits := sudokuAxis(r), sudokuAxis(r), r.Perm(9)
	for y, row := range rows {
		for x, col := range cols {
			g.answer[y*9+x] = uint8(1 + digits[(row*3+row/3+col)%9])
		}
	}
	g.board = g.answer
	for _, i := range r.Perm(81) {
		g.board[i] = 0
		if sudokuSolutions(g.board, 2) != 1 {
			g.board[i] = g.answer[i]
			continue
		}
		g.blanks++
		if g.blanks == 43 {
			break
		}
	}
	for i, d := range g.board {
		g.given[i] = d != 0
		if d == 0 && g.selected < 0 {
			g.selected = i
		}
	}
	return g
}

func sudokuMask(board *[81]uint8, i int) uint16 {
	mask := uint16(0x3fe)
	row, col := i/9, i%9
	for k := 0; k < 9; k++ {
		for _, j := range [3]int{row*9 + k, k*9 + col, (row/3*3+k/3)*9 + col/3*3 + k%3} {
			if j != i {
				mask &^= 1 << board[j]
			}
		}
	}
	return mask
}

// Search the most constrained empty square and stop as soon as uniqueness fails.
func sudokuSolutions(board [81]uint8, limit int) int {
	best, least := -1, 10
	var options uint16
	for i, d := range board {
		if d != 0 {
			continue
		}
		mask := sudokuMask(&board, i)
		n := bits.OnesCount16(mask)
		if n == 0 {
			return 0
		}
		if n < least {
			best, least, options = i, n, mask
		}
	}
	if best < 0 {
		return 1
	}
	total := 0
	for options > 0 {
		d := uint8(bits.TrailingZeros16(options))
		options &= options - 1
		board[best] = d
		total += sudokuSolutions(board, limit-total)
		if total >= limit {
			break
		}
	}
	return total
}

func (g *sudokuGame) Move(action int) bool {
	if g.done || action < 0 || action > 91 {
		return false
	}
	if action < 81 {
		if g.given[action] || action == g.selected {
			return false
		}
		g.selected = action
		return true
	}
	if action == 91 {
		g.board = g.answer
		g.done = true
		return true
	}
	d := uint8(action - 81)
	if g.board[g.selected] == d {
		return false
	}
	if d != 0 && sudokuMask(&g.board, g.selected)&(1<<d) == 0 {
		return false
	}
	g.board[g.selected] = d
	g.edits++
	if g.board == g.answer {
		g.done, g.won = true, true
	}
	return true
}
func (g *sudokuGame) View() View {
	v := View{Steps: g.edits, Cols: 9, Done: g.done, Won: g.won}
	if g.done {
		if g.won {
			v.Score = max(1, 1000-8*(g.edits-g.blanks))
			v.Message = fmt.Sprintf("数独解开了！填数与擦除共 %d 次，获得 %d 分。", g.edits, v.Score)
		} else {
			v.Message = "已显示完整解答，本局结束。"
		}
	} else {
		v.Message = fmt.Sprintf("当前选中 %c%d。点击可填格，再选数字。", 'A'+g.selected%9, g.selected/9+1)
		options := sudokuMask(&g.board, g.selected)
		for d := 1; d <= 9; d++ {
			if options&(1<<d) != 0 && int(g.board[g.selected]) != d {
				v.Actions = append(v.Actions, Action{Text: fmt.Sprint(d), ID: 81 + d, Key: fmt.Sprint(d)})
			}
		}
		if g.board[g.selected] != 0 {
			v.Actions = append(v.Actions, Action{Text: "擦除", ID: 81, Key: "Backspace"})
		}
		v.Actions = append(v.Actions, Action{Text: "查看答案并结束本局", ID: 91})
	}
	for i, d := range g.board {
		c := Cell{Text: "·", Kind: "empty", Action: i, Active: !g.done && !g.given[i] && i != g.selected}
		if d != 0 {
			c.Text, c.Kind = fmt.Sprint(d), "filled"
		}
		if g.given[i] {
			c.Kind = "given"
		} else if i == g.selected && !g.done {
			c.Kind = "selected"
		}
		c.Label = fmt.Sprintf("%c%d，%s", 'A'+i%9, 1+i/9, c.Text)
		if g.given[i] {
			c.Label += "，题面数字"
		} else if c.Kind == "selected" {
			c.Label += "，已选中"
		}
		v.Cells = append(v.Cells, c)
	}
	return v
}
