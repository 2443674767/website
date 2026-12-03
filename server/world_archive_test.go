package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestMapAdminArchivePagesAcrossRooms(t *testing.T) {
	db := chatTestDB(t)
	ctx := context.Background()
	room := fmt.Sprintf("test:admin:%d", time.Now().UnixNano())
	channel := strings.Repeat("a", 32)
	custom := room + ":channel:" + channel
	t.Setenv("WORLD_ROOM", room)
	t.Setenv("AI_CONTROL_TOKEN", "control")
	if err := prepareWorldChat(ctx, db, nil, room); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DELETE FROM personal_hub_map_chat_archive WHERE room IN ($1,$2,$3)", room, custom, room+"other")
	defer db.Exec("DELETE FROM personal_hub_map_messages WHERE room IN ($1,$2,$3)", room, custom, room+"other")
	defer db.Exec("DELETE FROM personal_hub_map_channels WHERE world=$1", room)
	if _, err := db.Exec("INSERT INTO personal_hub_map_channels(world,id,name) VALUES ($1,$2,'远游')", room, channel); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(-26 * time.Hour).UnixMilli()
	if _, err := db.Exec(`INSERT INTO personal_hub_map_messages(room,ms,seq,player,name,body,sticker)
        SELECT room,$4,i,'driver','游客','消息','' FROM unnest(ARRAY[$1::text,$2,$3]) room CROSS JOIN generate_series(1,30) i`, room, custom, room+"other", now); err != nil {
		t.Fatal(err)
	}
	// Simulate the hot retention sweep after the messages were published.
	if _, err := db.Exec("DELETE FROM personal_hub_map_messages WHERE room IN ($1,$2,$3)", room, custom, room+"other"); err != nil {
		t.Fatal(err)
	}
	api := routes(db, "test", modelResolver{}, redis.NewClient(&redis.Options{}))
	call := func(auth, before string, want int) []byte {
		t.Helper()
		r := httptest.NewRequest("GET", "/internal/ai/map-messages?before="+url.QueryEscape(before), nil)
		r.Header.Set("Authorization", "Bearer "+auth)
		r.Header.Set("X-Site-Admin", "site-owner")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("status=%d want %d %s", w.Code, want, w.Body)
		}
		return w.Body.Bytes()
	}
	call("visitor", "", 403)
	call("control", "broken", 400)
	seen := map[string]bool{}
	before := ""
	for pageNo := 0; pageNo < 2; pageNo++ {
		var page struct {
			Items []struct {
				ID      string
				Channel string `json:"channel_id"`
				Name    string `json:"channel_name"`
			}
			Next string
		}
		if err := json.Unmarshal(call("control", before, 200), &page); err != nil {
			t.Fatal(err)
		}
		for _, m := range page.Items {
			k := m.Channel + "/" + m.ID
			if seen[k] || (m.Channel != "public" && m.Channel != channel) || m.Name == "" {
				t.Fatalf("wrong row: %+v", m)
			}
			seen[k] = true
		}
		before = page.Next
		if (pageNo == 0) != (before != "") {
			t.Fatalf("unexpected cursor %q", before)
		}
	}
	if len(seen) != 60 {
		t.Fatalf("retained %d distinct records", len(seen))
	}
}

func TestMapMemoryBackfillsSuccessfulPairsOnly(t *testing.T) {
	db := chatTestDB(t)
	ctx := context.Background()
	room := fmt.Sprintf("test:memory:%d", time.Now().UnixNano())
	if err := prepareWorldChat(ctx, db, nil, room); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DELETE FROM personal_hub_map_messages WHERE room IN ($1,$2)", room, room+"other")
	past := time.Now().Add(-48 * time.Hour).UnixMilli()
	for i := 0; i < 10; i++ {
		q := "风景"
		if i == 0 {
			q = "齿轮"
		}
		r := "车站"
		if i == 9 {
			r = mapAssistantFailure
		}
		ms := past + int64(2*i)
		for _, rkey := range []string{room, room + "other"} {
			if _, err := db.Exec(`INSERT INTO personal_hub_map_messages(room,ms,seq,player,name,body,sticker,nonce)
            VALUES ($1,$2,0,'driver','车友',$3,'',$4), ($1,$5,0,'map-assistant','助理',$6,'',$7)`, rkey, ms, "/chat "+q, fmt.Sprintf("assistant:%d", i), ms+1, "@车友 "+r, fmt.Sprintf("%d-0", ms)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := db.Exec(`INSERT INTO personal_hub_map_messages(room,ms,seq,player,name,body,sticker,nonce) VALUES ($1,$2,10,'sender','车友','私下讨论齿轮','','plain')`, room, past); err != nil {
		t.Fatal(err)
	}
	if err := prepareWorldChat(ctx, db, nil, room); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM personal_hub_map_messages WHERE room=$1", room); err != nil {
		t.Fatal(err)
	}
	archive := worldChatArchive{db: db, room: room}
	pairs, err := archive.assistantMemory(ctx, "再谈齿轮", chatPosition{time.Now().UnixMilli(), 0})
	if err != nil || len(pairs) != 6 || pairs[0].Question != "齿轮" {
		t.Fatalf("memory=%+v err=%v", pairs, err)
	}
	for _, p := range pairs {
		if p.Answer != "车站" {
			t.Fatalf("unexpected memory: %+v", p)
		}
	}

}

func TestMapArchiveMigrationAndExpiredNonce(t *testing.T) {
	db := chatTestDB(t)
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	// Reproduce a running previous version in a separate PostgreSQL schema.
	schema := fmt.Sprintf("test_map_archive_%d", time.Now().UnixNano())
	if _, err := db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DROP SCHEMA " + schema + " CASCADE")
	if _, err := db.Exec("SET search_path TO " + schema); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE personal_hub_map_messages (
        room text NOT NULL, ms bigint NOT NULL, seq integer NOT NULL,
        player text NOT NULL,name text NOT NULL,body text NOT NULL,sticker text NOT NULL,
        nonce text,PRIMARY KEY(room,ms,seq),UNIQUE(room,player,nonce))`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO personal_hub_map_messages VALUES ('room',$1,0,'driver','车友','旧消息','','same-nonce')`, time.Now().Add(-25*time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := prepareWorldChat(ctx, db, nil, "room"); err != nil {
			t.Fatal(err)
		}
	}
	archive := worldChatArchive{db: db, room: "room"}
	body := "新消息"
	if _, created, err := archive.publish(ctx, "driver", "车友", &worldMessageInput{Nonce: "same-nonce", Text: &body}); err != nil || !created {
		t.Fatalf("expired nonce reuse failed: %v %v", created, err)
	}
	if _, err := db.Exec(`DELETE FROM personal_hub_map_messages WHERE body='旧消息'`); err != nil {
		t.Fatal(err)
	}
	var bodies string
	if err := db.QueryRow(`SELECT string_agg(body,',' ORDER BY ms,seq) FROM personal_hub_map_chat_archive WHERE room='room'`).Scan(&bodies); err != nil || bodies != "旧消息,新消息" {
		t.Fatalf("archived messages: %q %v", bodies, err)
	}
}
