package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestWorldAssistantInOriginalChannel(t *testing.T) {
	ctx := context.Background()
	db := chatTestDB(t)
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run against Redis")
	}
	rc := redis.NewClient(&redis.Options{Addr: addr})
	defer rc.Close()
	room := fmt.Sprintf("test:world:assistant:%d", time.Now().UnixNano())
	channel := strings.Repeat("a", 32)
	roomKey := room + ":channel:" + channel
	t.Setenv("WORLD_ROOM", room)
	if err := prepareWorldChat(ctx, db, rc, room); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.ExecContext(ctx, "DELETE FROM personal_hub_map_messages WHERE room IN ($1,$2)", room, roomKey)
		db.ExecContext(ctx, "DELETE FROM personal_hub_map_channels WHERE world=$1", room)
	})
	defer func() {
		keys, _ := rc.Keys(ctx, room+"*").Result()
		if len(keys) > 0 {
			rc.Del(ctx, keys...)
		}
	}()
	if _, err := db.ExecContext(ctx, "INSERT INTO personal_hub_map_channels(world,id,name) VALUES ($1,$2,'远游')", room, channel); err != nil {
		t.Fatal(err)
	}
	then := time.Now().Add(-48 * time.Hour).UnixMilli()
	for _, source := range []string{room, roomKey} {
		answer := "仅本频道"
		if source == room {
			answer = "别的频道"
		}
		if _, err := db.Exec(`INSERT INTO personal_hub_map_messages(room,ms,seq,player,name,body,sticker,nonce)
          VALUES ($1,$2,0,'driver','车友','/chat 之前的问题','','assistant:old'),
          ($1,$2,1,'map-assistant','助理',$3,'',$4),
          ($1,$2,2,'driver','车友','普通聊天内容','','plain')`, source, then, "@车友 "+answer, fmt.Sprintf("%d-0", then)); err != nil {
			t.Fatal(err)
		}
	}
	if err := prepareWorldChat(ctx, db, rc, room); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AI_CONTROL_TOKEN", "trusted-service")
	token := "Bearer " + strings.Repeat("b", 64)
	var calls atomic.Int32
	wait := make(chan struct{})
	defer close(wait)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || r.URL.Path != "/api/map/assistant-answer" || r.URL.Query().Get("channel_id") != channel ||
			r.Header.Get("Authorization") != token || r.Header.Get("Cookie") != "" || r.Header.Get("X-AI-Guest") != "" || r.Header.Get("X-AI-Control-Token") != "trusted-service" || string(body) != `{"question":"你好","history":[{"question":"之前的问题","answer":"仅本频道"}]}` {
			t.Errorf("unexpected upstream call %s %s, %s", r.Method, r.URL.Path, body)
		}
		select {
		case <-wait:
		case <-time.After(2 * time.Second):
		}
		fmt.Fprint(w, `{"answer":"你好，车手"}`)
	}))
	defer upstream.Close()
	t.Setenv("MAP_ASSISTANT_URL", upstream.URL+"/api/map/assistant-answer")
	handler := routes(db, "test", modelResolver{}, rc)
	call := func(method, path, body string, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, "/api/world/"+path, strings.NewReader(body))
		r.Header.Set("Authorization", token)
		r.Header.Set("Cookie", "chat_session=secret")
		r.Header.Set("X-AI-Guest", "secret-guest")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d %s; want %d", method, path, w.Code, w.Body, want)
		}
		return w.Body.Bytes()
	}
	query := "?channel_id=" + channel
	payload := `{"nonce":"req","text":"你好"}`
	call("POST", "assistant"+query, payload, 409)
	call("PUT", "player"+query, `{"nickname":"车手"}`, 200)
	checkOnline := func(want int) {
		t.Helper()
		var identity struct {
			Map struct {
				Online int
				At     int64
			}
		}
		body := call("GET", "identity"+query+"&view=snapshot", "", 200)
		if err := json.Unmarshal(body, &identity); err != nil || identity.Map.Online != want || identity.Map.At <= 0 {
			t.Fatalf("snapshot = %s, want %d online", body, want)
		}
	}
	checkOnline(1)
	token = "Bearer " + strings.Repeat("c", 64)
	call("PUT", "player", "{}", 200)
	token = "Bearer " + strings.Repeat("b", 64)
	checkOnline(1)
	token = "Bearer " + strings.Repeat("d", 64)
	call("PUT", "player"+query, "{}", 200)
	checkOnline(2)
	call("DELETE", "player"+query, "", 204)
	token = "Bearer " + strings.Repeat("b", 64)
	checkOnline(1)
	call("POST", "message"+query, `{"nonce":"old","text":"/chat 不应发送"}`, 400)
	started := time.Now()
	question := call("POST", "assistant"+query, payload, 200)
	if time.Since(started) > time.Second {
		t.Fatal("waiting on the model blocked publishing")
	}
	var first, retry worldChatMessage
	if err := json.Unmarshal(question, &first); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(call("POST", "assistant"+query, payload, 200), &retry)
	if first.PlayerID == "" || first.Name != "车手" || first.Text != "/chat 你好" || retry.ID != first.ID {
		t.Fatalf("incorrect question or replay: %+v %+v", first, retry)
	}
	call("DELETE", "player"+query, "", 204)
	call("PUT", "player", "{}", 200)
	select {
	case wait <- struct{}{}:
	case <-time.After(3 * time.Second):
		t.Fatal("model was not called")
	}
	archive := &worldChatArchive{db: db, room: roomKey}
	deadline := time.Now().Add(3 * time.Second)
	for {
		rows, err := archive.read(ctx, chatPosition{}, chatPosition{}, 10, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 2 {
			if rows[1].Name != "源大侠的小助理" || rows[1].PlayerID != "map-assistant" || rows[1].Text != "@车手 你好，车手" || calls.Load() != 1 {
				t.Fatalf("incorrect or duplicate reply %+v, calls=%d", rows, calls.Load())
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("missing answer: %+v", rows)
		}
		time.Sleep(10 * time.Millisecond)
	}
	pairs, err := archive.assistantMemory(ctx, "你好", chatPosition{time.Now().Add(time.Second).UnixMilli(), 0})
	if err != nil || len(pairs) != 2 || pairs[1] != (mapMemoryPair{Question: "你好", Answer: "你好，车手"}) {
		t.Fatalf("live pair not saved: %+v %v", pairs, err)
	}
	call("GET", "messages", "", 403)
	call("GET", "messages"+query, "", 403)
}

func TestWorldAssistantFailureAndBusy(t *testing.T) {
	db := chatTestDB(t)
	ctx := context.Background()
	room := fmt.Sprintf("test:assistant:busy:%d", time.Now().UnixNano())
	if err := prepareWorldChat(ctx, db, nil, room); err != nil {
		t.Fatal(err)
	}
	defer db.ExecContext(ctx, "DELETE FROM personal_hub_map_messages WHERE room=$1", room)
	archive := &worldChatArchive{db: db, room: room}
	entered := make(chan struct{}, 1)
	done := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		http.Error(w, "private internal details", 503)
	}))
	defer upstream.Close()
	assistant := &mapAssistant{endpoint: upstream.URL, slots: make(chan struct{}, 1)}
	assistant.start(archive, worldChatMessage{ID: "1-0", Name: "车手一"}, "Bearer test", "public", "first")
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("no upstream call")
	}
	assistant.start(archive, worldChatMessage{ID: "2-0", Name: "车手二"}, "Bearer test", "public", "second")
	close(done)
	for until := time.Now().Add(2 * time.Second); time.Now().Before(until); {
		rows, err := archive.read(ctx, chatPosition{}, chatPosition{}, 10, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 2 {
			if rows[0].Text != "@车手二 小助理正在回答其他问题，请稍后再试。" || rows[1].Text != "@车手一 小助理暂时没能回答，请稍后再试。" {
				t.Fatalf("unexpected feedback %+v", rows)
			}
			select {
			case <-entered:
				t.Fatal("capacity exceeded")
			default:
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("failed to publish both feedback messages")
}

func TestWorldAssistantRecoversInterruptedReplies(t *testing.T) {
	db := chatTestDB(t)
	ctx := context.Background()
	room := fmt.Sprintf("test:assistant:restart:%d", time.Now().UnixNano())
	if err := prepareWorldChat(ctx, db, nil, room); err != nil {
		t.Fatal(err)
	}
	defer db.ExecContext(ctx, "DELETE FROM personal_hub_map_messages WHERE room=$1", room)
	then := time.Now().Add(-5 * time.Minute).UnixMilli()
	_, err := db.ExecContext(ctx, `INSERT INTO personal_hub_map_messages(room,ms,seq,player,name,body,sticker,nonce) VALUES
        ($1,$2,0,'driver','车友','/chat 问题一','','assistant:1'),
        ($1,$2,1,'driver','车友','/chat 问题二','','assistant:2'),
        ($1,$2,2,'driver','车友','普通聊天','','normal'),
        ($1,$3,0,'driver','车友','/chat 新问题','','assistant:3')`, room, then, time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	archive := &worldChatArchive{db: db, room: room}
	archive.assistantReply(ctx, worldChatMessage{ID: fmt.Sprintf("%d-1", then), Name: "车友"}, "原答案", true)
	for range 2 {
		if err := recoverMapAssistantReplies(ctx, db, room); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	err = db.QueryRowContext(ctx, "SELECT count(*) FROM personal_hub_map_messages WHERE room=$1 AND player='map-assistant'", room).Scan(&count)
	if err != nil || count != 2 {
		t.Fatalf("want one recovery and original reply, got %d (%v)", count, err)
	}
	var body string
	err = db.QueryRowContext(ctx, "SELECT body FROM personal_hub_map_messages WHERE room=$1 AND player='map-assistant' AND nonce=$2", room, fmt.Sprintf("%d-0", then)).Scan(&body)
	if err != nil || body != "@车友 "+mapAssistantFailure {
		t.Fatalf("missing interruption feedback %q %v", body, err)
	}
}
