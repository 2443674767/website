package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"personalhub/server/puzzles"
)

var errAdviceProgress = errors.New("游戏进度格式无效，请刷新当前游戏后重试")

type adviceAction struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}
type localAdvice struct {
	Mode       string          `json:"mode,omitempty"`
	Round      int             `json:"round,omitempty"`
	Turn       int             `json:"turn,omitempty"`
	Status     string          `json:"status,omitempty"`
	Score      int             `json:"score"`
	Steps      int             `json:"steps"`
	Difficulty string          `json:"difficulty,omitempty"`
	Cols       int             `json:"cols,omitempty"`
	Actions    []adviceAction  `json:"actions,omitempty"`
	Hint       string          `json:"hint,omitempty"`
	Board      json.RawMessage `json:"board,omitempty"`
	Done       bool            `json:"done,omitempty"`
	Won        bool            `json:"won,omitempty"`
}

func adviceDecode(raw json.RawMessage, dst any) bool {
	return len(raw) > 0 && string(raw) != "null" && decodeWorldJSON(bytes.NewReader(raw), dst)
}
func adviceWord(s string, limit int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit && !strings.ContainsRune(s, 0)
}
func adviceIndices(values []int, max int) bool {
	seen := map[int]bool{}
	for _, n := range values {
		if n < 0 || n >= max || seen[n] {
			return false
		}
		seen[n] = true
	}
	return true
}
func puzzleAdviceBoard(p *localAdvice) bool {
	var b struct {
		Legend   [][]string `json:"legend"`
		Rows     [][]int    `json:"rows"`
		Playable []int      `json:"playable"`
	}
	if !adviceDecode(p.Board, &b) || len(b.Legend) > 150 || len(b.Rows) > 35 || p.Cols < 1 || p.Cols > 35 || len(p.Actions) > 80 {
		return false
	}
	for _, entry := range b.Legend {
		if len(entry) != 2 || !adviceWord(entry[0], 96) || !adviceWord(entry[1], 24) {
			return false
		}
	}
	count := 0
	for i, row := range b.Rows {
		if len(row) == 0 || len(row) > p.Cols || (i < len(b.Rows)-1 && len(row) != p.Cols) {
			return false
		}
		for _, cell := range row {
			if cell < 0 || cell >= len(b.Legend) {
				return false
			}
		}
		count += len(row)
	}
	if count > 600 || count == 0 && (!p.Done || p.Won) || !adviceIndices(b.Playable, count) {
		return false
	}
	for _, a := range p.Actions {
		if a.ID < 0 || a.ID > 100000 || !adviceWord(a.Text, 64) {
			return false
		}
	}
	p.Board, _ = json.Marshal(b)
	return slices.Contains([]string{"standard", "easy", "normal", "hard"}, p.Difficulty) && adviceWord(p.Hint, 220)
}
func soloAdviceBoard(game string, p *localAdvice) bool {
	switch game {
	case "gomoku", "2048":
		var nums []int
		if !adviceDecode(p.Board, &nums) {
			return false
		}
		if game == "gomoku" {
			if len(nums) != 225 || (p.Mode != "ai" && p.Mode != "local") || p.Turn < 0 || p.Turn > 2 {
				return false
			}
			for _, n := range nums {
				if n < 0 || n > 2 {
					return false
				}
			}
		} else {
			if len(nums) != 16 {
				return false
			}
			for _, n := range nums {
				if n < 0 || n > 1<<30 || n == 1 || n&(n-1) != 0 {
					return false
				}
			}
		}
		p.Board, _ = json.Marshal(nums)
	case "snake":
		var b struct {
			Cols    int    `json:"cols"`
			Body    []int  `json:"body"`
			Heading string `json:"heading"`
			Food    *int   `json:"food"`
		}
		if !adviceDecode(p.Board, &b) || b.Cols != 16 || len(b.Body) < 1 || len(b.Body) > 256 || !adviceIndices(b.Body, 256) || !slices.Contains([]string{"left", "up", "right", "down"}, b.Heading) {
			return false
		}
		if b.Food != nil && (*b.Food < 0 || *b.Food >= 256 || slices.Contains(b.Body, *b.Food)) {
			return false
		}
		p.Board, _ = json.Marshal(b)
	case "memory":
		var b struct {
			Faces   []*string `json:"faces"`
			Matched []int     `json:"matched"`
		}
		if !adviceDecode(p.Board, &b) || len(b.Faces) != 16 || len(b.Matched)%2 != 0 || !adviceIndices(b.Matched, 16) {
			return false
		}
		visible := 0
		for i, f := range b.Faces {
			if f == nil {
				if slices.Contains(b.Matched, i) {
					return false
				}
				continue
			}
			visible++
			if !slices.Contains([]string{"星星", "爱心", "月亮", "宝石", "小花", "音符", "闪电", "太阳"}, *f) {
				return false
			}
		}
		if visible > len(b.Matched)+2 {
			return false
		}
		p.Board, _ = json.Marshal(b)
	case "tidecape":
		var b struct {
			Humans int `json:"humans"`
			Racers []struct {
				Name     string `json:"name"`
				Rank     int    `json:"rank"`
				Lap      int    `json:"lap"`
				NextGate int    `json:"nextGate"`
				Speed    int    `json:"speedKmh"`
				Item     string `json:"item"`
				Seconds  int    `json:"lapSeconds"`
			} `json:"racers"`
		}
		if !adviceDecode(p.Board, &b) || b.Humans < 1 || b.Humans > 2 || len(b.Racers) != 4 {
			return false
		}
		for _, r := range b.Racers {
			if !slices.Contains([]string{"P1", "P2", "岩隼", "白浪", "琥珀", "鸢尾"}, r.Name) || r.Rank < 1 || r.Rank > 4 || r.Lap < 0 || r.NextGate < 0 || r.NextGate > 5 || r.Speed < 0 || r.Speed > 230 || r.Seconds < 0 || !slices.Contains([]string{"", "pulse", "shield", "slick"}, r.Item) {
				return false
			}
		}
		p.Board, _ = json.Marshal(b)
	default:
		return false
	}
	return true
}

func soloAdviceState(game string, raw json.RawMessage) (json.RawMessage, int, error) {
	puzzle := puzzles.Factories[game] != nil
	if !puzzle && !slices.Contains([]string{"gomoku", "2048", "snake", "memory", "tidecape"}, game) {
		return nil, 0, errAdviceProgress
	}
	if len(raw) == 0 && game != "gomoku" {
		return json.RawMessage(`{"source":"local","status":"未提供局面"}`), 0, nil
	}
	var p localAdvice
	if !adviceDecode(raw, &p) || p.Round < 0 || p.Score < 0 || p.Steps < 0 || !adviceWord(p.Status, 32) {
		return nil, 0, errAdviceProgress
	}
	if puzzle {
		if p.Mode != "" || !puzzleAdviceBoard(&p) {
			return nil, 0, errAdviceProgress
		}
	} else if len(p.Actions) > 0 || p.Hint != "" || p.Difficulty != "" || p.Cols != 0 || (game != "gomoku" && p.Mode != "") || !soloAdviceBoard(game, &p) {
		return nil, 0, errAdviceProgress
	}
	// Re-encode the typed envelope. Each nested board has also passed an exact
	// game-specific field schema. No client token, seed, deck or history is accepted.
	state, _ := json.Marshal(struct {
		Source string `json:"source"`
		localAdvice
	}{"local", p})
	return state, p.Round, nil
}
