package main

import "fmt"

func init() { partyFactories["halma"] = newHalmaGame }

var halmaCamps = [6][2]int{{0, 1}, {4, 5}, {20, 27}, {48, 47}, {44, 43}, {28, 21}}

type halmaGame struct {
	pos             *arcadePosition
	board           [49]int
	goals           [][2]int
	turns, selected int
	last            string
}

func newHalmaGame(_ string, n int, pos *arcadePosition) partyModule {
	g := &halmaGame{pos: pos, selected: -1, goals: make([][2]int, n)}
	for seat := 0; seat < n; seat++ {
		camp := seat * 6 / n
		for _, idx := range halmaCamps[camp] {
			g.board[idx] = seat + 1
		}
		g.goals[seat] = halmaCamps[(camp+3)%6]
	}
	g.score()
	return g
}

func halmaCoord(i int) string { return fmt.Sprintf("%c%d", 'A'+i%7, 1+i/7) }
func halmaStep(i, dx, dy int) int {
	x, y := i%7+dx, i/7+dy
	if x < 0 || x >= 7 || y < 0 || y >= 7 {
		return -1
	}
	return y*7 + x
}

func (g *halmaGame) moves(side int) [][2]int {
	var moves [][2]int
	for start, owner := range g.board {
		if owner != side {
			continue
		}
		var seen, landing [49]bool
		seen[start] = true
		queue := []int{start}
		for len(queue) > 0 {
			from := queue[0]
			queue = queue[1:]
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if dx == 0 && dy == 0 {
						continue
					}
					mid := halmaStep(from, dx, dy)
					if mid < 0 || mid == start {
						continue
					}
					if g.board[mid] == 0 {
						if from == start {
							landing[mid] = true
						}
						continue
					}
					to := halmaStep(mid, dx, dy)
					if to >= 0 && !seen[to] && g.board[to] == 0 {
						seen[to], landing[to] = true, true
						queue = append(queue, to)
					}
				}
			}
		}
		for to, ok := range landing {
			if ok {
				moves = append(moves, [2]int{start, to})
			}
		}
	}
	return moves
}

func (g *halmaGame) score() {
	for seat, goal := range g.goals {
		var distances [2][2]int
		piece := 0
		for i, owner := range g.board {
			if owner != seat+1 {
				continue
			}
			for j, to := range goal {
				dx, dy := to%7-i%7, to/7-i/7
				distances[piece][j] = max(dx, -dx, dy, -dy)
			}
			piece++
		}
		g.pos.Scores[seat] = 12 - min(distances[0][0]+distances[1][1], distances[0][1]+distances[1][0])
	}
}

// With a piece selected the options become its landing squares. The source
// square is the final option so tapping it again cancels the selection.
func (g *halmaGame) options(side int) []int {
	var options []int
	previous := -1
	for _, move := range g.moves(side) {
		if g.selected < 0 {
			if move[0] != previous {
				options = append(options, move[0])
				previous = move[0]
			}
		} else if move[0] == g.selected {
			options = append(options, move[1])
		}
	}
	if g.selected >= 0 {
		options = append(options, g.selected)
	}
	return options
}
func (g *halmaGame) snapshot(side int) any {
	goal := g.goals[side-1]
	v := classicView{Grid: 7, Text: fmt.Sprintf("你的目标营地是 %s、%s。%s", halmaCoord(goal[0]), halmaCoord(goal[1]), g.last)}
	for i, owner := range g.board {
		s := halmaCoord(i)
		if owner != 0 {
			s += fmt.Sprintf(" P%d", owner)
		}
		if i == goal[0] || i == goal[1] {
			s += " ⚑"
		}
		if i == g.selected {
			s += " ◉"
		}
		v.Board = append(v.Board, s)
	}
	if g.pos.Turn == side && g.pos.Status == "playing" {
		v.Cells = g.options(side)
		for _, i := range v.Cells {
			label := "选择 " + halmaCoord(i)
			if g.selected >= 0 {
				label = "走到 " + halmaCoord(i)
				if i == g.selected {
					label = "重选棋子"
				}
			}
			v.Choices = append(v.Choices, label)
		}
		if len(v.Choices) == 0 {
			v.Choices = []string{"无路可走，交棒"}
		}
	}
	return v
}
func (g *halmaGame) act(pos *arcadePosition, side int, req arcadeRequest) string {
	options := g.options(side)
	k, ok := classicIndex(pos, side, req, max(1, len(options)))
	if !ok {
		return "请选择可以走的棋子或落点"
	}
	if len(options) > 0 {
		i := options[k]
		if g.selected < 0 {
			g.selected = i
			return ""
		}
		if i == g.selected {
			g.selected = -1
			return ""
		}
		g.board[g.selected], g.board[i] = 0, side
		g.last = fmt.Sprintf("玩家 %d 从 %s 走到 %s。", side, halmaCoord(g.selected), halmaCoord(i))
		g.selected = -1
	}
	g.score()
	g.turns++
	switch {
	case pos.Scores[side-1] == 12:
		pos.finish(side)
	case g.turns >= len(pos.Scores)*24:
		partyFinishScores(pos)
	default:
		pos.Turn = partyNext(side, len(pos.Scores))
	}
	return ""
}
