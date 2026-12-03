package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestStandingsAwardOnlyWinningSeats(t *testing.T) {
	room := arcadeRoom{game: "boxes", matchID: "one", visitors: []string{"A", "B", "C"}, arcadePosition: arcadePosition{Status: "draw", Scores: []int{7, 7, 2}}}
	want := []rankResult{{"A", 1}, {"B", 1}, {"C", 0}}
	if got := room.finalStandings().results; !reflect.DeepEqual(want, got) {
		t.Fatal(got)
	}
	room.Status, room.Winner = "won", 3
	table := room.finalStandings()
	if table.results[2].Value != 3 || table.results[0].Value != 0 {
		t.Fatal(table.results)
	}
	ranks := newArcadeRanks(nil)
	for range 2 {
		if err := table.save(ranks); err != nil {
			t.Fatal(err)
		}
	}
	if ranks.scores["boxes"]["C"].value != 3 {
		t.Fatal("duplicate award")
	}
	room.visitors[1] = "A"
	if s := room.finalStandings(); len(s.results) != 0 || s.save(ranks) != nil {
		t.Fatal("same profile took multiple seats in a ranked match")
	}
}

func TestRoomResultReachesBothVisitorsHistory(t *testing.T) {
	api := httptest.NewServer(routes(nil, "test", modelResolver{}, nil))
	defer api.Close()
	var clients [2]*http.Client
	for i := range clients {
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		clients[i] = &http.Client{Jar: jar}
	}
	call := func(side int, body string) arcadeResponse {
		t.Helper()
		res, err := clients[side].Post(api.URL+"/api/world/arcade", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var room arcadeResponse
		if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&room) != nil {
			t.Fatalf("room returned HTTP %d", res.StatusCode)
		}
		return room
	}
	a := call(0, `{"action":"create","game":"nim"}`)
	b := call(1, fmt.Sprintf(`{"action":"join","room":%q}`, a.Room))
	call(0, fmt.Sprintf(`{"action":"start","room":%q,"token":%q}`, a.Room, a.Token))
	tokens := []string{a.Token, b.Token}
	for heap, n := range []int{1, 3, 5, 7} {
		call(heap%2, fmt.Sprintf(`{"action":"move","room":%q,"token":%q,"choice":"take","x":%d,"y":%d}`, a.Room, tokens[heap%2], heap, n))
	}
	for i, user := range clients {
		call(i, fmt.Sprintf(`{"action":"state","room":%q,"token":%q}`, a.Room, tokens[i]))
		res, err := user.Get(api.URL + "/api/world/arcade/ranks?game=nim")
		if err != nil {
			t.Fatal(err)
		}
		var board rankBoard
		err = json.NewDecoder(res.Body).Decode(&board)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || len(board.Entries) != 2 || board.Me.Score != int64(i*3) || board.Me.Rank != 2-i {
			t.Fatalf("visitor %d standings: %+v, err=%v", i, board, err)
		}
	}
}
