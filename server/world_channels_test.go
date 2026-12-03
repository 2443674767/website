package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestWorldChannelIsolation(t *testing.T) {
	ctx := context.Background()
	db := chatTestDB(t)
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run against Redis")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { client.Close() })
	room := fmt.Sprintf("test:world:channels:%d", time.Now().UnixNano())
	t.Setenv("WORLD_ROOM", room)
	if err := prepareWorldChat(ctx, db, client, room); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.ExecContext(ctx, "DELETE FROM personal_hub_map_messages WHERE room=$1 OR starts_with(room,$1||':channel:')", room)
		db.ExecContext(ctx, "DELETE FROM personal_hub_map_channels WHERE world=$1", room)
		keys, _ := client.Keys(ctx, room+"*").Result()
		if len(keys) > 0 {
			client.Del(ctx, keys...)
		}
	})
	api := routes(db, "test", modelResolver{}, client)
	call := func(method, path, body string, who, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, "/api/world/"+path, strings.NewReader(body))
		if who > 0 {
			r.Header.Set("Authorization", fmt.Sprintf("Bearer %064x", who))
		}
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d %s, want %d", method, path, w.Code, w.Body.String(), want)
		}
		return w.Body.Bytes()
	}
	decode := func(data []byte, out any) {
		t.Helper()
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatal(err)
		}
	}
	type channel struct{ ID, Name string }
	var directory []channel
	decode(call("GET", "channels", "", 0, 200), &directory)
	if len(directory) != 1 || directory[0].ID != "public" {
		t.Fatalf("unexpected initial directory %v", directory)
	}
	call("POST", "channels", `{"name":"远游"}`, 0, 401)
	call("POST", "channels", `{"name":"远游"}`, 1, 409)
	var public worldTestFrame
	decode(call("PUT", "player", `{"nearby":true}`, 1, 200), &public)
	var identity struct{ ID, Nickname string }
	decode(call("GET", "identity?channel_id=public", "", 1, 200), &identity)
	if identity.ID != public.Self.ID || identity.Nickname != public.Self.Name {
		t.Fatalf("unexpected identity %v for %+v", identity, public.Self)
	}
	call("POST", "channels", `{"name":"  "}`, 1, 400)
	var created channel
	decode(call("POST", "channels", `{"name":"  远游ABC  "}`, 1, 201), &created)
	if !regexp.MustCompile("^[0-9a-f]{32}$").MatchString(created.ID) || created.Name != "远游ABC" {
		t.Fatalf("unexpected channel %v", created)
	}
	call("POST", "channels", `{"name":"远游abc"}`, 1, 409)
	call("POST", "channels", fmt.Sprintf(`{"name":%q}`, directory[0].Name), 1, 409)
	// A fresh instance must resolve the same persisted directory.
	api = routes(db, "test", modelResolver{}, client)
	decode(call("GET", "channels", "", 0, 200), &directory)
	if len(directory) != 2 || directory[1] != created {
		t.Fatalf("missing persistent channel: %v", directory)
	}
	query := "?channel_id=" + created.ID
	call("PUT", "player?channel_id=bad", `{}`, 1, 400)
	call("PUT", "player?channel_id=%GG", `{}`, 1, 400)
	call("PUT", "player?channel_id=11111111111111111111111111111111", `{}`, 1, 404)
	call("GET", "identity"+query, "", 1, 409)
	call("GET", "messages"+query, "", 1, 409)
	call("POST", "channels"+query, `{"name":"新"}`, 1, 409)
	call("POST", "message", `{"text":"大厅消息","nonce":"same"}`, 1, 200)
	var other worldTestFrame
	decode(call("PUT", "player"+query, `{"nearby":true}`, 2, 200), &other)
	if len(other.Peers) != 0 || other.Self.Pose != public.Self.Pose {
		t.Fatalf("cross-channel roster or spawn: %+v", other)
	}
	decode(call("PUT", "player?channel_id=public", `{"nearby":true}`, 1, 200), &public)
	if len(public.Peers) != 0 {
		t.Fatalf("public snapshot includes other channel: %+v", public)
	}
	call("PUT", "player"+query, `{}`, 1, 200)
	call("POST", "message"+query, `{"text":"远游消息","nonce":"same"}`, 1, 200)
	for suffix, want := range map[string]string{"": "大厅消息", query: "远游消息"} {
		for _, req := range []struct{ method, path, body string }{{http.MethodGet, "messages", ""}, {http.MethodPut, "player", `{"after":"0-0"}`}} {
			var result struct{ Messages []worldChatMessage }
			decode(call(req.method, req.path+suffix, req.body, 1, 200), &result)
			if len(result.Messages) != 1 || result.Messages[0].Text != want {
				t.Fatalf("unexpected messages for %s: %v", req.path+suffix, result.Messages)
			}
		}
	}
	call("DELETE", "player"+query, "", 1, 204)
	call("GET", "identity"+query, "", 1, 409)
	call("GET", "identity", "", 1, 200)
}

func TestWorldChannelHistoryExpiry(t *testing.T) {
	ctx := context.Background()
	db := chatTestDB(t)
	world := fmt.Sprintf("test:world:expiry:%d", time.Now().UnixNano())
	if err := prepareWorldChat(ctx, db, nil, world); err != nil {
		t.Fatal(err)
	}
	id := "11111111111111111111111111111111"
	custom, independent := world+":channel:"+id, world+":other"
	t.Cleanup(func() {
		db.ExecContext(ctx, "DELETE FROM personal_hub_map_messages WHERE room IN ($1,$2,$3)", world, custom, independent)
		db.ExecContext(ctx, "DELETE FROM personal_hub_map_channels WHERE world=$1", world)
	})
	if _, err := db.ExecContext(ctx, `INSERT INTO personal_hub_map_channels(world,id,name) VALUES ($1,$2,'保留测试')`, world, id); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-25 * time.Hour).UnixMilli()
	fresh := time.Now().UnixMilli()
	if _, err := db.ExecContext(ctx, `INSERT INTO personal_hub_map_messages(room,ms,seq,player,name,body,sticker)
		VALUES ($1,$4,0,'p','n','expired',''),($2,$4,0,'p','n','expired',''),($3,$4,0,'p','n','independent',''),($2,$5,0,'p','n','fresh','')`, world, custom, independent, old, fresh); err != nil {
		t.Fatal(err)
	}
	maintenance, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		maintainWorldChat(maintenance, db, nil, world)
	}()
	defer func() { cancel(); <-done }()
	// The sweep runs once on startup before waiting for its minute timer.
	deadline := time.Now().Add(2 * time.Second)
	for {
		var expired, kept int
		if err := db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE body='expired'), count(*) FILTER (WHERE body<>'expired')
			FROM personal_hub_map_messages WHERE room IN ($1,$2,$3)`, world, custom, independent).Scan(&expired, &kept); err != nil {
			t.Fatal(err)
		}
		if kept != 2 {
			t.Fatalf("sweep removed fresh or independently managed history: kept %d", kept)
		}
		if expired == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d expired message(s) still stored", expired)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
