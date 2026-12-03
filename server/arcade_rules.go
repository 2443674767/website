package main

import (
	"math/rand/v2"
	"net/http"
	"slices"
)

type arcadePosition struct {
	Board  []int  `json:"board"`
	Turn   int    `json:"turn"`
	Winner int    `json:"winner"`
	Status string `json:"status"`
	Scores []int  `json:"scores"`
	Pot    int    `json:"pot"`
	Die    int    `json:"die"`
	Legal  []int  `json:"legal"`
}

func newArcadePosition(game string) arcadePosition {
	p := arcadePosition{Turn: 1, Status: "waiting", Board: []int{}, Legal: []int{}, Scores: []int{}}
	switch game {
	case "gomoku":
		p.Board = make([]int, gomokuSize*gomokuSize)
	case "connect4":
		p.Board = make([]int, 7*6)
	case "reversi":
		p.Board = make([]int, 8*8)
		p.Board[27], p.Board[28], p.Board[35], p.Board[36] = 2, 1, 1, 2
		p.Scores = []int{2, 2}
		p.Legal = p.reversiLegal(1)
	}
	return p
}

func (p *arcadePosition) move(game string, players int, x, y *int, choice string) (int, string) {
	if p.Status != "playing" {
		return http.StatusConflict, "当前无法行动"
	}
	switch game {
	case "connect4":
		if x == nil || *x < 0 || *x >= 7 {
			return http.StatusBadRequest, "请选择棋盘上的一列"
		}
		return p.dropDisc(*x)
	case "reversi":
		if x == nil || y == nil || *x < 0 || *x >= 8 || *y < 0 || *y >= 8 {
			return http.StatusBadRequest, "请选择棋盘上的格子"
		}
		return p.placeReversi(*x, *y)
	case "dice":
		if players < 2 || players > 4 || len(p.Scores) != players || p.Turn < 1 || p.Turn > players {
			return http.StatusConflict, "玩家尚未就绪"
		}
		switch choice {
		case "roll":
			p.applyRoll(rand.IntN(6)+1, players)
		case "bank":
			if p.Pot == 0 {
				return http.StatusConflict, "请先掷骰累积分数"
			}
			p.Scores[p.Turn-1] += p.Pot
			p.Pot = 0
			if p.Scores[p.Turn-1] >= 30 {
				p.finish(p.Turn)
			} else {
				p.Turn = p.Turn%players + 1
			}
		default:
			return http.StatusBadRequest, "请选择掷骰或收分"
		}
	default:
		return http.StatusBadRequest, "未知游戏"
	}
	return http.StatusOK, ""
}

func (p *arcadePosition) finish(winner int) {
	p.Turn, p.Winner, p.Status = 0, winner, "won"
	if winner == 0 {
		p.Status = "draw"
	}
}

func (p *arcadePosition) applyRoll(die, players int) {
	p.Die = die
	if die == 1 {
		p.Pot = 0
		p.Turn = p.Turn%players + 1
	} else {
		p.Pot += die
	}
}

func (p *arcadePosition) dropDisc(x int) (int, string) {
	for y := 5; y >= 0; y-- {
		if p.Board[y*7+x] != 0 {
			continue
		}
		p.Board[y*7+x] = p.Turn
		switch {
		case arcadeLineWin(p.Board, 7, 6, x, y, p.Turn, 4):
			p.finish(p.Turn)
		case !slices.Contains(p.Board[:7], 0):
			p.finish(0)
		default:
			p.Turn = 3 - p.Turn
		}
		return http.StatusOK, ""
	}
	return http.StatusConflict, "这一列已满"
}

func arcadeLineWin(board []int, width, height, x, y, side, needed int) bool {
	for _, direction := range [4][2]int{{1, 0}, {0, 1}, {1, 1}, {1, -1}} {
		length := 1
		for _, sign := range [2]int{-1, 1} {
			dx, dy := sign*direction[0], sign*direction[1]
			for col, row := x+dx, y+dy; col >= 0 && col < width && row >= 0 && row < height && board[row*width+col] == side; col, row = col+dx, row+dy {
				length++
			}
		}
		if length >= needed {
			return true
		}
	}
	return false
}

var reversiDirections = [8][2]int{{-1, -1}, {0, -1}, {1, -1}, {-1, 0}, {1, 0}, {-1, 1}, {0, 1}, {1, 1}}

// reversiRun counts opposing discs bracketed along one ray from the move.
func (p *arcadePosition) reversiRun(x, y, dx, dy, side int) int {
	count := 0
	for col, row := x+dx, y+dy; col >= 0 && col < 8 && row >= 0 && row < 8; col, row = col+dx, row+dy {
		switch p.Board[row*8+col] {
		case 0:
			return 0
		case side:
			return count
		default:
			count++
		}
	}
	return 0
}

func (p *arcadePosition) reversiLegal(side int) []int {
	moves := []int{}
	for i, piece := range p.Board {
		if piece != 0 {
			continue
		}
		for _, d := range reversiDirections {
			if p.reversiRun(i%8, i/8, d[0], d[1], side) > 0 {
				moves = append(moves, i)
				break
			}
		}
	}
	return moves
}

func (p *arcadePosition) placeReversi(x, y int) (int, string) {
	if p.Board[y*8+x] != 0 {
		return http.StatusConflict, "此处已有棋子"
	}
	flipped := 0
	for _, d := range reversiDirections {
		run := p.reversiRun(x, y, d[0], d[1], p.Turn)
		for step := 1; step <= run; step++ {
			p.Board[(y+step*d[1])*8+x+step*d[0]] = p.Turn
		}
		flipped += run
	}
	if flipped == 0 {
		return http.StatusConflict, "此处无法翻转对方棋子"
	}
	p.Board[y*8+x] = p.Turn
	clear(p.Scores)
	for _, piece := range p.Board {
		if piece != 0 {
			p.Scores[piece-1]++
		}
	}
	other := 3 - p.Turn
	p.Legal = p.reversiLegal(other)
	if len(p.Legal) > 0 {
		p.Turn = other
	} else if p.Legal = p.reversiLegal(p.Turn); len(p.Legal) == 0 {
		winner := 0
		if p.Scores[0] > p.Scores[1] {
			winner = 1
		} else if p.Scores[1] > p.Scores[0] {
			winner = 2
		}
		p.finish(winner)
	}
	return http.StatusOK, ""
}
