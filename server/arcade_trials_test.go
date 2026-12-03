package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTrialSnakeReplaysCollisionAndRejectsShortcuts(t *testing.T) {
	result, elapsed, ok := trialSnake(17, "RRRRRRRRRR")
	if !ok || result != 10 || elapsed < 2*time.Second {
		t.Fatal(result, elapsed, ok)
	}
	for _, moves := range []string{"L", "RR", "RRRRRRRRRRR", "X"} {
		if _, _, ok := trialSnake(17, moves); ok {
			t.Fatalf("accepted %q", moves)
		}
	}
}

func TestTrialTileSlideAwardsEachMergeOnce(t *testing.T) {
	initial := [16]int{2, 2, 2, 2, 2, 0, 2, 4}
	board, score := trialSlide(initial, 'L')
	if score != 12 || board != [16]int{4, 4, 0, 0, 4, 4} {
		t.Fatal(board, score)
	}
	if _, ok := trialTiles(5, ""); ok {
		t.Fatal("unfinished board was scored")
	}
}

func TestTrialMemoryNeedsDistinctLiveFlips(t *testing.T) {
	s := &arcadeTrial{game: "memory", first: -1}
	for i := range s.deck {
		s.deck[i] = i % 8
	}
	if _, err := s.flip(1, 0); err != "" {
		t.Fatal(err)
	}
	if _, err := s.flip(2, 0); err == "" {
		t.Fatal("duplicate card accepted")
	}
	if _, err := s.flip(2, 1); err != "" {
		t.Fatal(err)
	}
	step := 3
	for i := 0; i < 8; i++ {
		if _, err := s.flip(step, i); err != "" {
			t.Fatal(err)
		}
		if _, err := s.flip(step+1, i+8); err != "" {
			t.Fatal(err)
		}
		step += 2
	}
	if !s.complete || s.value != 9 {
		t.Fatal(s.value, s.complete)
	}
}

func TestTrialRaceRequiresOrderedCheckpointsAndRealTime(t *testing.T) {
	now := time.Unix(100, 0)
	s := &arcadeTrial{game: "tidecape", created: now, last: now}
	if err := s.gate(2, now.Add(time.Minute)); err == "" {
		t.Fatal("accepted skipped gate")
	}
	if err := s.gate(1, now); err == "" {
		t.Fatal("accepted teleport")
	}
	for i := 1; i <= 6; i++ {
		if err := s.gate(i, now.Add(time.Duration(i)*40*time.Second)); err != "" {
			t.Fatal(err)
		}
	}
	if !s.complete || s.value != 240000 {
		t.Fatal(s.value, s.complete)
	}
}

func TestTrialBrowserTileReplay(t *testing.T) {
	// Trace from the browser rules, trying right, left, up, then down.
	const moves = "RRRRRRRLRRRRLRRRRRLRRRRRRRLRLRRRRRLURRLRLRRRRURRRRRLR"
	if points, valid := trialTiles(0, moves); !valid || points != 272 {
		t.Fatal(points, valid)
	}
	if _, valid := trialTiles(0, moves[:len(moves)-1]); valid {
		t.Fatal("unfinished trace accepted")
	}
}

func TestTrialHTTPMemoryIdentityReplayAndRanking(t *testing.T) {
	ranks := newArcadeRanks(nil)
	service := newArcadeTrials(ranks)
	call := func(body string, cookie *http.Cookie, want int) (trialReply, *http.Cookie) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/world/arcade/trials", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		resp := httptest.NewRecorder()
		service.ServeHTTP(resp, req)
		if resp.Code != want {
			t.Fatalf("%d %s", resp.Code, resp.Body)
		}
		if cookie == nil {
			cookie = resp.Result().Cookies()[0]
		}
		var reply trialReply
		if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
			t.Fatal(err)
		}
		return reply, cookie
	}
	start, cookie := call(`{"action":"start","game":"memory"}`, nil, 200)
	if start.ID == "" || start.Seed != nil || start.Symbol != nil {
		t.Fatal("hidden deal", start)
	}
	action := func(card, step int) string {
		return fmt.Sprintf(`{"action":"flip","id":%q,"card":%d,"step":%d}`, start.ID, card, step)
	}
	call(action(0, 1), nil, 404)
	call(fmt.Sprintf(`{"action":"finish","id":%q,"score":1}`, start.ID), cookie, 400)
	var cards [8][]int
	step := 0
	var final string
	for i := 0; i < 16; i++ {
		step++
		final = action(i, step)
		reply, _ := call(final, cookie, 200)
		retry, _ := call(final, cookie, 200)
		if reply.Symbol == nil || retry.Symbol == nil || *reply.Symbol != *retry.Symbol {
			t.Fatal("retry changed card")
		}
		cards[*reply.Symbol] = append(cards[*reply.Symbol], i)
	}
	moves := 8
	for _, pair := range cards {
		if pair[0]/2 == pair[1]/2 {
			continue
		} // Already matched in the first pass.
		for _, card := range pair {
			step++
			final = action(card, step)
			call(final, cookie, 200)
		}
		moves++
	}
	finished, _ := call(final, cookie, 200)
	if !finished.Ranked || finished.Value != moves || len(ranks.matches) != 1 || len(ranks.scores["memory"]) != 1 {
		t.Fatal("scoring mismatch", finished, moves)
	}
}
