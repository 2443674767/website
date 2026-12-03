package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func socialCall(t *testing.T, h http.Handler, code int, req arcadeRequest) arcadeResponse {
	t.Helper()
	body, _ := json.Marshal(req)
	r := httptest.NewRequest("POST", "/api/world/arcade", strings.NewReader(string(body)))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != code {
		t.Fatalf("%s: expected %d, got %d: %s", req.Action, code, w.Code, w.Body.String())
	}
	var out arcadeResponse
	if code == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}
func TestArcadeRematchAllGameTypes(t *testing.T) {
	ids := []string{"gomoku", "connect4", "reversi", "dice"}
	for game := range partyFactories {
		ids = append(ids, game)
	}
	for _, game := range ids {
		t.Run(game, func(t *testing.T) {
			s := &arcadeService{rooms: map[string]*arcadeRoom{}}
			h := s.handler("")
			a := socialCall(t, h, 200, arcadeRequest{Action: "create", Game: game})
			b := socialCall(t, h, 200, arcadeRequest{Action: "join", Room: a.Room})
			if roomSeats(game) > 2 {
				socialCall(t, h, 200, arcadeRequest{Action: "start", Room: a.Room, Token: a.Token})
			}
			old := s.rooms[a.Room]
			match := old.matchID
			old.finish(1)
			req := arcadeRequest{Action: "rematch", Round: 1, Room: a.Room, Token: a.Token}
			first := socialCall(t, h, 200, req)
			dup := socialCall(t, h, 200, req)
			if len(first.Ready) != 1 || len(dup.Ready) != 1 || first.Status != "won" {
				t.Fatal("one seat restarted the game")
			}
			req.Token = b.Token
			next := socialCall(t, h, 200, req)
			if next.Status != "playing" || next.Round != 2 || next.Revision <= first.Revision || next.Winner != 0 || next.Room != a.Room || next.Side != 2 || old.matchID == match {
				t.Fatalf("next round invalid: %+v", next)
			}
			socialCall(t, h, 409, req)
			if roomSeats(game) > 2 && game != "dice" && len(next.Detail) == 0 {
				t.Fatal("new private game was not supplied")
			}
		})
	}
}
func TestArcadeChatRoomScopeHistoryAndReplay(t *testing.T) {
	s := &arcadeService{rooms: map[string]*arcadeRoom{}}
	h := s.handler("")
	a := socialCall(t, h, 200, arcadeRequest{Action: "create", Game: "gomoku"})
	b := socialCall(t, h, 200, arcadeRequest{Action: "join", Room: a.Room})
	q := arcadeRequest{Action: "chat", Room: a.Room, Token: "wrong", Text: "同房聊天", MessageID: raceKey()}
	socialCall(t, h, 403, q)
	q.Token = a.Token
	sent := socialCall(t, h, 200, q)
	duplicate := socialCall(t, h, 200, q)
	if len(sent.Chat) != 1 || len(duplicate.Chat) != 1 || sent.Revision != a.Revision {
		t.Fatal("duplicate message or game revision changed")
	}
	q.Text = ""
	q.Emoji = "👍"
	q.MessageID = raceKey()
	q.Token = b.Token
	socialCall(t, h, 200, q)
	seen := socialCall(t, h, 200, arcadeRequest{Action: "state", Room: a.Room, Token: a.Token})
	if len(seen.Chat) != 2 || seen.Chat[1].Side != 2 || seen.Chat[1].Emoji != "👍" {
		t.Fatal("peer emoji missing")
	}
	q.Emoji = "bogus"
	q.MessageID = raceKey()
	socialCall(t, h, 400, q)
	q.Emoji = ""
	q.Text = strings.Repeat("长", 141)
	socialCall(t, h, 400, q)
	other := socialCall(t, h, 200, arcadeRequest{Action: "create", Game: "dice"})
	if len(other.Chat) > 0 {
		t.Fatal("messages crossed rooms")
	}
	room := s.rooms[a.Room]
	now := time.Now()
	for i := range 70 {
		_, status := room.appendChat(1, arcadeRequest{Text: fmt.Sprint(i), MessageID: raceKey()}, now.Add(time.Duration(i+1)*time.Minute))
		if status != "" {
			t.Fatal(status)
		}
	}
	if len(room.chat) > 50 || room.chat[len(room.chat)-1].Text != "69" {
		t.Fatal("history unbounded or dropped new messages")
	}
}
func TestArcadeRematchWaitsForPreviousRankSave(t *testing.T) {
	db, _ := sql.Open("postgres", "")
	db.Close()
	s := &arcadeService{rooms: map[string]*arcadeRoom{}, ranks: newArcadeRanks(db)}
	h := s.handler("")
	a := socialCall(t, h, 200, arcadeRequest{Action: "create", Game: "gomoku"})
	b := socialCall(t, h, 200, arcadeRequest{Action: "join", Room: a.Room})
	for i := range 9 {
		x := i / 2
		y := i % 2
		token := a.Token
		if y == 1 {
			token = b.Token
		}
		socialCall(t, h, 200, arcadeRequest{Action: "move", Room: a.Room, Token: token, X: &x, Y: &y})
	}
	r := arcadeRequest{Action: "rematch", Room: a.Room, Token: a.Token, Round: 1}
	socialCall(t, h, 200, r)
	r.Token = b.Token
	waiting := socialCall(t, h, 200, r)
	if waiting.Round != 1 || !waiting.RankPending || waiting.Status != "won" {
		t.Fatal("cleared unpaid result")
	}
	for range 8 {
		_, raw := s.exchange(arcadeRequest{Action: "state", Room: a.Room, Token: a.Token})
		view := raw.(arcadeResponse)
		if view.settlement != nil || !view.RankPending {
			t.Fatal("poll retriggered failed settlement before retry delay")
		}
	}
	s.ranks = newArcadeRanks(nil)
	s.retryRoomSettlement(a.Room, s.rooms[a.Room].settlement)
	next := socialCall(t, h, 200, arcadeRequest{Action: "state", Room: a.Room, Token: b.Token})
	if next.Round != 2 || next.Status != "playing" || len(s.ranks.matches) != 1 {
		t.Fatal("recovered settlement not applied before replay")
	}
}

func TestArcadeLateSettlementCannotReadReplacementRoom(t *testing.T) {
	s := &arcadeService{rooms: make(map[string]*arcadeRoom), ranks: newArcadeRanks(nil)}
	old := &arcadeRoom{code: "4001", game: "gomoku", round: 1, tokens: []string{raceKey(), raceKey()}, arcadePosition: newArcadePosition("gomoku")}
	old.finish(1)
	payment := &arcadeSettlement{game: "gomoku", match: raceKey(), results: []rankResult{{"old-seat", 3}}}
	old.settlement = payment
	old.rankPending = true
	_, response := old.response(1, false, time.Now())
	oldView := response.(arcadeResponse)
	other := &arcadeRoom{code: old.code, game: "gofish", tokens: []string{raceKey(), raceKey()}, round: 1, arcadePosition: newArcadePosition("gofish")}
	other.startPlay()
	s.rooms[old.code] = other
	got := s.settleResponse(oldView).(arcadeResponse)
	if got.Game != "gomoku" || len(got.Detail) > 0 || got.origin != old {
		t.Fatal("old authenticated response crossed into replacement room")
	}
}

func TestArcadeChatRateLimitAndPrivateRoomState(t *testing.T) {
	s := &arcadeService{rooms: map[string]*arcadeRoom{}}
	h := s.handler("")
	a := socialCall(t, h, 200, arcadeRequest{Action: "create", Game: "gofish"})
	socialCall(t, h, 200, arcadeRequest{Action: "join", Room: a.Room})
	socialCall(t, h, 200, arcadeRequest{Action: "start", Room: a.Room, Token: a.Token})
	for i := range 6 {
		q := arcadeRequest{Action: "chat", Text: "你好", MessageID: raceKey(), Room: a.Room, Token: a.Token}
		status := 200
		if i == 5 {
			status = 429
		}
		view := socialCall(t, h, status, q)
		if status != 200 {
			continue
		}
		m, _ := json.Marshal(view.Chat)
		if strings.Contains(string(m), a.Token) || strings.Contains(string(m), q.MessageID) || strings.Contains(string(m), "hand") {
			t.Fatal("chat contains seat or private snapshot")
		}
	}
}

func TestArcadeSameSeatsScoreBothRoundsOnce(t *testing.T) {
	s := &arcadeService{rooms: map[string]*arcadeRoom{}, ranks: newArcadeRanks(nil)}
	h := s.handler("gomoku")
	a := socialCall(t, h, 200, arcadeRequest{Action: "create"})
	b := socialCall(t, h, 200, arcadeRequest{Action: "join", Room: a.Room})
	for round := 1; round <= 2; round++ {
		for i := range 9 {
			x, y := i/2, i%2
			token := a.Token
			if y == 1 {
				token = b.Token
			}
			socialCall(t, h, 200, arcadeRequest{Action: "move", Room: a.Room, Round: round, Token: token, X: &x, Y: &y})
		}
		for range 3 {
			socialCall(t, h, 200, arcadeRequest{Action: "state", Room: a.Room, Token: a.Token})
		}
		if len(s.ranks.matches) != round {
			t.Fatalf("round %d has %d settlements", round, len(s.ranks.matches))
		}
		if round == 1 {
			for _, token := range []string{a.Token, b.Token} {
				socialCall(t, h, 200, arcadeRequest{Action: "rematch", Round: 1, Room: a.Room, Token: token})
			}
		}
	}
	id := s.rooms[a.Room].visitors[0]
	if s.ranks.scores["gomoku"][id].value != 6 {
		t.Fatal("second victory did not earn another three points")
	}
}
