package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestWorldChat(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run against Redis")
	}
	first := redis.NewClient(&redis.Options{Addr: addr})
	second := redis.NewClient(&redis.Options{Addr: addr})
	key := fmt.Sprintf("test:world:chat:%d", time.Now().UnixNano())
	ctx := context.Background()
	t.Cleanup(func() {
		keys, _ := first.Keys(ctx, key+"*").Result()
		if len(keys) > 0 {
			first.Del(ctx, keys...)
		}
		first.Close()
		second.Close()
	})
	db := chatTestDB(t)
	if err := prepareWorldChat(ctx, db, first, key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.ExecContext(ctx, "DELETE FROM personal_hub_map_messages WHERE room=$1", key) })
	handlers := []worldHandler{
		{redis: first, key: key, chat: &worldChatArchive{db: db, room: key}},
		{redis: second, key: key, chat: &worldChatArchive{db: db, room: key}},
	}
	call := func(who int, post bool, input string, code int) map[string]any {
		t.Helper()
		method, path := http.MethodPut, "/api/world/player"
		if post {
			method, path = http.MethodPost, "/api/world/message"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(input))
		r.Header.Set("Authorization", fmt.Sprintf("Bearer %064x", who))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handlers[who%2].ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s: want %d, got %d %s", method, input, code, w.Code, w.Body)
		}
		var data map[string]any
		if code == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
				t.Fatal(err)
			}
		}
		return data
	}
	text := `{"nonce":"first_1","text":"  你好🚗  "}`
	call(1, true, text, 409)
	entry := call(1, false, `{"after":"0-0"}`, 200)
	self := entry["self"].(map[string]any)
	if self["updatedAt"] != entry["serverTime"] || self["motionEpoch"] == nil || len(entry["messages"].([]any)) != 0 {
		t.Fatalf("invalid initial frame %v", entry)
	}
	call(2, false, `{}`, 200)
	msg := call(1, true, text, 200)
	if msg["name"] != self["name"] || msg["playerId"] != self["id"] || msg["text"] != "你好🚗" || msg["time"] == nil {
		t.Fatalf("invalid message %v", msg)
	}
	replay := call(1, true, text, 200)
	if replay["id"] != msg["id"] {
		t.Fatal("retry produced a second message")
	}
	call(1, true, `{"nonce":"second","sticker":"wave"}`, 429)
	call(1, true, `{"nonce":"x","sticker":"unknown"}`, 400)
	call(1, true, `{"nonce":"x","text":"hello","sticker":"wave"}`, 400)
	call(1, true, `{"nonce":"x","text":"   "}`, 400)
	call(1, true, `{"nonce":"x","text":"`+strings.Repeat("字", 161)+`"}`, 400)
	sticker := call(2, true, `{"nonce":"sticker-2","sticker":"boost"}`, 200)
	time.Sleep(210 * time.Millisecond) // Allow the independent API instance to refresh its live tail.
	history := call(3, false, `{"after":"0-0"}`, 200)
	messages := history["messages"].([]any)
	if len(messages) != 2 || messages[0].(map[string]any)["id"] != msg["id"] || messages[1].(map[string]any)["sticker"] != "boost" || history["cursor"] != sticker["id"] {
		t.Fatalf("invalid feed %v", history)
	}
	partial := call(3, false, fmt.Sprintf(`{"after":%q}`, msg["id"]), 200)
	if len(partial["messages"].([]any)) != 1 {
		t.Fatal("incremental read did not advance")
	}
	empty := call(3, false, fmt.Sprintf(`{"after":%q}`, partial["cursor"]), 200)
	if len(empty["messages"].([]any)) != 0 || empty["cursor"] != sticker["id"] {
		t.Fatal("empty read lost cursor")
	}
	call(3, false, `{"after":"invalid"}`, 400)
	moved := call(1, false, `{"pose":[12,-15,1,0,0,0,1],"teleport":true}`, 200)["self"].(map[string]any)
	if moved["motionEpoch"].(float64) <= self["motionEpoch"].(float64) {
		t.Fatal("teleport was not marked")
	}
	blocked := call(3, false, `{"pose":[12,-15,1,0,0,0,1],"teleport":true}`, 200)
	if blocked["blocked"] != true || blocked["self"].(map[string]any)["motionEpoch"] != empty["self"].(map[string]any)["motionEpoch"] {
		t.Fatal("rejected teleport changed epoch")
	}
	old := call(1, false, `{}`, 200)
	if _, exists := old["messages"]; exists {
		t.Fatal("legacy client received unsolicited history")
	}

	// A visitor joined while the stream was empty. A simultaneous burst of
	// more than the history preview size must all be reachable by that cursor.
	for i := 4; i <= 35; i++ {
		call(i, false, `{}`, 200)
		call(i, true, `{"nonce":"join","sticker":"wave"}`, 200)
	}
	time.Sleep(210 * time.Millisecond)
	burst := call(3, false, fmt.Sprintf(`{"after":%q}`, entry["cursor"]), 200)
	next := call(3, false, fmt.Sprintf(`{"after":%q}`, burst["cursor"]), 200)
	if len(burst["messages"].([]any)) != 32 || len(next["messages"].([]any)) != 2 {
		t.Fatal("the initial empty cursor lost messages from the next burst")
	}
	recent := call(36, false, `{"after":"0-0"}`, 200)
	if len(recent["messages"].([]any)) != 24 {
		t.Fatal("incorrect join history size")
	}
	t.Run("resume after a busy interval", func(t *testing.T) {
		cursor := recent["cursor"]
		var published, received []string
		for i := 100; i < 260; i++ {
			call(i, false, `{}`, 200)
			message := call(i, true, `{"nonce":"hi","text":"你好"}`, 200)
			published = append(published, message["id"].(string))
			// One-shot visitors leave after sending, freeing their room slots.
			if err := first.HDel(ctx, key, message["playerId"].(string)).Err(); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(210 * time.Millisecond)
		for len(received) < len(published) {
			page := call(36, false, fmt.Sprintf(`{"after":%q}`, cursor), 200)
			messages := page["messages"].([]any)
			if len(messages) == 0 || page["cursor"] == cursor {
				break
			}
			for _, message := range messages {
				received = append(received, message.(map[string]any)["id"].(string))
			}
			cursor = page["cursor"]
		}
		if !slices.Equal(published, received) {
			t.Fatalf("cursor did not return the %d messages in publish order (received %d)", len(published), len(received))
		}
	})
	if err := first.HSet(ctx, key, self["id"].(string), `{"last":1,"name":"expired"}`).Err(); err != nil {
		t.Fatal(err)
	}
	call(1, true, text, 409)

}

func chatTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_WORLD_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_WORLD_DATABASE_URL to run against PostgreSQL")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestWorldChatDayHistory(t *testing.T) {
	ctx := context.Background()
	db := chatTestDB(t)
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run against Redis")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	room := fmt.Sprintf("test:map:history:%d", time.Now().UnixNano())
	t.Cleanup(func() {
		client.Del(ctx, room, room+":messages")
		client.Close()
		db.ExecContext(ctx, "DELETE FROM personal_hub_map_messages WHERE room=$1", room)
	})
	start := time.Now().Add(-23 * time.Hour).UnixMilli()
	oldID := fmt.Sprintf("%d-7", start)
	if err := client.XAdd(ctx, &redis.XAddArgs{Stream: room + ":messages", ID: oldID, Values: map[string]any{"message": `{"name":"旧游客","playerId":"legacy","sticker":"heart"}`}}).Err(); err != nil {
		t.Fatal(err)
	}
	if err := prepareWorldChat(ctx, db, client, room); err != nil {
		t.Fatal(err)
	}
	if err := client.Del(ctx, room+":messages").Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO personal_hub_map_messages(room,ms,seq,player,name,body,sticker)
		SELECT $1, $2::bigint+i,0,'tourist','游客','消息','' FROM generate_series(1,1100) AS i`, room, start); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO personal_hub_map_messages(room,ms,seq,player,name,body,sticker)
		VALUES ($1,$2,0,'old','old','expired','')`, room, time.Now().Add(-chatLifetime-time.Minute).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	// A fresh API process has no in-memory cache, and the legacy stream is gone.
	handler := worldHandler{redis: client, key: room, chat: &worldChatArchive{db: db, room: room}}
	player := "active"
	if err := client.HSet(ctx, room, player, fmt.Sprintf(`{"last":%d,"name":"游客"}`, time.Now().UnixMilli())).Err(); err != nil {
		t.Fatal(err)
	}
	before := ""
	seen := make(map[string]bool)
	for {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/world/messages?before="+before, nil)
		handler.getMessages(ctx, w, r, player)
		if w.Code != 200 {
			t.Fatalf("page: %d %s", w.Code, w.Body)
		}
		var page struct {
			Messages   []worldChatMessage
			HasMore    bool
			ServerTime int64
		}
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		if len(page.Messages) == 0 || len(page.Messages) > 50 || page.ServerTime <= start {
			t.Fatalf("invalid page: %v", page)
		}
		for i, m := range page.Messages {
			if seen[m.ID] || m.Time < start || (i > 0 && !parseChatPosition(page.Messages[i-1].ID).less(parseChatPosition(m.ID))) {
				t.Fatalf("unexpected history row %v", m)
			}
			seen[m.ID] = true
		}
		before = page.Messages[0].ID
		if !page.HasMore {
			break
		}
	}
	if len(seen) != 1101 || !seen[oldID] {
		t.Fatalf("missing retained messages, got %d", len(seen))
	}
	rows, _, err := handler.chat.live(ctx, oldID)
	if err != nil || len(rows) != 32 || rows[0].Time != start+1 {
		t.Fatalf("could not resume outside in-memory window: %v, %v", rows, err)
	}
}

func TestWorldChatConcurrentRetry(t *testing.T) {
	db := chatTestDB(t)
	ctx := context.Background()
	room := fmt.Sprintf("test:map:retry:%d", time.Now().UnixNano())
	if err := prepareWorldChat(ctx, db, nil, room); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.ExecContext(ctx, "DELETE FROM personal_hub_map_messages WHERE room=$1", room) })
	servers := []*worldChatArchive{{db: db, room: room}, {db: db, room: room}}
	const n = 16
	text := "集合"
	input := &worldMessageInput{Nonce: "ambiguous", Text: &text}
	type result struct {
		id  string
		err error
	}
	results := make(chan result, n)
	for i := 0; i < n; i++ {
		go func(i int) {
			row, _, err := servers[i%2].publish(ctx, "one-driver", "游客", input)
			results <- result{row.ID, err}
		}(i)
	}
	ids := map[string]bool{}
	for range n {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		ids[got.id] = true
	}
	if len(ids) != 1 {
		t.Fatalf("concurrent retry returned multiple IDs: %v", ids)
	}
	rows, _, err := servers[0].live(ctx, "0-0")
	if err != nil || len(rows) != 1 || !ids[rows[0].ID] {
		t.Fatalf("unexpected durable tail: %v %v", rows, err)
	}
}

func TestMapAssistantCommandsStayOutOfPublicHistory(t *testing.T) {
	for _, text := range []string{"/chat", " /CHAT　私聊 ", "/chat hi"} {
		if (&worldMessageInput{Nonce: "test", Text: &text}).valid() {
			t.Fatalf("accepted private command %q", text)
		}
	}
	text := "/chatroom"
	if !(&worldMessageInput{Nonce: "test", Text: &text}).valid() {
		t.Fatal("rejected ordinary text")
	}
}
