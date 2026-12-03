package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mime"
	"net/http"

	"personalhub/server/puzzles"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

type rankResult struct {
	Player string
	Value  int
}
type rankEntry struct {
	Rank     int    `json:"rank"`
	Nickname string `json:"nickname"`
	Message  string `json:"message"`
	Score    int64  `json:"score"`
}

func (entry rankEntry) public() rankEntry {
	if entry.Rank > 3 {
		entry.Message = ""
	}
	return entry
}

type rankBoard struct {
	Entries []rankEntry `json:"entries"`
	Me      rankEntry   `json:"me"`
	Metric  string      `json:"metric"`
}
type rankEdit struct {
	Game     string  `json:"game"`
	Nickname *string `json:"nickname"`
	Message  *string `json:"message"`
}
type rankMode int

const (
	rankPoints rankMode = iota
	rankMaximum
	rankMinimum
)

func rankRules(game string) (rankMode, string, bool) {
	tie := "；同分按首次登记成绩的先后排名"
	switch game {
	case "2048", "snake":
		return rankMaximum, "个人最高分，分数越高越好" + tie, true
	case "memory":
		return rankMinimum, "个人最少步数，步数越少越好" + tie, true
	case "tidecape":
		return rankMinimum, "个人最快完赛时间（毫秒），时间越短越好" + tie, true
	}
	if puzzles.Factories[game] != nil {
		return rankMaximum, "个人最高通关分，分数越高越好" + tie, true
	}
	if roomSeats(game) > 0 {
		return rankPoints, "累计积分（胜 3、平 1、负 0）" + tie, true
	}
	return 0, "", false
}
func (mode rankMode) combine(existing int64, value int) int64 {
	switch mode {
	case rankMaximum:
		return max(existing, int64(value))
	case rankMinimum:
		return min(existing, int64(value))
	default:
		return existing + int64(value)
	}
}
func (mode rankMode) valid(value int) bool {
	switch mode {
	case rankPoints:
		return value == 0 || value == 1 || value == 3
	case rankMinimum:
		return value > 0 && int64(value) <= 2147483647
	default:
		return value >= 0 && int64(value) <= 2147483647
	}
}

type rankScore struct {
	player       string
	value, order int64
	message      string
}
type arcadeRanks struct {
	db       *sql.DB
	mu       sync.Mutex
	order    int64
	profiles map[string]string
	matches  map[[2]string]bool
	scores   map[string]map[string]*rankScore
}

func newArcadeRanks(db *sql.DB) *arcadeRanks {
	return &arcadeRanks{db: db, profiles: make(map[string]string), matches: make(map[[2]string]bool), scores: make(map[string]map[string]*rankScore)}
}

func rankIdentity(w http.ResponseWriter, r *http.Request) string {
	const name = "hub_arcade_visitor"
	token := ""
	if cookie, err := r.Cookie(name); err == nil && len(cookie.Value) == 32 {
		if _, err := hex.DecodeString(cookie.Value); err == nil {
			token = strings.ToLower(cookie.Value)
		}
	}
	if token == "" {
		token = raceKey()
		http.SetCookie(w, &http.Cookie{Name: name, Value: token, Path: "/", HttpOnly: true, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteLaxMode, MaxAge: 365 * 24 * 3600})
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func rankDisplayName(player, nickname string) string {
	if nickname != "" {
		return nickname
	}
	sum := sha256.Sum256([]byte("visitor-name:" + player))
	return "访客" + strings.ToUpper(hex.EncodeToString(sum[:3]))
}

var errRankMessage = errors.New("只有当前排行榜前三名可以编辑留言")
var errRankData = errors.New("成绩参数无效")

func (s *arcadeRanks) record(game, match string, results []rankResult) error {
	mode, _, ok := rankRules(game)
	if !ok || len(match) == 0 || len(match) > 200 || len(results) == 0 || len(results) > 6 {
		return errRankData
	}
	// Multiple seats on one browser produce one achievement for that visitor.
	ordered := make([]rankResult, 0, len(results))
	positions := make(map[string]int)
	for _, r := range results {
		if r.Player == "" || len(r.Player) > 128 || !mode.valid(r.Value) {
			return errRankData
		}
		if i, seen := positions[r.Player]; seen {
			if mode == rankMinimum {
				ordered[i].Value = min(ordered[i].Value, r.Value)
			} else {
				ordered[i].Value = max(ordered[i].Value, r.Value)
			}
			continue
		}
		positions[r.Player] = len(ordered)
		ordered = append(ordered, r)
	}
	if s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		return s.recordSQL(ctx, game, match, ordered, mode)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := [2]string{game, match}
	if s.matches[key] {
		return nil
	}
	if s.scores[game] == nil {
		s.scores[game] = make(map[string]*rankScore)
	}
	for _, r := range ordered {
		row := s.scores[game][r.Player]
		if row == nil {
			s.order++
			s.scores[game][r.Player] = &rankScore{player: r.Player, value: int64(r.Value), order: s.order}
		} else {
			row.value = mode.combine(row.value, r.Value)
		}
	}
	s.matches[key] = true
	return nil
}

func (s *arcadeRanks) boardMemory(game, player string, mode rankMode, metric string, edit *rankEdit) (rankBoard, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := make([]*rankScore, 0, len(s.scores[game]))
	for _, r := range s.scores[game] {
		rows = append(rows, r)
	}
	slices.SortFunc(rows, func(a, b *rankScore) int {
		if a.value == b.value {
			if a.order < b.order {
				return -1
			}
			if a.order > b.order {
				return 1
			}
			return 0
		}
		if (a.value < b.value) == (mode == rankMinimum) {
			return -1
		}
		return 1
	})
	if edit != nil {
		if edit.Message != nil {
			i := slices.IndexFunc(rows[:min(len(rows), 3)], func(row *rankScore) bool { return row.player == player })
			if i < 0 {
				return rankBoard{}, errRankMessage
			}
			rows[i].message = *edit.Message
		}
		if edit.Nickname != nil {
			s.profiles[player] = *edit.Nickname
		}
	}
	b := rankBoard{Entries: []rankEntry{}, Metric: metric, Me: rankEntry{Nickname: rankDisplayName(player, s.profiles[player])}}
	for i, row := range rows {
		entry := rankEntry{Rank: i + 1, Nickname: rankDisplayName(row.player, s.profiles[row.player]), Score: row.value, Message: row.message}
		if i < 10 {
			b.Entries = append(b.Entries, entry.public())
		}
		if row.player == player {
			b.Me = entry
		}
	}
	return b, nil
}

func rankValidText(value *string, limit int, allowEmpty bool) bool {
	if value == nil {
		return true
	}
	*value = strings.TrimSpace(*value)
	return (allowEmpty || *value != "") && utf8.ValidString(*value) && utf8.RuneCountInString(*value) <= limit && strings.IndexFunc(*value, unicode.IsControl) < 0
}
func (s *arcadeRanks) handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(code int, msg string) {
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]string{"error": msg})
	}
	game := r.URL.Query().Get("game")
	var edit *rankEdit
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if media != "application/json" {
			fail(415, "请使用 JSON 提交")
			return
		}
		edit = &rankEdit{}
		if !readWorldJSON(w, r, 2048, edit) || (edit.Nickname == nil && edit.Message == nil) || !rankValidText(edit.Nickname, 16, false) || !rankValidText(edit.Message, 80, true) || (game != "" && game != edit.Game) {
			fail(400, "请填写有效的游戏、昵称（最多 16 字）或留言（最多 80 字）")
			return
		}
		game = edit.Game
	default:
		w.Header().Set("Allow", "GET, POST")
		fail(405, "不支持的排行榜操作")
		return
	}
	mode, metric, ok := rankRules(game)
	if !ok {
		fail(400, "请选择有效的游戏")
		return
	}
	player := rankIdentity(w, r)
	var b rankBoard
	var err error
	if s.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		b, err = s.boardSQL(ctx, game, player, mode, metric, edit)
	} else {
		b, err = s.boardMemory(game, player, mode, metric, edit)
	}
	if errors.Is(err, errRankMessage) {
		fail(403, err.Error())
		return
	}
	if err != nil {
		fail(503, "排行榜暂时不可用，请稍后重试")
		return
	}
	json.NewEncoder(w).Encode(b)
}
