package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
)

func TestWorldWebSocketHandshake(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	defer client.Close()
	server := httptest.NewServer(routes(nil, "test", modelResolver{}, client))
	defer server.Close()
	endpoint := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/world/ws"
	for _, tc := range []struct {
		origin    string
		protocols []string
		want      int
	}{
		{server.URL, []string{"map-world", "bad"}, http.StatusUnauthorized},
		{server.URL, []string{"wrong", strings.Repeat("0", 64)}, http.StatusUnauthorized},
		{"https://example.invalid", []string{"map-world", strings.Repeat("0", 64)}, http.StatusForbidden},
		{strings.Replace(server.URL, "http:", "https:", 1), []string{"map-world", strings.Repeat("0", 64)}, http.StatusForbidden},
	} {
		d := websocket.Dialer{Subprotocols: tc.protocols}
		c, resp, err := d.Dial(endpoint, http.Header{"Origin": {tc.origin}})
		if c != nil {
			c.Close()
		}
		if err == nil || resp == nil || resp.StatusCode != tc.want {
			t.Fatalf("unexpected handshake status: %v %v", resp, err)
		}
	}
}

func TestWorldWebSocketNickname(t *testing.T) {
	ctx := context.Background()
	db := chatTestDB(t)
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run against Redis")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { client.Close() })
	room := fmt.Sprintf("test:world:socket:%d", time.Now().UnixNano())
	t.Setenv("WORLD_ROOM", room)
	if err := prepareWorldChat(ctx, db, client, room); err != nil {
		t.Fatal(err)
	}
	channel := strings.Repeat("a", 32)
	if _, err := db.ExecContext(ctx, `INSERT INTO personal_hub_map_channels(world,id,name) VALUES($1,$2,'郊游')`, room, channel); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.ExecContext(ctx, "DELETE FROM personal_hub_map_channels WHERE world=$1", room)
		keys, _ := client.Keys(ctx, room+"*").Result()
		if len(keys) > 0 {
			client.Del(ctx, keys...)
		}
	})
	handler := routes(db, "test", modelResolver{}, client)
	server := httptest.NewServer(handler)
	defer server.Close()
	endpoint := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/world/ws?channel_id=" + channel
	token := fmt.Sprintf("%064x", 1)
	d := websocket.Dialer{Subprotocols: []string{"map-world", token}}
	conn, resp, err := d.Dial(endpoint, http.Header{"Origin": {server.URL}})
	if err != nil {
		t.Fatalf("handshake failed: %v %v", resp, err)
	}
	defer conn.Close()
	if conn.Subprotocol() != "map-world" {
		t.Fatalf("unexpected response subprotocol %q", conn.Subprotocol())
	}
	read := func(body string) []byte {
		t.Helper()
		if err := conn.WriteMessage(websocket.TextMessage, []byte(body)); err != nil {
			t.Fatal(err)
		}
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	decode := func(data []byte, out any) {
		t.Helper()
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatal(err)
		}
	}
	var joined, moved, renamed worldTestFrame
	decode(read(`{}`), &joined)
	if !joined.Spawned || joined.Self.Name == "" {
		t.Fatalf("join frame: %+v", joined)
	}
	decode(read(`{"pose":[20,1,1,0,0,0,1],"teleport":true}`), &moved)
	for _, bad := range []string{`{"nickname":null}`, `{"nickname":""}`, `{"nickname":"a\nb"}`, `{"nickname":"\nx"}`, fmt.Sprintf(`{"nickname":%q}`, strings.Repeat("旅", 25)), `{"unexpected":true}`, `null`} {
		var failure struct {
			Status int
			Error  string
		}
		decode(read(bad), &failure)
		if failure.Status != 400 || failure.Error == "" {
			t.Fatalf("bad frame %s returned %+v", bad, failure)
		}
	}
	decode(read(`{"nickname":"  游侠 🚗  "}`), &renamed)
	if renamed.Self.ID != joined.Self.ID || renamed.Self.Name != "游侠 🚗" || renamed.Self.Pose != moved.Self.Pose || renamed.Spawned {
		t.Fatalf("rename changed vehicle: %+v -> %+v", moved, renamed)
	}
	put := func(who int, suffix, body string) worldTestFrame {
		t.Helper()
		r := httptest.NewRequest("PUT", "/api/world/player"+suffix, strings.NewReader(body))
		r.Header.Set("Authorization", fmt.Sprintf("Bearer %064x", who))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("PUT failed: %d %s", w.Code, w.Body)
		}
		var result worldTestFrame
		decode(w.Body.Bytes(), &result)
		return result
	}
	if f := put(2, "", `{}`); len(f.Peers) != 0 {
		t.Fatal("WebSocket joined the public room")
	}
	f := put(2, "?channel_id="+channel, `{}`)
	if len(f.Peers) != 1 || f.Peers[0].ID != joined.Self.ID || f.Peers[0].Name != "游侠 🚗" {
		t.Fatalf("observer received %+v", f)
	}
	if f := put(1, "?channel_id="+channel, `{"nickname":"新昵称"}`); f.Self.ID != joined.Self.ID || f.Self.Pose != moved.Self.Pose || f.Self.Name != "新昵称" {
		t.Fatalf("PUT failed to rename the same vehicle: %+v", f)
	}
	// Later frames get a fresh operation timeout after the handshake deadline.
	time.Sleep(1100 * time.Millisecond)
	decode(read(`{}`), &renamed)
	if renamed.Self.Name != "新昵称" {
		t.Fatal("persistent socket did not observe HTTP rename")
	}
}

func TestWorldWebSocketLimits(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	defer client.Close()
	server := httptest.NewServer(routes(nil, "test", modelResolver{}, client))
	defer server.Close()
	connect := func() *websocket.Conn {
		t.Helper()
		d := websocket.Dialer{Subprotocols: []string{"map-world", strings.Repeat("a", 64)}}
		conn, _, err := d.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/api/world/ws", http.Header{"Origin": {server.URL}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		return conn
	}
	large := connect()
	if err := large.WriteMessage(websocket.TextMessage, []byte(strings.Repeat("x", 1025))); err != nil {
		t.Fatal(err)
	}
	if _, _, err := large.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseMessageTooBig) {
		t.Fatalf("unexpected result for oversized frame: %v", err)
	}
	fast := connect()
	for range 33 {
		if err := fast.WriteMessage(websocket.TextMessage, []byte(`null`)); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 33; i++ {
		var result struct {
			Status int
			Error  string
		}
		if err := fast.ReadJSON(&result); err != nil {
			t.Fatal(err)
		}
		want := 400
		if i == 32 {
			want = 429
		}
		if result.Status != want || result.Error == "" {
			t.Fatalf("frame %d returned %+v", i, result)
		}
	}
}
