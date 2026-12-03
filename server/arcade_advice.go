package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

type adviceQuota struct {
	start time.Time
	count int
	busy  bool
}
type arcadeAdvice struct {
	rooms           *arcadeService
	url, serviceKey string
	slots           chan struct{}
	mu              sync.Mutex
	quota           map[string]adviceQuota
	client          *http.Client
}

func newArcadeAdvice(rooms *arcadeService, endpoint, key string) http.Handler {
	return &arcadeAdvice{rooms: rooms, url: endpoint, serviceKey: key, slots: make(chan struct{}, 4), quota: map[string]adviceQuota{}, client: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (a *arcadeAdvice) admit(who string, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, v := range a.quota {
		if !v.busy && now.Sub(v.start) >= time.Minute {
			delete(a.quota, k)
		}
	}
	v, exists := a.quota[who]
	if (!exists && len(a.quota) >= 4096) || v.busy || v.count >= 12 {
		return false
	}
	if !exists {
		v.start = now
	}
	v.count++
	v.busy = true
	a.quota[who] = v
	return true
}
func (a *arcadeAdvice) release(who string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.quota[who]
	v.busy = false
	a.quota[who] = v
}

type adviceRequest struct {
	Game     string          `json:"game"`
	Room     string          `json:"room"`
	Token    string          `json:"token"`
	Progress json.RawMessage `json:"progress"`
	Question string          `json:"question"`
}

func (a *arcadeAdvice) roomState(req adviceRequest) (json.RawMessage, int, int, int, string) {
	var mark struct {
		Round    *int `json:"round"`
		Revision *int `json:"revision"`
	}
	if len(req.Progress) > 0 && !adviceDecode(req.Progress, &mark) {
		return nil, 0, 0, 400, "联机局面由房间读取，请刷新后再问"
	}
	if !arcadeClientToken.MatchString(req.Token) {
		return nil, 0, 0, 403, "请使用自己的房间座位提问"
	}
	code, result := a.rooms.exchange(arcadeRequest{Action: "state", Game: req.Game, Room: req.Room, Token: req.Token})
	if code != 200 {
		return nil, 0, 0, code, "无法读取这个房间的座位，请重新进入房间"
	}
	v := result.(arcadeResponse)
	if (mark.Round != nil && *mark.Round != v.Round) || (mark.Revision != nil && *mark.Revision != v.Revision) {
		return nil, 0, 0, 409, "局面已更新，请按最新局面重新提问"
	}
	detail := v.Detail
	if req.Game == "golfcards" && len(detail) > 0 {
		// The public table can show another player's exchanged cards. Advice only
		// needs the asking seat's own four-card layout and the shared discard.
		var d classicView
		if err := json.Unmarshal(detail, &d); err != nil {
			return nil, 0, 0, 500, "局面暂不可用"
		}
		d.Board = slices.DeleteFunc(d.Board, func(s string) bool { return strings.HasPrefix(s, "玩家 ") })
		detail, _ = json.Marshal(d)
	}
	// arcadeResponse also carries room credentials, room chat, readiness and
	// persistence handles. Copy only the board and the seat-projected game data.
	state, _ := json.Marshal(struct {
		Source   string          `json:"source"`
		Side     int             `json:"side"`
		Players  int             `json:"players"`
		Round    int             `json:"round"`
		Revision int             `json:"revision"`
		Turn     int             `json:"turn"`
		Status   string          `json:"status"`
		Winner   int             `json:"winner"`
		Board    []int           `json:"board,omitempty"`
		Scores   []int           `json:"scores,omitempty"`
		Legal    []int           `json:"legal,omitempty"`
		Pot      int             `json:"pot"`
		Die      int             `json:"die"`
		Detail   json.RawMessage `json:"detail,omitempty"`
	}{"room", v.Side, v.Players, v.Round, v.Revision, v.Turn, v.Status, v.Winner, v.Board, v.Scores, v.Legal, v.Pot, v.Die, detail})
	return state, v.Round, v.Revision, 200, ""
}

func (a *arcadeAdvice) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(code int, s string) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": s})
	}
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/json" {
		fail(415, "请使用 JSON 请求")
		return
	}
	var req adviceRequest
	if !readWorldJSON(w, r, 24<<10, &req) || req.Game == "" || len(req.Game) > 24 || strings.TrimSpace(req.Question) == "" || !adviceWord(req.Question, 300) {
		fail(400, "请选择游戏并输入不超过 300 字的问题")
		return
	}
	if a.url == "" || a.serviceKey == "" {
		fail(503, "游戏助理尚未启用")
		return
	}
	var state json.RawMessage
	round, revision := 0, 0
	online := req.Room != "" || req.Token != ""
	if online {
		if roomSeats(req.Game) == 0 {
			fail(400, "此游戏没有联机房间")
			return
		}
		var code int
		var why string
		state, round, revision, code, why = a.roomState(req)
		if code != 200 {
			fail(code, why)
			return
		}
		req.Question = strings.ReplaceAll(req.Question, req.Token, "[座位凭据已省略]")
	} else {
		if roomSeats(req.Game) > 0 && req.Game != "gomoku" {
			fail(403, "联机游戏需要有效的房间和本人座位")
			return
		}
		var err error
		state, round, err = soloAdviceState(req.Game, req.Progress)
		if err != nil {
			fail(400, err.Error())
			return
		}
	}
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	default:
		fail(429, "游戏助理正在回答其他玩家，请稍后再问")
		return
	}
	who := rankIdentity(w, r)
	if !a.admit(who, time.Now()) {
		fail(429, "提问过于频繁，请稍后再问")
		return
	}
	defer a.release(who)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(54 * time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), 52*time.Second)
	defer cancel()
	body, _ := json.Marshal(struct {
		Game     string          `json:"game"`
		Question string          `json:"question"`
		State    json.RawMessage `json:"state"`
	}{req.Game, req.Question, state})
	up, err := http.NewRequestWithContext(ctx, "POST", a.url, bytes.NewReader(body))
	if err != nil {
		fail(503, "游戏建议服务暂不可用")
		return
	}
	up.Header.Set("Content-Type", "application/json")
	up.Header.Set("Authorization", "Bearer "+a.serviceKey)
	resp, err := a.client.Do(up)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			fail(504, "游戏助理回答超时，请再试一次")
		} else {
			fail(502, "暂时无法连接游戏助理")
		}
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		switch resp.StatusCode {
		case 429:
			fail(429, "游戏助理繁忙，请稍后再问")
		case 503:
			fail(503, "游戏助理暂未开放或当前规则不可用")
		case 504:
			fail(504, "游戏助理回答超时，请重试")
		default:
			fail(502, "暂未收到完整游戏建议，请重试")
		}
		return
	}
	var out struct {
		Answer   string `json:"answer"`
		Round    int    `json:"round,omitempty"`
		Revision *int   `json:"revision,omitempty"`
	}
	// Never reflect an upstream envelope or permit the upstream to set the local round.
	var answer struct {
		Answer string `json:"answer"`
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 96<<10))
	if err != nil || json.Unmarshal(raw, &answer) != nil || len(answer.Answer) > 24<<10 || strings.TrimSpace(answer.Answer) == "" {
		fail(502, "游戏建议内容无效")
		return
	}
	out.Answer, out.Round = answer.Answer, round
	if online {
		out.Revision = &revision
	}
	_ = json.NewEncoder(w).Encode(out)
}
