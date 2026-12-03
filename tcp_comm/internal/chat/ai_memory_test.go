package chat

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHarnessRecallsOwnedFactsAcrossConversations(t *testing.T) {
	_, pg := postgresInbox(t, "unused")
	ctx := t.Context()
	owner := webmasterOwner{session: "browser-one"}
	other := webmasterOwner{session: "browser-two"}
	var serial int
	insert := func(who webmasterOwner, mode, question, answer, status string) (cid, id int64) {
		t.Helper()
		serial++
		err := pg.db.QueryRow("INSERT INTO ai_conversations(scope_session,client_id,title,mode) VALUES($1,$2,'dialogue',$3) RETURNING id", who.session, serial, mode).Scan(&cid)
		if err != nil {
			t.Fatal(err)
		}
		err = pg.db.QueryRow("INSERT INTO ai_turns(conversation_id,client_id,user_text,assistant_text,status) VALUES($1,'turn',$2,$3,$4) RETURNING id", cid, question, answer, status).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	_, old := insert(owner, "development", "我希望车队名称是琥珀号", "收到", "completed")
	insert(other, "general", "车队名称是其他人的秘密", "收到", "completed")
	insert(owner, "general", "车队名称", "中断旧答", "failed")
	for range 15 {
		insert(owner, "general", "今天晴天", "好的", "completed")
	}
	cid, current := insert(owner, "general", "我的车队名称是什么", "", "pending")
	history, hits, err := pg.privateContext(ctx, owner, cid, current, "我的车队名称是什么")
	if err != nil || len(history) != 0 || len(hits) != 1 || hits[0].ID != old {
		t.Fatalf("unexpected recall: %+v, %v", hits, err)
	}
	messages := (&aiConversationAPI{}).siteMessages(ctx, "助手", nil, hits, "我的车队名称是什么")
	last := messages[len(messages)-1]
	if last.Role != "user" || !strings.Contains(last.Content, "琥珀号") || !strings.HasSuffix(last.Content, "我的车队名称是什么") || strings.Contains(messages[0].Content, "琥珀号") {
		t.Fatal("memory missing or promoted into system instructions")
	}
}

func TestPublicHarnessAcceptsOnlyWorldProvidedMemory(t *testing.T) {
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"id":"one","nickname":"driver","map":{"online":1,"x":0,"y":0,"at":1000}}`)
	}))
	defer auth.Close()
	called := false
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct{ Messages []aiModelMessage }
		if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.Messages) != 4 || payload.Messages[1].Content != "本频道问题" || payload.Messages[2].Content != "本频道回答" {
			t.Error("channel context missing")
		}
		called = true
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"好\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer model.Close()
	t.Setenv("AI_CONTROL_TOKEN", "world-secret")
	t.Setenv("MAP_IDENTITY_URL", auth.URL)
	t.Setenv("AI_MODEL_BASE_URL", model.URL)
	t.Setenv("AI_MODEL_NAME", "test")
	app, pg := postgresInbox(t, "unused")
	enableTestAI(t, pg, true)
	call := func(secret string) int {
		r := httptest.NewRequest("POST", "/api/map/assistant-answer?channel_id=public", strings.NewReader(`{"question":"继续","history":[{"question":"本频道问题","answer":"本频道回答"}]}`))
		r.Header.Set("Authorization", "Bearer "+strings.Repeat("a", 64))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-AI-Control-Token", secret)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		return w.Code
	}
	if code := call("anonymous"); code != 403 || called {
		t.Fatalf("untrusted channel context: %d", code)
	}
	if code := call("world-secret"); code != 200 || !called {
		t.Fatalf("trusted channel context: %d", code)
	}
}

func TestAccountMemoryCannotCrossPasswordlessSession(t *testing.T) {
	app, pg := postgresInbox(t, "unused")
	inboxAccount(t, app, "MemoryA")
	inboxAccount(t, app, "MemoryB")
	var idA, idB string
	if err := pg.db.QueryRow("SELECT a.id,b.id FROM accounts a,accounts b WHERE a.username='MemoryA' AND b.username='MemoryB'").Scan(&idA, &idB); err != nil {
		t.Fatal(err)
	}
	create := func(account, session, body string) int64 {
		t.Helper()
		var id int64
		err := pg.db.QueryRow(`WITH c AS (INSERT INTO ai_conversations(account_id,scope_session,client_id,title) VALUES($1,$2,'c','c') RETURNING id)
			INSERT INTO ai_turns(conversation_id,client_id,user_text,assistant_text,status) SELECT id,'t',$3,'收到','completed' FROM c RETURNING id`, account, session, body).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	wanted := create(idA, "session-one", "我叫阿禾")
	create(idA, "session-two", "我叫另一个访客")
	create(idA, "", "我叫密码账户")
	last := create(idB, "session-one", "我叫其他账户")
	hits, err := pg.recallPrivateTurns(t.Context(), webmasterOwner{account: idA, session: "session-one"}, 0, last+1, last+1, "我的名字是什么", true)
	if err != nil || len(hits) != 1 || hits[0].ID != wanted {
		t.Fatalf("incorrect owner or paraphrase recall: %+v, %v", hits, err)
	}
}
