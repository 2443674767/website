package puzzles

import (
	"fmt"
	"strings"
)

var nonogramPictures = [...][5]string{
	{".###.", "#...#", "#####", "#...#", "#...#"},
	{".###.", "#.#.#", "#####", "..#..", "..##."},
	{"..#..", ".###.", "#####", "..#..", "..#.."},
	{".##..", "####.", "#####", ".###.", "..#.."},
	{"##.##", "#####", ".###.", "..#..", "....."},
	{"..#..", ".##..", "#####", ".##..", "..#.."},
	{"#....", "##...", "###..", "####.", "#####"},
	{".###.", "#####", ".#.#.", "#####", ".###."},
	{"..##.", ".###.", "#####", ".##..", ".##.."},
}

type nonogramGame struct {
	rows, cols         [5]uint8
	marks              [25]byte // 0 empty, 1 filled, 2 crossed out.
	corrections, edits int
	done               bool
}

func init() {
	Factories["nonogram"] = func(seed uint32) Game {
		g := &nonogramGame{}
		pic := nonogramPictures[seed%uint32(len(nonogramPictures))]
		sym := seed / uint32(len(nonogramPictures))
		for y := 0; y < 5; y++ {
			for x := 0; x < 5; x++ {
				a, b := x, y
				if sym&1 != 0 {
					a = 4 - a
				}
				if sym&2 != 0 {
					b = 4 - b
				}
				if sym&4 != 0 {
					a, b = b, a
				}
				if pic[b][a] == '#' {
					g.rows[y] |= 1 << x
					g.cols[x] |= 1 << y
				}
			}
		}
		return g
	}
}

func nonogramClue(mask uint8) string {
	runs := make([]string, 0, 3)
	for mask != 0 {
		if mask&1 == 0 {
			mask >>= 1
			continue
		}
		length := 0
		for mask&1 != 0 {
			length++
			mask >>= 1
		}
		runs = append(runs, fmt.Sprint(length))
	}
	if len(runs) == 0 {
		return "0"
	}
	return strings.Join(runs, " ")
}

func (g *nonogramGame) Move(action int) bool {
	if g.done || action < 0 || action >= len(g.marks) {
		return false
	}
	if g.marks[action] == 1 {
		g.corrections++
	}
	g.edits++
	g.marks[action] = (g.marks[action] + 1) % 3
	for i, mark := range g.marks {
		if (mark == 1) != (g.rows[i/5]&(1<<(i%5)) != 0) {
			return true
		}
	}
	g.done = true
	return true
}

func (g *nonogramGame) View() View {
	v := View{Steps: g.edits, Cols: 6, Done: g.done, Won: g.done, Message: fmt.Sprintf("5 × 5 数织 · 已撤回 %d 个实心格", g.corrections)}
	if g.done {
		v.Score = max(1, 500-10*g.corrections)
		v.Message = fmt.Sprintf("图案完成！获得 %d 分。", v.Score)
	}
	v.Cells = append(v.Cells, Cell{Text: "↘", Kind: "clue", Label: "左侧为行提示，上方为列提示"})
	for x, mask := range g.cols {
		clue := nonogramClue(mask)
		v.Cells = append(v.Cells, Cell{Text: strings.ReplaceAll(clue, " ", "\n"), Kind: "clue", Label: fmt.Sprintf("第 %d 列提示 %s", x+1, clue)})
	}
	for y, mask := range g.rows {
		clue := nonogramClue(mask)
		v.Cells = append(v.Cells, Cell{Text: clue, Kind: "clue", Label: fmt.Sprintf("第 %d 行提示 %s", y+1, clue)})
		for x := 0; x < 5; x++ {
			i := 5*y + x
			m := g.marks[i]
			v.Cells = append(v.Cells, Cell{Text: [3]string{"·", "■", "×"}[m], Kind: [3]string{"empty", "filled", "marked"}[m], Label: fmt.Sprintf("第 %d 行第 %d 列，%s", y+1, x+1, [3]string{"空白", "已涂黑", "已排除"}[m]), Action: i, Active: !g.done})
		}
	}
	return v
}
