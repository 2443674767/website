package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"sync"
	"time"
)

const (
	arcadeRoomTTL   = 2 * time.Hour
	arcadeRoomLimit = 1024
	arcadeCodeCount = 10000
)

var arcadeClientToken = regexp.MustCompile(`^(?:[a-fA-F0-9]{32}|[a-fA-F0-9]{64}|[a-fA-F0-9]{8}(?:-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12})$`)
var arcadeRoomCode = regexp.MustCompile(`^[0-9]{4}$`)

type arcadeRoom struct {
	arcadePosition
	code, game                            string
	party                                 partyModule
	revision                              int
	round                                 int
	ready                                 []int
	chat                                  []arcadeChatMessage
	chatSeq                               int
	rankPending, retryScheduled, settling bool
	tokens                                []string
	visitors                              []string
	matchID                               string
	settlement                            *arcadeSettlement
	expires                               time.Time
}

type arcadeService struct {
	mu    sync.Mutex
	rooms map[string]*arcadeRoom
	ranks *arcadeRanks
}

type arcadeRequest struct {
	visitor   string
	Action    string `json:"action"`
	Game      string `json:"game"`
	Room      string `json:"room"`
	Token     string `json:"token"`
	X         *int   `json:"x"`
	Y         *int   `json:"y"`
	Choice    string `json:"choice"`
	Revision  *int   `json:"revision"`
	Round     int    `json:"round,omitempty"`
	Text      string `json:"text,omitempty"`
	Emoji     string `json:"emoji,omitempty"`
	MessageID string `json:"messageId,omitempty"`
}

type arcadeResponse struct {
	origin       *arcadeRoom
	settlement   *arcadeSettlement
	RankPractice bool                `json:"rankPractice,omitempty"`
	RankPending  bool                `json:"rankPending,omitempty"`
	Round        int                 `json:"round"`
	Ready        []int               `json:"ready,omitempty"`
	Chat         []arcadeChatMessage `json:"chat,omitempty"`
	arcadePosition
	Game     string          `json:"game"`
	Room     string          `json:"room"`
	Token    string          `json:"token,omitempty"`
	Side     int             `json:"side"`
	Players  int             `json:"players"`
	Revision int             `json:"revision"`
	Detail   json.RawMessage `json:"detail,omitempty"`
}

func (s *arcadeService) handler(fixedGame string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		var req arcadeRequest
		var code int
		var response any
		mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		switch {
		case mediaType != "application/json":
			code, response = arcadeError(http.StatusUnsupportedMediaType, "请使用 JSON 请求")
		case !readWorldJSON(w, r, 2048, &req):
			code, response = arcadeError(http.StatusBadRequest, "请求格式无效")
		case fixedGame != "" && req.Game != "" && req.Game != fixedGame:
			code, response = arcadeError(http.StatusBadRequest, "游戏类型不匹配")
		default:
			if fixedGame != "" {
				req.Game = fixedGame
			}
			if s.ranks != nil && (req.Action == "create" || req.Action == "join") {
				req.visitor = rankIdentity(w, r)
			}
			code, response = s.exchange(req)
			if view, ok := response.(arcadeResponse); ok && view.settlement != nil {
				response = s.settleResponse(view)
			}
		}
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(response)
	}
}

func arcadeError(code int, message string) (int, any) {
	return code, map[string]string{"error": message}
}

func (s *arcadeService) exchange(req arcadeRequest) (int, any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	switch req.Action {
	case "create", "join":
		if req.Token == "" {
			req.Token = raceKey()
		}
		if !arcadeClientToken.MatchString(req.Token) {
			return arcadeError(http.StatusBadRequest, "玩家凭据格式无效")
		}
	case "lookup", "state", "move", "start", "chat", "rematch":
	default:
		return arcadeError(http.StatusBadRequest, "未知房间操作")
	}

	if req.Action == "create" {
		if roomSeats(req.Game) == 0 {
			return arcadeError(http.StatusBadRequest, "请选择有效的游戏")
		}
		return s.create(req, now)
	}
	if !arcadeRoomCode.MatchString(req.Room) {
		return arcadeError(http.StatusBadRequest, "请输入四位数字房号")
	}
	room := s.rooms[req.Room]
	if room == nil || (!now.Before(room.expires) && !room.rankPending) {
		delete(s.rooms, req.Room)
		return arcadeError(http.StatusNotFound, "房间不存在或已过期")
	}
	if req.Game != "" && req.Game != room.game {
		return arcadeError(http.StatusNotFound, "该游戏中没有此房间")
	}
	if req.Action == "lookup" {
		return http.StatusOK, map[string]string{"game": room.game, "room": room.code}
	}

	side := slices.Index(room.tokens, req.Token) + 1
	if req.Action == "join" && side == 0 {
		if room.Status != "waiting" || len(room.tokens) >= roomSeats(room.game) {
			return arcadeError(http.StatusConflict, "房间已满或游戏已开始")
		}
		room.tokens = append(room.tokens, req.Token)
		room.visitors = append(room.visitors, req.visitor)
		side = len(room.tokens)
		if roomSeats(room.game) == 2 {
			room.Status = "playing"
		}
	}
	if side == 0 {
		return arcadeError(http.StatusForbidden, "请先加入房间")
	}

	switch req.Action {
	case "start":
		if side != 1 {
			return arcadeError(http.StatusForbidden, "请由房主开始游戏")
		}
		if roomSeats(room.game) == 2 || room.Status != "waiting" || len(room.tokens) < 2 {
			return arcadeError(http.StatusConflict, "当前无法开始游戏")
		}
		room.startPlay()
	case "chat":
		if code, msg := room.appendChat(side, req, now); msg != "" {
			return arcadeError(code, msg)
		}
	case "rematch":
		if req.Round != room.round || (room.Status != "won" && room.Status != "draw") {
			return arcadeError(http.StatusConflict, "请在当前局结束后准备再战")
		}
		if !slices.Contains(room.ready, side) {
			room.ready = append(room.ready, side)
		}
		room.restartIfReady()
	case "move":
		if room.Status != "playing" {
			return arcadeError(http.StatusConflict, "当前无法进行游戏操作")
		}
		if room.Turn != side {
			return arcadeError(http.StatusConflict, "请等待你的回合")
		}
		if (req.Round != 0 && req.Round != room.round) || (room.round > 1 && req.Revision == nil && req.Round == 0) || (req.Revision != nil && *req.Revision != room.revision) {
			return arcadeError(http.StatusConflict, "局面已更新，请按最新局面操作")
		}
		var code int
		var message string
		if room.party != nil {
			message = room.party.act(&room.arcadePosition, side, req)
			code = http.StatusOK
			if message != "" {
				code = http.StatusConflict
			}
		} else if room.game == "gomoku" {
			code, message = room.moveGomoku(req.X, req.Y, side)
		} else {
			code, message = room.move(room.game, len(room.tokens), req.X, req.Y, req.Choice)
		}
		if code != http.StatusOK {
			return arcadeError(code, message)
		}
		room.revision++
		if s.ranks != nil && (room.Status == "won" || room.Status == "draw") {
			room.settlement = room.finalStandings()
			room.rankPending = len(room.settlement.results) > 0
		}
	}
	return room.response(side, req.Action == "join", now)
}

func (s *arcadeService) create(req arcadeRequest, now time.Time) (int, any) {
	var room *arcadeRoom
	for code, active := range s.rooms {
		if !now.Before(active.expires) && !active.rankPending {
			delete(s.rooms, code)
		} else if active.game == req.Game && active.tokens[0] == req.Token {
			room = active
		}
	}
	if room == nil {
		if len(s.rooms) >= arcadeRoomLimit {
			return arcadeError(http.StatusServiceUnavailable, "房间已满，请稍后再试")
		}
		// A free code is guaranteed within len(rooms)+1 distinct candidates.
		start := rand.IntN(arcadeCodeCount)
		for i := 0; i <= len(s.rooms); i++ {
			code := fmt.Sprintf("%04d", (start+i)%arcadeCodeCount)
			if s.rooms[code] != nil {
				continue
			}
			room = &arcadeRoom{round: 1, code: code, game: req.Game, arcadePosition: newArcadePosition(req.Game), tokens: []string{req.Token}, visitors: []string{req.visitor}, matchID: raceKey()}
			s.rooms[code] = room
			break
		}
	}
	return room.response(1, true, now)
}

func (room *arcadeRoom) response(side int, includeToken bool, now time.Time) (int, any) {
	room.expires = now.Add(arcadeRoomTTL)
	view := arcadeResponse{origin: room, Round: room.round, Ready: slices.Clone(room.ready), Chat: slices.Clone(room.chat), RankPending: room.rankPending, arcadePosition: room.arcadePosition, Game: room.game, Room: room.code, Side: side, Players: len(room.tokens), Revision: room.revision}

	// The encoder runs after the lock is released and other moves may change these slices.
	view.Board = slices.Clone(room.Board)
	view.Legal = slices.Clone(room.Legal)
	view.Scores = slices.Clone(room.Scores)
	view.RankPractice = room.settlement != nil && len(room.settlement.results) == 0
	if room.party != nil {
		data, err := json.Marshal(room.party.snapshot(side))
		if err != nil {
			return arcadeError(http.StatusInternalServerError, "读取游戏状态失败")
		}
		view.Detail = data
	}
	if room.rankPending && !room.settling && !room.retryScheduled {
		room.settling = true
		view.settlement = room.settlement
	}
	if includeToken {
		view.Token = room.tokens[side-1]
	}
	return http.StatusOK, view
}
