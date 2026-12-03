package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

const arcadeURL = "/api/world/arcade"

func TestArcadeSharesCodesAndSeatsWithGomoku(t *testing.T) {
	h := routes(nil, "", modelResolver{}, nil)
	const owner = "3d3b6cf8-5fdc-46d5-a864-97224c2f455d"
	a := gomokuCall(t, h, 200, `{"action":"create","token":%q}`, owner)
	seen := map[string]bool{a.Room: true}
	for _, game := range []string{"connect4", "reversi", "dice"} {
		create := `{"action":"create","game":%q,"token":%q}`
		room := gameCall(t, h, arcadeURL, 200, create, game, owner)
		if !regexp.MustCompile(`^[0-9]{4}$`).MatchString(room.Room) || seen[room.Room] || room.Game != game || room.Players != 1 {
			t.Fatalf("bad room for %s: %+v", game, room)
		}
		seen[room.Room] = true
		retry := gameCall(t, h, arcadeURL, 200, create, game, owner)
		if retry.Room != room.Room {
			t.Fatal("create retry changed room")
		}
		req := httptest.NewRequest("POST", arcadeURL, strings.NewReader(fmt.Sprintf(`{"action":"lookup","room":%q}`, room.Room)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var public map[string]string
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &public) != nil || len(public) != 2 || public["game"] != game || public["room"] != room.Room {
			t.Fatalf("public lookup: %s", w.Body.String())
		}
		gomokuCall(t, h, 404, gomokuJoin, room.Room)
		gameCall(t, h, arcadeURL, 404, `{"action":"join","game":"gomoku","room":%q}`, room.Room)
		guest := gameCall(t, h, arcadeURL, 200, gomokuJoin, room.Room)
		if guest.Side != 2 || guest.Players != 2 {
			t.Fatal("lookup took a seat")
		}
		switch game {
		case "connect4":
			m := gameCall(t, h, arcadeURL, 200, `{"action":"move","room":%q,"token":%q,"x":3}`, room.Room, owner)
			if len(m.Board) != 42 || m.Board[38] != 1 {
				t.Fatal("connect four move not applied")
			}
		case "reversi":
			if len(guest.Board) != 64 || len(guest.Legal) != 4 {
				t.Fatal("reversi opening unavailable")
			}
			cell := guest.Legal[0]
			m := gameCall(t, h, arcadeURL, 200, gomokuMove, room.Room, owner, cell%8, cell/8)
			if m.Board[cell] != 1 || m.Turn != 2 {
				t.Fatal("reversi move not applied")
			}
		}
	}
	gameCall(t, h, arcadeURL, 200, gomokuJoin, a.Room)
	if got := gomokuCall(t, h, 200, gomokuState, a.Room, owner); got.Players != 2 || got.Status != "playing" {
		t.Fatal("legacy and arcade seats disconnected")
	}
	gameCall(t, h, arcadeURL, 400, `{"action":"create","game":"other"}`)
	gameCall(t, h, arcadeURL, 400, `{"action":"create"}`)
	for _, code := range []string{"123", "12345", "abcd", "１２３４", " " + a.Room, a.Room + " "} {
		gameCall(t, h, arcadeURL, 400, gomokuJoin, code)
	}
}

func TestArcadeDiceHostStartsWithTwoToFourSeats(t *testing.T) {
	h := routes(nil, "", modelResolver{}, nil)
	start := `{"action":"start","room":%q,"token":%q}`
	move := `{"action":"move","room":%q,"token":%q,"choice":%q}`
	for seats := 2; seats <= 4; seats++ {
		a := gameCall(t, h, arcadeURL, 200, `{"action":"create","game":"dice"}`)
		gameCall(t, h, arcadeURL, 409, start, a.Room, a.Token)
		guest := gameCall(t, h, arcadeURL, 200, gomokuJoin, a.Room)
		gameCall(t, h, arcadeURL, 403, start, a.Room, guest.Token)
		for i := 2; i < seats; i++ {
			gameCall(t, h, arcadeURL, 200, gomokuJoin, a.Room)
		}
		if seats == 4 {
			gameCall(t, h, arcadeURL, 409, gomokuJoin, a.Room)
		}
		gameCall(t, h, arcadeURL, 409, move, a.Room, a.Token, "roll")
		playing := gameCall(t, h, arcadeURL, 200, start, a.Room, a.Token)
		if playing.Status != "playing" || playing.Turn != 1 || len(playing.Scores) != seats {
			t.Fatalf("bad dice start %+v", playing)
		}
		gameCall(t, h, arcadeURL, 409, gomokuJoin, a.Room)
		gameCall(t, h, arcadeURL, 409, move, a.Room, guest.Token, "roll")
		gameCall(t, h, arcadeURL, 200, move, a.Room, a.Token, "roll")
		retry := gameCall(t, h, arcadeURL, 200, `{"action":"join","room":%q,"token":%q}`, a.Room, guest.Token)
		if retry.Side != 2 || retry.Players != seats {
			t.Fatal("lost seat on reconnect")
		}
	}
}

func TestArcadeCapacityLookupAndExpiry(t *testing.T) {
	s := &arcadeService{rooms: make(map[string]*arcadeRoom)}
	h := s.handler("")
	now := time.Now()
	for i := 0; i < arcadeRoomLimit; i++ {
		code := fmt.Sprintf("%04d", i)
		s.rooms[code] = &arcadeRoom{code: code, game: "dice", arcadePosition: newArcadePosition("dice"), tokens: []string{fmt.Sprintf("%032x", i+1)}, expires: now.Add(time.Minute)}
	}
	gameCall(t, h, arcadeURL, 503, `{"action":"create","game":"reversi"}`)
	known := s.rooms["0007"]
	deadline := known.expires
	lookup := gameCall(t, h, arcadeURL, 200, `{"action":"lookup","room":"0007"}`)
	if lookup.Room != "0007" || !known.expires.Equal(deadline) {
		t.Fatal("lookup changed code or extended room lifetime")
	}
	recovered := gameCall(t, h, arcadeURL, 200, `{"action":"create","game":"dice","token":%q}`, known.tokens[0])
	if recovered.Room != "0007" || recovered.Side != 1 {
		t.Fatal("room owner lost seat at capacity")
	}
	joined := gameCall(t, h, arcadeURL, 200, gomokuJoin, "0007")
	if joined.Room != "0007" || joined.Side != 2 {
		t.Fatal("room lost leading zeros")
	}
	s.rooms["0001"].expires = now
	other := gameCall(t, h, arcadeURL, 200, `{"action":"create","game":"reversi"}`)
	if other.Room == "0007" || len(s.rooms) != arcadeRoomLimit {
		t.Fatal("failed to reclaim expired capacity")
	}
}
