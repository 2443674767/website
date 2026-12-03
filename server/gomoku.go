package main

import (
	"crypto/rand"
	"encoding/json"
	"math/big"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	gomokuSize      = 15
	gomokuRoomTTL   = 2 * time.Hour
	gomokuRoomLimit = 1024
)

var gomokuClientToken = regexp.MustCompile(`^(?:[a-fA-F0-9]{32}|[a-fA-F0-9]{64}|[a-fA-F0-9]{8}(?:-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12})$`)

type gomokuPosition struct {
	Room   string                       `json:"room"`
	Board  [gomokuSize * gomokuSize]int `json:"board"`
	Turn   int                          `json:"turn"`
	Status string                       `json:"status"`
	Winner int                          `json:"winner"`
}

type gomokuRoom struct {
	gomokuPosition
	tokens  [2]string
	stones  int
	expires time.Time
}

type gomokuService struct {
	mu    sync.Mutex
	rooms map[string]*gomokuRoom
}

type gomokuRequest struct {
	Action string `json:"action"`
	Room   string `json:"room"`
	Token  string `json:"token"`
	X      *int   `json:"x"`
	Y      *int   `json:"y"`
}

type gomokuResponse struct {
	gomokuPosition
	Token string `json:"token,omitempty"`
	Side  int    `json:"side"`
}

func (s *gomokuService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	var req gomokuRequest
	code := http.StatusOK
	var response any
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch {
	case mediaType != "application/json":
		code, response = gomokuError(http.StatusUnsupportedMediaType, "请使用 JSON 请求")
	case !readWorldJSON(w, r, 2048, &req):
		code, response = gomokuError(http.StatusBadRequest, "请求格式无效")
	default:
		code, response = s.exchange(req, time.Now())
	}
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(response)
}

func gomokuError(code int, message string) (int, any) {
	return code, map[string]string{"error": message}
}

func gomokuCode() string {
	var code [6]byte
	space := int64(26 * 26 * 26 * 26 * 26 * 26)
	number, err := rand.Int(rand.Reader, big.NewInt(space))
	if err != nil {
		panic(err)
	}
	n := number.Int64()
	for i := range code {
		code[i] = 'A' + byte(n%26)
		n /= 26
	}
	return string(code[:])
}

func (s *gomokuService) exchange(req gomokuRequest, now time.Time) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var room *gomokuRoom
	var side int
	switch req.Action {
	case "create", "join":
		if req.Token == "" {
			req.Token = raceKey()
		}
		if !gomokuClientToken.MatchString(req.Token) {
			return gomokuError(http.StatusBadRequest, "玩家凭据格式无效")
		}
	case "state", "move":
	default:
		return gomokuError(http.StatusBadRequest, "未知棋局操作")
	}

	if req.Action == "create" {
		for code, active := range s.rooms {
			if !now.Before(active.expires) {
				delete(s.rooms, code)
			} else if active.tokens[0] == req.Token {
				room = active
			}
		}
		if room == nil {
			if len(s.rooms) >= gomokuRoomLimit {
				return gomokuError(http.StatusServiceUnavailable, "房间已满，请稍后再试")
			}
			code := gomokuCode()
			for s.rooms[code] != nil {
				code = gomokuCode()
			}
			room = &gomokuRoom{gomokuPosition: gomokuPosition{Room: code, Turn: 1, Status: "waiting"}}
			room.tokens[0] = req.Token
			s.rooms[code] = room
		}
		side = 1
	} else {
		code := strings.ToUpper(strings.TrimSpace(req.Room))
		room = s.rooms[code]
		if room == nil || !now.Before(room.expires) {
			delete(s.rooms, code)
			return gomokuError(http.StatusNotFound, "房间不存在或已过期")
		}
		if req.Token != "" {
			for i, token := range room.tokens {
				if token == req.Token {
					side = i + 1
				}
			}
		}
		if side == 0 && req.Action == "join" {
			if room.Status != "waiting" {
				return gomokuError(http.StatusConflict, "房间已有两名玩家")
			}
			room.tokens[1], room.Status, side = req.Token, "playing", 2
		}
		if side == 0 {
			return gomokuError(http.StatusForbidden, "请先加入房间")
		}
	}
	if req.Action == "move" {
		switch {
		case room.Status == "waiting":
			return gomokuError(http.StatusConflict, "请等待对手加入")
		case room.Status != "playing":
			return gomokuError(http.StatusConflict, "本局已结束")
		case room.Turn != side:
			return gomokuError(http.StatusConflict, "请等待对手落子")
		case req.X == nil || req.Y == nil || !onGomokuBoard(*req.X, *req.Y):
			return gomokuError(http.StatusBadRequest, "请选择棋盘上的交点")
		case room.Board[*req.Y*gomokuSize+*req.X] != 0:
			return gomokuError(http.StatusConflict, "此处已有棋子")
		}
		room.place(*req.X, *req.Y, side)
	}
	room.expires = now.Add(gomokuRoomTTL)
	view := gomokuResponse{gomokuPosition: room.gomokuPosition, Side: side}
	if req.Action == "create" || req.Action == "join" {
		view.Token = req.Token
	}
	return http.StatusOK, view
}

func onGomokuBoard(x, y int) bool {
	return x >= 0 && x < gomokuSize && y >= 0 && y < gomokuSize
}

func (room *gomokuRoom) place(x, y, side int) {
	room.Board[y*gomokuSize+x] = side
	room.stones++
	for _, direction := range [4][2]int{{1, 0}, {0, 1}, {1, 1}, {1, -1}} {
		length := 1
		for _, sign := range [2]int{-1, 1} {
			dx, dy := direction[0]*sign, direction[1]*sign
			for col, row := x+dx, y+dy; onGomokuBoard(col, row) && room.Board[row*gomokuSize+col] == side; col, row = col+dx, row+dy {
				length++
			}
		}
		if length >= 5 {
			room.Status, room.Winner = "won", side
			return
		}
	}
	if room.stones == len(room.Board) {
		room.Status = "draw"
		return
	}
	room.Turn = 3 - side
}
