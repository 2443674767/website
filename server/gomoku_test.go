package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

type gomokuReply struct {
	Room, Game, Token, Status, Error string
	Board                            []int
	Side, Turn, Winner, Players      int
	Scores, Legal                    []int
}

func gomokuPost(h http.Handler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/world/gomoku", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func gomokuCall(t *testing.T, h http.Handler, code int, payload string, args ...any) gomokuReply {
	t.Helper()
	return gameCall(t, h, "/api/world/gomoku", code, payload, args...)
}

func gameCall(t *testing.T, h http.Handler, path string, code int, payload string, args ...any) gomokuReply {
	t.Helper()
	req := httptest.NewRequest("POST", path, strings.NewReader(fmt.Sprintf(payload, args...)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var result gomokuReply
	if w.Code != code || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatalf("expected HTTP %d, got %d: %s", code, w.Code, w.Body.String())
	}
	if code != 200 && result.Error == "" {
		t.Fatal("missing error message")
	}
	return result
}

const (
	gomokuMove  = `{"action":"move","room":%q,"token":%q,"x":%d,"y":%d}`
	gomokuJoin  = `{"action":"join","room":%q}`
	gomokuState = `{"action":"state","room":%q,"token":%q}`
)

func TestGomokuTwoPlayers(t *testing.T) {
	h := routes(nil, "", modelResolver{}, nil)
	a := gomokuCall(t, h, 200, `{"action":"create"}`)
	if !regexp.MustCompile(`^[0-9]{4}$`).MatchString(a.Room) || a.Side != 1 || a.Status != "waiting" || len(a.Board) != 225 || a.Token == "" || a.Turn != 1 {
		t.Fatal("invalid initial room")
	}
	gomokuCall(t, h, 409, gomokuMove, a.Room, a.Token, 0, 0)
	gomokuCall(t, h, 403, gomokuState, a.Room, "")
	b := gomokuCall(t, h, 200, gomokuJoin, a.Room)
	if b.Side != 2 || b.Token == a.Token || b.Token == "" || b.Status != "playing" {
		t.Fatal("invalid second seat")
	}
	gomokuCall(t, h, 409, gomokuJoin, a.Room)
	gomokuCall(t, h, 409, gomokuMove, a.Room, b.Token, 0, 0)
	gomokuCall(t, h, 403, gomokuMove, a.Room, "invalid", 0, 0)
	gomokuCall(t, h, 400, `{"action":"move","room":%q,"token":%q,"y":0}`, a.Room, a.Token)
	gomokuCall(t, h, 400, gomokuMove, a.Room, a.Token, -1, 7)
	gomokuCall(t, h, 400, gomokuMove, a.Room, a.Token, 8, 15)
	for i := 0; i < 5; i++ {
		move := gomokuCall(t, h, 200, gomokuMove, a.Room, a.Token, 14-i, 10+i)
		if move.Board[(10+i)*15+14-i] != 1 || move.Token != "" {
			t.Fatal("move not recorded at requested coordinates")
		}
		if i == 4 {
			break
		}
		gomokuCall(t, h, 409, gomokuMove, a.Room, b.Token, 14-i, 10+i)
		gomokuCall(t, h, 200, gomokuMove, a.Room, b.Token, i, 0)
	}
	last := gomokuCall(t, h, 200, gomokuState, a.Room, b.Token)
	if last.Status != "won" || last.Winner != 1 || last.Token != "" {
		t.Fatal("missing final result")
	}
	gomokuCall(t, h, 409, gomokuMove, a.Room, b.Token, 7, 7)
}

func TestGomokuConcurrentRetries(t *testing.T) {
	h := routes(nil, "", modelResolver{}, nil)
	const host = "3d3b6cf8-5fdc-46d5-a864-97224c2f455d"
	const guest = "2915dc88a95ceaafc9c7bc0209128ebd"
	create := `{"action":"create","token":%q}`
	a := gomokuCall(t, h, 200, create, host)
	a2 := gomokuCall(t, h, 200, create, host)
	if a.Room != a2.Room || a.Token != host || a2.Token != host {
		t.Fatal("retry lost room")
	}
	join := `{"action":"join","room":%q,"token":%q}`
	b := gomokuCall(t, h, 200, join, strings.ToLower(a.Room), guest)
	b2 := gomokuCall(t, h, 200, join, a.Room, guest)
	if b.Side != 2 || b2.Side != 2 || b.Token != guest || b2.Token != guest {
		t.Fatal("retry lost guest seat")
	}
	results := make(chan int, 2)
	for x := 0; x < 2; x++ {
		go func() { results <- gomokuPost(h, fmt.Sprintf(gomokuMove, a.Room, host, x, 2)).Code }()
	}
	first, second := <-results, <-results
	if !((first == 200 && second == 409) || (first == 409 && second == 200)) {
		t.Fatalf("simultaneous moves got %d and %d", first, second)
	}
	view := gomokuCall(t, h, 200, gomokuState, a.Room, guest)
	if view.Board[30]+view.Board[31] != 1 || view.Turn != 2 {
		t.Fatal("simultaneous host moves bypassed turn")
	}
}

func TestGomokuDraw(t *testing.T) {
	h := routes(nil, "", modelResolver{}, nil)
	a := gomokuCall(t, h, 200, `{"action":"create"}`)
	b := gomokuCall(t, h, 200, gomokuJoin, a.Room)
	var black, white []int
	// Alternating pairs in each row, shifted two places in adjacent rows.
	for i := 0; i < 225; i++ {
		if (i%15+2*(i/15))%4 < 2 {
			black = append(black, i)
		} else {
			white = append(white, i)
		}
	}
	var last gomokuReply
	for i, cell := range black {
		last = gomokuCall(t, h, 200, gomokuMove, a.Room, a.Token, cell%15, cell/15)
		if i < len(white) {
			cell = white[i]
			gomokuCall(t, h, 200, gomokuMove, a.Room, b.Token, cell%15, cell/15)
		}
	}
	if last.Status != "draw" || last.Winner != 0 {
		t.Fatal("full board should be a draw")
	}
}

func TestGomokuExpiredRoom(t *testing.T) {
	s := &arcadeService{rooms: make(map[string]*arcadeRoom)}
	h := s.handler("gomoku")
	a := gomokuCall(t, h, 200, `{"action":"create"}`)
	s.rooms[a.Room].expires = time.Now().Add(-time.Second)
	gomokuCall(t, h, 404, gomokuState, a.Room, a.Token)
	gomokuCall(t, h, 404, gomokuJoin, a.Room)
}

func TestGomokuFiveInAllDirections(t *testing.T) {
	for _, direction := range [][2]int{{1, 0}, {0, 1}, {1, 1}, {1, -1}} {
		room := arcadeRoom{arcadePosition: newArcadePosition("gomoku")}
		room.Status, room.Turn = "playing", 2
		for _, step := range []int{-2, -1, 1, 2} {
			x, y := 7+direction[0]*step, 7+direction[1]*step
			room.moveGomoku(&x, &y, 2)
		}
		if room.Status != "playing" {
			t.Fatalf("premature win in direction %v", direction)
		}
		mid := 7
		room.moveGomoku(&mid, &mid, 2)
		if room.Status != "won" || room.Winner != 2 {
			t.Fatalf("missed five in direction %v", direction)
		}
	}
}
