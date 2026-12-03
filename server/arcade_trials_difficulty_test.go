package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestArcadeTrialBindsDifficultyAndReplaysEarnedScore(t *testing.T) {
	h := newArcadeTrials(newArcadeRanks(nil))
	var cookie *http.Cookie
	post := func(body string, status int) trialReply {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/world/arcade/trials", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("got %d for %s: %s", w.Code, body, w.Body)
		}
		if cookie == nil {
			cookie = w.Result().Cookies()[0]
		}
		var v trialReply
		json.Unmarshal(w.Body.Bytes(), &v)
		return v
	}
	post(`{"action":"start","game":"hanoi","difficulty":"bogus"}`, 400)
	post(`{"action":"start","game":"memory","difficulty":"hard"}`, 400)
	easy := post(`{"action":"start","game":"hanoi","difficulty":"easy"}`, 200)
	hard := post(`{"action":"start","game":"hanoi","difficulty":"hard"}`, 200)
	trace := "0,2,0,1,2,1,0,2,1,0,1,2,0,2"
	spin := func(id, level string, status int) trialReply {
		return post(fmt.Sprintf(`{"action":"finish","id":%q,"difficulty":%q,"moves":%q}`, id, level, trace), status)
	}
	if easy.Difficulty != "easy" || hard.Difficulty != "hard" {
		t.Fatal("difficulty not confirmed")
	}
	spin(easy.ID, "hard", 409)
	spin(hard.ID, "", 409)
	if won := spin(easy.ID, "", 200); !won.Ranked || won.Value != 500 {
		t.Fatalf("expected verified easy win: %+v", won)
	}
	spin(easy.ID, "hard", 409)
}
