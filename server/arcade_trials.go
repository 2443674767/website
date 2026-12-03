package main

import (
	"encoding/json"
	"math/rand/v2"
	"mime"
	"net/http"

	"personalhub/server/puzzles"
	"sync"
	"time"
)

type arcadeTrial struct {
	mu                                                 sync.Mutex
	game, owner, difficulty                            string
	created, last                                      time.Time
	seed                                               uint32
	deck                                               [16]int
	first, matched, step, previousCard, previousSymbol int
	complete, recorded                                 bool
	value                                              int
}

type trialRequest struct {
	Difficulty string `json:"difficulty,omitempty"`
	Action     string `json:"action"`
	Game       string `json:"game"`
	ID         string `json:"id"`
	Moves      string `json:"moves"`
	Step       int    `json:"step"`
	Card       *int   `json:"card"`
}

type trialReply struct {
	Difficulty string  `json:"difficulty,omitempty"`
	ID         string  `json:"id,omitempty"`
	Seed       *uint32 `json:"seed,omitempty"`
	Symbol     *int    `json:"symbol,omitempty"`
	Ranked     bool    `json:"ranked,omitempty"`
	Value      int     `json:"value,omitempty"`
}

type trialService struct {
	mu     sync.Mutex
	trials map[string]*arcadeTrial
	ranks  *arcadeRanks
}

func newArcadeTrials(ranks *arcadeRanks) http.Handler {
	return &trialService{trials: make(map[string]*arcadeTrial), ranks: ranks}
}

func (h *trialService) start(game, owner, level string, now time.Time) (trialReply, bool) {
	if level != "" && !puzzles.SupportsDifficulty(game, level) {
		return trialReply{}, false
	}
	t := &arcadeTrial{difficulty: level, game: game, owner: owner, created: now, last: now, first: -1}
	out := trialReply{Difficulty: level}
	switch game {
	case "2048", "snake":
		t.seed = rand.Uint32()
		out.Seed = &t.seed
	case "memory":
		perm := rand.Perm(16)
		for i, n := range perm {
			t.deck[i] = n % 8
		}
	case "tidecape":
	default:
		if puzzles.Factories[game] == nil {
			return out, false
		}
		t.seed = rand.Uint32()
		out.Seed = &t.seed
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	ownerCount := 0
	var oldestID string
	oldest := now.Add(time.Second)
	for id, v := range h.trials {
		if now.Sub(v.created) > 4*time.Hour {
			delete(h.trials, id)
			continue
		}
		if v.owner == owner {
			ownerCount++
			if v.created.Before(oldest) {
				oldest, oldestID = v.created, id
			}
		}
	}
	if ownerCount >= 12 {
		delete(h.trials, oldestID)
	}
	if len(h.trials) >= 8192 {
		return out, false
	}
	out.ID = raceKey()
	h.trials[out.ID] = t
	return out, true
}

func (h *trialService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fail := func(status int, message string) {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]string{"error": message})
	}
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		fail(405, "请使用 POST")
		return
	}
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/json" {
		fail(415, "请使用 JSON")
		return
	}
	var req trialRequest
	if !readWorldJSON(w, r, 70<<10, &req) || len(req.Moves) > 65536 {
		fail(400, "挑战数据格式无效")
		return
	}
	owner := rankIdentity(w, r)
	now := time.Now()
	if req.Action == "start" {
		out, ok := h.start(req.Game, owner, req.Difficulty, now)
		if !ok {
			fail(400, "游戏无效或挑战已满")
			return
		}
		json.NewEncoder(w).Encode(out)
		return
	}
	h.mu.Lock()
	t := h.trials[req.ID]
	h.mu.Unlock()
	if t == nil || t.owner != owner || now.Sub(t.created) > 4*time.Hour {
		fail(404, "挑战不存在或已过期")
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if req.Difficulty != "" && req.Difficulty != t.difficulty {
		fail(409, "难度与开局时不一致")
		return
	}
	var out trialReply
	switch req.Action {
	case "finish":
		if t.game != "snake" && t.game != "2048" && puzzles.Factories[t.game] == nil {
			fail(409, "挑战类型不匹配")
			return
		}
		if !t.complete {
			valid := false
			value := 0
			if puzzles.Factories[t.game] != nil {
				value, valid = puzzles.VerifyAtDifficulty(t.game, t.seed, t.difficulty, req.Moves)
			} else if t.game == "2048" {
				value, valid = trialTiles(t.seed, req.Moves)
			} else {
				var minimum time.Duration
				value, minimum, valid = trialSnake(t.seed, req.Moves)
				valid = valid && now.Sub(t.created)+100*time.Millisecond >= minimum
			}
			if !valid {
				fail(409, "操作未能重放到真实终局")
				return
			}
			t.complete, t.value = true, value
		}
	case "flip":
		if t.game != "memory" || req.Card == nil {
			fail(409, "请选择有效卡牌")
			return
		}
		symbol, msg := t.flip(req.Step, *req.Card)
		if msg != "" {
			fail(409, msg)
			return
		}
		out.Symbol = &symbol
	case "gate":
		if t.game != "tidecape" {
			fail(409, "挑战类型不匹配")
			return
		}
		if msg := t.gate(req.Step, now); msg != "" {
			fail(409, msg)
			return
		}
	default:
		fail(400, "未知挑战操作")
		return
	}
	if t.complete {
		if !t.recorded {
			err := h.ranks.record(t.game, req.ID, []rankResult{{Player: owner, Value: t.value}})
			if err != nil {
				fail(503, "成绩暂未保存，请重试")
				return
			}
			t.recorded = true
		}
		out.Ranked, out.Value = true, t.value
	}
	json.NewEncoder(w).Encode(out)
}

func (t *arcadeTrial) flip(step, card int) (int, string) {
	if step > 0 && step == t.step && card == t.previousCard {
		return t.previousSymbol, ""
	}
	if t.complete || step != t.step+1 || card < 0 || card >= len(t.deck) || t.matched&(1<<card) != 0 || t.first == card {
		return 0, "翻牌顺序或卡牌无效"
	}
	symbol := t.deck[card]
	t.step, t.previousCard, t.previousSymbol = step, card, symbol
	if t.first < 0 {
		t.first = card
		return symbol, ""
	}
	t.value++
	if t.deck[t.first] == symbol {
		t.matched |= (1 << t.first) | (1 << card)
	}
	t.first = -1
	t.complete = t.matched == 65535
	return symbol, ""
}

func (t *arcadeTrial) gate(step int, now time.Time) string {
	// Six distances along the 10.04 km course between its physical gates.
	// Allow 70 m/s for road projection around the 62 m/s vehicle speed cap.
	metres := [6]int{1369, 1692, 1519, 1852, 1888, 1725}
	if step > 0 && step == t.step {
		return ""
	}
	if t.complete || step != t.step+1 || step < 1 || step > len(metres) {
		return "请依次通过每个计时点"
	}
	minimum := time.Duration(metres[step-1]) * time.Second / 70
	if now.Sub(t.last)+time.Second < minimum {
		return "赛段用时过短"
	}
	t.step, t.last = step, now
	if step == len(metres) {
		t.complete = true
		t.value = int(now.Sub(t.created).Milliseconds())
	}
	return ""
}
