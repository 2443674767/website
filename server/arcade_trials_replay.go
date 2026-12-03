package main

import (
	"slices"
	"strings"
	"time"
)

// The browser uses Math.imul with these same 32-bit constants. Selecting
// through multiply-high keeps spawning identical in JavaScript and Go.
type trialRandom uint32

func (r *trialRandom) pick(limit int) int {
	*r = *r*1664525 + 1013904223
	return int(uint64(*r) * uint64(limit) >> 32)
}

func trialSpawn(board *[16]int, r *trialRandom) {
	var free []int
	for i, n := range board {
		if n == 0 {
			free = append(free, i)
		}
	}
	if len(free) == 0 {
		return
	}
	cell := free[r.pick(len(free))]
	board[cell] = 2
	if r.pick(10) == 9 {
		board[cell] = 4
	}
}

func trialSlide(board [16]int, dir byte) ([16]int, int) {
	var result [16]int
	score := 0
	for line := 0; line < 4; line++ {
		var cells, values [4]int
		count := 0
		for j := 0; j < 4; j++ {
			step := j
			if dir == 'R' || dir == 'D' {
				step = 3 - j
			}
			index := line*4 + step
			if dir == 'D' || dir == 'U' {
				index = step*4 + line
			}
			cells[j] = index
			if board[index] != 0 {
				values[count] = board[index]
				count++
			}
		}
		write := 0
		for j := 0; j < count; j++ {
			n := values[j]
			if j+1 < count && values[j+1] == n {
				n *= 2
				j++
				score += n
			}
			result[cells[write]] = n
			write++
		}
	}
	return result, score
}

func trialTiles(seed uint32, moves string) (int, bool) {
	var board [16]int
	r := trialRandom(seed)
	trialSpawn(&board, &r)
	trialSpawn(&board, &r)
	score := 0
	for i := 0; i < len(moves); i++ {
		dir := moves[i]
		if !strings.ContainsRune("LURD", rune(dir)) {
			return 0, false
		}
		next, points := trialSlide(board, dir)
		if next == board {
			return 0, false
		}
		board = next
		score += points
		trialSpawn(&board, &r)
	}
	for _, dir := range []byte("LURD") {
		if next, _ := trialSlide(board, dir); next != board {
			return 0, false
		}
	}
	return score, true
}

func trialSnake(seed uint32, moves string) (int, time.Duration, bool) {
	const side = 16
	body := []int{118, 117, 116}
	food := 122
	points := 0
	heading := byte('R')
	r := trialRandom(seed)
	var elapsed time.Duration
	for i := 0; i < len(moves); i++ {
		dir := moves[i]
		x, y := body[0]%side, body[0]/side
		switch dir {
		case 'L':
			if heading == 'R' {
				return 0, 0, false
			}
			x--
		case 'R':
			if heading == 'L' {
				return 0, 0, false
			}
			x++
		case 'U':
			if heading == 'D' {
				return 0, 0, false
			}
			y--
		case 'D':
			if heading == 'U' {
				return 0, 0, false
			}
			y++
		default:
			return 0, 0, false
		}
		heading = dir
		elapsed += time.Duration(max(95, 210-(points/10)*5)) * time.Millisecond
		next := y*side + x
		stays := body
		if next != food {
			stays = body[:len(body)-1]
		}
		if x < 0 || x >= side || y < 0 || y >= side || slices.Contains(stays, next) {
			return points, elapsed, i == len(moves)-1
		}
		body = append(body[:len(stays)], 0)
		copy(body[1:], body[:len(body)-1])
		body[0] = next
		if next != food {
			continue
		}
		points += 10
		if len(body) == side*side {
			return points, elapsed, i == len(moves)-1
		}
		var used [side * side]bool
		for _, v := range body {
			used[v] = true
		}
		pick := r.pick(side*side - len(body))
		for cell, taken := range used {
			if !taken {
				if pick == 0 {
					food = cell
					break
				}
				pick--
			}
		}
	}
	return 0, 0, false
}
