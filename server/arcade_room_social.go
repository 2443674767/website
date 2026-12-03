package main

import (
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type arcadeChatMessage struct {
	ID    int    `json:"id"`
	Round int    `json:"round"`
	Side  int    `json:"side"`
	Text  string `json:"text,omitempty"`
	Emoji string `json:"emoji,omitempty"`
	key   string
	sent  time.Time
}

var roomEmoji = []string{"👍", "🎉", "😄", "🤔", "👏", "💪"}

func (room *arcadeRoom) appendChat(side int, req arcadeRequest, now time.Time) (int, string) {
	text := strings.TrimSpace(req.Text)
	if !arcadeClientToken.MatchString(req.MessageID) || (text == "") == (req.Emoji == "") || utf8.RuneCountInString(text) > 140 || strings.IndexFunc(text, unicode.IsControl) >= 0 || (req.Emoji != "" && !slices.Contains(roomEmoji, req.Emoji)) {
		return http.StatusBadRequest, "请输入 1 至 140 字的单行消息，或选择一个房间表情"
	}
	recent := 0
	for _, msg := range room.chat {
		if msg.Side != side {
			continue
		}
		if msg.key == req.MessageID {
			return http.StatusOK, ""
		}
		if now.Sub(msg.sent) < 8*time.Second {
			recent++
		}
	}
	if recent >= 5 {
		return http.StatusTooManyRequests, "消息发得太快，请稍候再发"
	}
	room.chatSeq++
	room.chat = append(room.chat, arcadeChatMessage{ID: room.chatSeq, Side: side, Round: room.round, Text: text, Emoji: req.Emoji, key: req.MessageID, sent: now})
	const historyLimit = 40
	if len(room.chat) > historyLimit {
		room.chat = slices.Delete(room.chat, 0, len(room.chat)-historyLimit)
	}
	return http.StatusOK, ""
}
func (room *arcadeRoom) startPlay() {
	room.Status = "playing"
	if roomSeats(room.game) > 2 {
		room.Scores = make([]int, len(room.tokens))
		if f := partyFactories[room.game]; f != nil {
			room.party = f(room.game, len(room.tokens), &room.arcadePosition)
		}
	}
	room.revision++
}
func (room *arcadeRoom) restartIfReady() {
	if room.rankPending || len(room.ready) != len(room.tokens) || (room.Status != "won" && room.Status != "draw") {
		return
	}
	room.round++
	room.ready = nil
	room.matchID = raceKey()
	room.settlement = nil
	room.retryScheduled = false
	room.party = nil
	room.arcadePosition = newArcadePosition(room.game)
	room.startPlay()
}

// The settlement mutex serializes duplicate writes without holding the room map lock.
// A failed settlement stays attached to this round and prevents expiry or replacement.
func (s *arcadeService) settleResponse(view arcadeResponse) any {
	err := view.settlement.save(s.ranks)
	s.mu.Lock()
	defer s.mu.Unlock()
	room := s.rooms[view.Room]
	if room == nil || room != view.origin {
		return view
	}
	if room.settlement == view.settlement {
		room.settling = false
		if err != nil {
			if !room.retryScheduled {
				room.retryScheduled = true
				time.AfterFunc(15*time.Second, func() { s.retryRoomSettlement(view.Room, view.settlement) })
			}
		} else {
			room.rankPending = false
			room.restartIfReady()
		}
	}
	if view.Side > len(room.tokens) {
		return view
	}
	_, response := room.response(view.Side, false, time.Now())
	if latest, ok := response.(arcadeResponse); ok {
		latest.Token = view.Token
		return latest
	}
	return view
}
func (s *arcadeService) retryRoomSettlement(code string, settlement *arcadeSettlement) {
	s.mu.Lock()
	room := s.rooms[code]
	if room == nil || room.settlement != settlement || !room.rankPending || room.settling {
		s.mu.Unlock()
		return
	}
	room.retryScheduled = false
	room.settling = true
	s.mu.Unlock()
	s.settleResponse(arcadeResponse{origin: room, Room: code, Side: 1, settlement: settlement})
}
