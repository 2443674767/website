package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
)

func rankTestDB(t *testing.T) *sql.DB {
	t.Helper()
	raw := os.Getenv("TEST_ARCADE_RANK_DATABASE_URL")
	if raw == "" {
		t.Skip("set TEST_ARCADE_RANK_DATABASE_URL for PostgreSQL integration")
	}
	root, err := sql.Open("postgres", raw)
	if err != nil {
		t.Fatal(err)
	}
	schema := "arcade_rank_test_" + raceKey()
	if _, err = root.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := root.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
		root.Close()
	})
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := prepareArcadeRanks(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestArcadeRankProtocol(t *testing.T) {
	for _, backend := range []string{"memory", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			var db *sql.DB
			if backend == "postgres" {
				db = rankTestDB(t)
			}
			service := newArcadeRanks(db)
			cookies := make([]*http.Cookie, 12)
			players := make([]string, len(cookies))
			for i := range cookies {
				r := httptest.NewRequest("GET", "https://example.test/api/world/arcade/ranks?game=dice", nil)
				w := httptest.NewRecorder()
				players[i] = rankIdentity(w, r)
				cookies[i] = w.Result().Cookies()[0]
				if !cookies[i].HttpOnly || !cookies[i].Secure || cookies[i].SameSite == http.SameSiteDefaultMode || cookies[i].Value == players[i] {
					t.Fatal("cookie protection missing")
				}
			}
			call := func(seat int, method, game, body string, want int) rankBoard {
				t.Helper()
				r := httptest.NewRequest(method, "/api/world/arcade/ranks?game="+game, strings.NewReader(body))
				r.Header.Set("Content-Type", "application/json")
				r.AddCookie(cookies[seat])
				w := httptest.NewRecorder()
				service.handler(w, r)
				if w.Code != want {
					t.Fatalf("%s %s: %d %s", method, game, w.Code, w.Body.String())
				}
				for i := range players {
					if strings.Contains(w.Body.String(), players[i]) || strings.Contains(w.Body.String(), cookies[i].Value) {
						t.Fatal("public response leaked an identifier")
					}
				}
				var board rankBoard
				if want == 200 {
					if err := json.Unmarshal(w.Body.Bytes(), &board); err != nil {
						t.Fatal(err)
					}
				}
				return board
			}
			initial := call(0, "GET", "dice", "", 200)
			if initial.Me.Rank != 0 || len(initial.Entries) != 0 {
				t.Fatal("new player ranked before a match")
			}
			call(0, "POST", "dice", `{"game":"dice","nickname":"阿源"}`, 200)
			for i, id := range players {
				if err := service.record("dice", fmt.Sprint(i), []rankResult{{id, 1}}); err != nil {
					t.Fatal(err)
				}
			}
			last := call(11, "GET", "dice", "", 200)
			if len(last.Entries) != 10 || last.Me.Rank != 12 || last.Entries[0].Nickname != "阿源" {
				t.Fatalf("unstable ties/pagination %+v", last)
			}
			call(3, "POST", "dice", `{"game":"dice","nickname":"不得写入","message":"越权"}`, 403)
			if call(3, "GET", "dice", "", 200).Me.Nickname == "不得写入" {
				t.Fatal("unauthorized edit was not atomic")
			}
			updated := call(0, "POST", "dice", `{"game":"dice","nickname":"榜首","message":"一起玩"}`, 200)
			if updated.Me.Message != "一起玩" || call(0, "GET", "gofish", "", 200).Me.Nickname != "榜首" {
				t.Fatal("profile/message scope incorrect")
			}

			call(2, "POST", "dice", `{"game":"dice","message":"季军留言"}`, 200)
			var wg sync.WaitGroup
			for range 12 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if err := service.record("dice", "same", []rankResult{{players[11], 3}, {players[11], 1}, {players[2], 0}}); err != nil {
						t.Error(err)
					}
				}()
			}
			wg.Wait()
			if db != nil {
				service = newArcadeRanks(db)
			}
			after := call(11, "GET", "dice", "", 200)
			if after.Me.Score != 4 || after.Me.Rank != 1 {
				t.Fatalf("replayed match or duplicate seat scored twice: %+v", after.Me)
			}
			call(2, "POST", "dice", `{"game":"dice","message":"已跌出前三"}`, 403)
			former := call(2, "GET", "dice", "", 200)
			if former.Me.Rank != 4 || former.Me.Message != "季军留言" || former.Entries[3].Message != "" || after.Entries[3].Message != "" {
				t.Fatal("outside the top three, the stored message belongs only to its owner")
			}

			if err := service.record("dice", "reclaim-top-three", []rankResult{{players[2], 3}}); err != nil {
				t.Fatal(err)
			}
			if restored := call(0, "GET", "dice", "", 200); restored.Entries[0].Message != "季军留言" {
				t.Fatal("re-entering the top three did not restore the message")
			}

			for _, test := range []struct {
				game                string
				first, second, want int
			}{{"2048", 98, 64, 98}, {"snake", 3, 8, 8}, {"memory", 23, 19, 19}, {"tidecape", 12004, 15000, 12004}} {
				for i, v := range []int{test.first, test.second} {
					if err := service.record(test.game, fmt.Sprint(i), []rankResult{{players[0], v}}); err != nil {
						t.Fatal(err)
					}
				}
				if got := call(0, "GET", test.game, "", 200); got.Me.Score != int64(test.want) || got.Me.Message != "" {
					t.Fatalf("personal best for %s: %+v", test.game, got)
				}
			}
			call(0, "POST", "dice", `{"game":"dice","score":99999}`, 400)
			call(0, "POST", "dice", `{"game":"dice","nickname":"12345678901234567"}`, 400)
			call(0, "GET", "unknown", "", 400)
			if err := service.record("dice", "invalid", []rankResult{{players[11], 3}, {players[0], 2345}}); err == nil {
				t.Fatal("accepted invalid value")
			}
			if call(11, "GET", "dice", "", 200).Me.Score != 4 {
				t.Fatal("invalid match partially committed")
			}
		})
	}
}

func TestArcadeRankDatabaseFailureRollsBackEntireMatch(t *testing.T) {
	db := rankTestDB(t)
	s := newArcadeRanks(db)
	if _, err := db.Exec(`ALTER TABLE arcade_rank_scores ADD CONSTRAINT blocked_test_seat CHECK (player <> 'failed-seat')`); err != nil {
		t.Fatal(err)
	}
	seats := []rankResult{{"first-seat", 3}, {"failed-seat", 0}}
	if err := s.record("dice", "retry-this-game", seats); err == nil {
		t.Fatal("expected database to reject second seat")
	}
	for _, table := range []string{"arcade_rank_matches", "arcade_rank_scores"} {
		var rows int
		if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&rows); err != nil || rows != 0 {
			t.Fatalf("partial %s after error: count=%d, err=%v", table, rows, err)
		}
	}
	if _, err := db.Exec("ALTER TABLE arcade_rank_scores DROP CONSTRAINT blocked_test_seat"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.record("dice", "retry-this-game", seats); err != nil {
			t.Fatal(err)
		}
	}
	var count, sum int
	if err := db.QueryRow("SELECT count(*),sum(score) FROM arcade_rank_scores").Scan(&count, &sum); err != nil || count != 2 || sum != 3 {
		t.Fatalf("retry result count=%d, score=%d, err=%v", count, sum, err)
	}
}

func TestArcadeRankUnavailableAndInputLimits(t *testing.T) {
	db, err := sql.Open("postgres", "")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	s := newArcadeRanks(db)
	req := httptest.NewRequest("GET", "/api/world/arcade/ranks?game=dice", nil)
	rec := httptest.NewRecorder()
	s.handler(rec, req)
	if rec.Code != 503 || strings.Contains(rec.Body.String(), "database") {
		t.Fatalf("unexpected failure response %d %s", rec.Code, rec.Body.String())
	}
	s = newArcadeRanks(nil)
	for _, c := range []struct {
		method, media, body string
		code                int
	}{
		{"DELETE", "", "", 405}, {"POST", "text/plain", `{"game":"dice","nickname":"abc"}`, 415},
		{"POST", "application/json", fmt.Sprintf(`{"game":"dice","message":%q}`, strings.Repeat("鱼", 81)), 400},
		{"POST", "application/json", fmt.Sprintf(`{"game":"dice","nickname":%q}`, strings.Repeat("鱼", 700)), 400},
		{"POST", "application/json", `{"game":"dice","nickname":"访客","player":"other-player"}`, 400},
	} {
		r := httptest.NewRequest(c.method, "/api/world/arcade/ranks?game=dice", strings.NewReader(c.body))
		r.Header.Set("Content-Type", c.media)
		w := httptest.NewRecorder()
		s.handler(w, r)
		if w.Code != c.code {
			t.Errorf("got %d, want %d", w.Code, c.code)
		}
	}
}
