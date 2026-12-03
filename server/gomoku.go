package main

import (
	"net/http"
	"slices"
)

const gomokuSize = 15

func (room *arcadeRoom) moveGomoku(x, y *int, side int) (int, string) {
	if x == nil || y == nil || *x < 0 || *x >= gomokuSize || *y < 0 || *y >= gomokuSize {
		return http.StatusBadRequest, "请选择棋盘上的交点"
	}
	index := *y*gomokuSize + *x
	if room.Board[index] != 0 {
		return http.StatusConflict, "此处已有棋子"
	}
	room.Board[index] = side
	switch {
	case arcadeLineWin(room.Board, gomokuSize, gomokuSize, *x, *y, side, 5):
		room.Status, room.Winner = "won", side
	case !slices.Contains(room.Board, 0):
		room.Status = "draw"
	default:
		room.Turn = 3 - side
	}
	return http.StatusOK, ""
}
