package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestArcadeAdviceSeatIsolationAndStaleProgress(t *testing.T) {
	var forwarded string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer service-only" || r.Header.Get("Cookie") != "" {
			t.Fatal("upstream authentication")
		}
		b, _ := io.ReadAll(r.Body)
		forwarded = string(b)
		io.WriteString(w, `{"answer":"先看自己的手牌。"}`)
	}))
	defer provider.Close()
	s := &arcadeService{rooms: map[string]*arcadeRoom{}}
	host := strings.Repeat("a", 32)
	guest := strings.Repeat("b", 32)
	_, res := s.exchange(arcadeRequest{Action: "create", Game: "crazy8", Token: host})
	room := res.(arcadeResponse).Room
	s.exchange(arcadeRequest{Action: "join", Room: room, Token: guest})
	_, res = s.exchange(arcadeRequest{Action: "start", Room: room, Token: host})
	view := res.(arcadeResponse)
	handler := newArcadeAdvice(s, provider.URL, "service-only")
	call := func(body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/world/arcade/advice", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("want %d got %d %s", want, w.Code, w.Body)
		}
		return w
	}
	req := func(token, progress string) string {
		return fmt.Sprintf(`{"game":"crazy8","room":%q,"token":%q,"progress":%s,"question":"下一步？"}`, room, token, progress)
	}
	call(req(strings.Repeat("c", 32), `{}`), 403)
	call(req(host, `{"round":102}`), 409)
	call(req(host, `{"board":[1]}`), 400)
	call(`{"game":"crazy8","question":"x","progress":{"mode":"local"}}`, 403)
	w := call(req(guest, `{}`), 200)
	if strings.Contains(forwarded, guest) || strings.Contains(forwarded, host) || strings.Contains(forwarded, `"chat"`) || strings.Contains(forwarded, `"room":`) || strings.Contains(forwarded, "service-only") {
		t.Fatal("private fields included", forwarded)
	}
	var sent struct {
		State struct {
			Side   int
			Detail cardPartyView
		}
	}
	json.Unmarshal([]byte(forwarded), &sent)
	_, g := s.exchange(arcadeRequest{Action: "state", Room: room, Token: guest})
	guestView := g.(arcadeResponse)
	var own cardPartyView
	json.Unmarshal(guestView.Detail, &own)
	if sent.State.Side != 2 || fmt.Sprint(own.Hand) != fmt.Sprint(sent.State.Detail.Hand) {
		t.Fatal("wrong hand")
	}
	var reply struct {
		Round, Revision int
		Answer          string
	}
	json.Unmarshal(w.Body.Bytes(), &reply)
	if reply.Round != view.Round || reply.Revision != view.Revision || reply.Answer == "" {
		t.Fatal(reply)
	}
}

func TestArcadeAdviceLocalPrivacy(t *testing.T) {
	for _, v := range []struct {
		game, progress string
		valid          bool
	}{
		{"2048", `{"round":1,"board":[2,0,0,0,0,0,0,0,4,0,0,0,0,0,0,0]}`, true},
		{"2048", `{"board":[3]}`, false},
		{"snake", `{"board":{"cols":16,"body":[118,117,116],"heading":"right","food":122}}`, true},
		{"snake", `{"board":{"cols":16,"body":[1],"heading":"up","food":999}}`, false},
		{"memory", `{"board":{"deck":[1,2]}}`, false},
		{"gomoku", `{"mode":"online","board":[]}`, false},
		{"maze", `{"difficulty":"normal","cols":2,"board":{"legend":[["墙","wall"]],"rows":[[0,0]],"playable":[]},"actions":[],"steps":0}`, true},
		{"maze", `{"seed":123,"board":{}}`, false},
	} {
		_, _, err := soloAdviceState(v.game, json.RawMessage(v.progress))
		if (err == nil) != v.valid {
			t.Fatal(v.game, err)
		}
	}
}

func TestArcadeAdviceEveryOnlineGameUsesCurrentSeat(t *testing.T) {
	games := []string{"gomoku", "connect4", "reversi", "dice"}
	for game := range partyFactories {
		games = append(games, game)
	}
	s := &arcadeService{rooms: map[string]*arcadeRoom{}}
	h := newArcadeAdvice(s, "", "").(*arcadeAdvice)
	for _, game := range games {
		t.Run(game, func(t *testing.T) {
			host, guest := raceKey(), raceKey()
			_, created := s.exchange(arcadeRequest{Action: "create", Game: game, Token: host})
			code := created.(arcadeResponse).Room
			_, joined := s.exchange(arcadeRequest{Action: "join", Room: code, Token: guest})
			if joined.(arcadeResponse).Status == "waiting" {
				s.exchange(arcadeRequest{Action: "start", Room: code, Token: host})
			}
			for i, ticket := range []string{host, guest} {
				board, round, _, status, reason := h.roomState(adviceRequest{Game: game, Room: code, Token: ticket})
				if status != 200 || round != 1 || strings.Contains(string(board), host) || strings.Contains(string(board), guest) {
					t.Fatal(status, reason)
				}
				var fields map[string]json.RawMessage
				if json.Unmarshal(board, &fields) != nil || string(fields["side"]) != fmt.Sprint(i+1) {
					t.Fatal("missing own seat")
				}
				for _, key := range []string{"room", "chat", "token", "ready", "visitors", "settlement", "origin"} {
					if fields[key] != nil {
						t.Fatal(key)
					}
				}
			}
		})
	}
}
func TestArcadeAdviceQuotaBoundsAndRecovers(t *testing.T) {
	api := newArcadeAdvice(nil, "", "").(*arcadeAdvice)
	t0 := time.Unix(1, 0)
	for i := 0; i < 12; i++ {
		if !api.admit("one", t0) || api.admit("one", t0) {
			t.Fatal("parallel seat request", i)
		}
		api.release("one")
	}
	if api.admit("one", t0) || !api.admit("two", t0) || !api.admit("one", t0.Add(time.Minute)) {
		t.Fatal("request cap or reset")
	}
}
