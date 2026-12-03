package chat

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAdminAIHistoryByDSHUser(t *testing.T) {
	t.Setenv("AI_CONTROL_TOKEN", "control")
	app, pg := postgresInbox(t, "worker")
	const account = "6e05708c35cc9108be1ca999429cd8c42f5c196d2cc667e06df520f38e3e09dd"
	const browser = "a53eb315cea7407709589fd5804714cd9bd866d32167c18a311a9e1f3bea88f7"
	const label = "账号 · Open · 6e05708c"
	_, err := pg.db.Exec(`
		INSERT INTO accounts(id, username, username_key, password_hash, password_set)
		VALUES ('open-id','Open','open','',false);
		INSERT INTO ai_conversations(id,account_id,scope_session,client_id,title,mode) VALUES
		(1,'open-id','login-1','dev','需求','development'),
		(2,'open-id','login-2','map:private','地图私聊','general'),
		(3,NULL,repeat('b',64),'general','问答','general'),
		(4,NULL,'','legacy','旧对话','development'),
		(5,NULL,repeat('B',64),'invalid','旧对话','general'),
		(6,NULL,repeat('a',64),'empty','空对话','general');
		INSERT INTO ai_turns(id,conversation_id,client_id,user_text,assistant_text,status,created_at)
		SELECT n,1,n::text,'private question','private answer','completed',now()-interval '1 day'
		FROM generate_series(1,20) n;
		INSERT INTO ai_turns(id,conversation_id,client_id,user_text,status,created_at) VALUES
		(21,2,'old','stale request','pending',now()-interval '1 hour'),
		(22,2,'live','current request','pending',now()),
		(23,3,'guest','guest only','failed',now()+interval '2 minutes'),
		(24,4,'bad','invalid owner','completed',now()),
		(25,5,'bad','invalid owner','completed',now());
		INSERT INTO ai_handoffs(conversation_id,turn_id,brief,approved_by,user_text,assistant_text)
		VALUES (1,20,'approved task','site owner','private question','private answer')
	`)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path, bearer string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/internal/ai/users"+path, nil)
		r.Header.Set("Authorization", "Bearer "+bearer)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		return w
	}
	for _, path := range []string{"", "/" + account + "/turns"} {
		requireInboxStatus(t, get(path, "worker"), 401)
		requireInboxStatus(t, get(path, ""), 401)
	}
	r := get("", "control")
	list := inboxResponse[struct {
		Items []struct {
			ID, Label string
			TurnCount int       `json:"turn_count"`
			UpdatedAt time.Time `json:"updated_at"`
		}
	}](t, r, 200).Items
	if len(list) != 2 || list[0].ID != browser || list[0].Label != "游客 · a53eb315" || list[0].TurnCount != 1 ||
		list[1].ID != account || list[1].Label != label || list[1].TurnCount != 22 || !list[0].UpdatedAt.After(list[1].UpdatedAt) {
		t.Fatalf("incorrect user list: %+v", list)
	}
	for _, private := range []string{"private question", "private answer", "guest only", "open-id", "login-1", strings.Repeat("b", 64)} {
		if strings.Contains(r.Body.String(), private) {
			t.Fatalf("private content in index: %s", private)
		}
	}
	type page struct {
		Label string
		Items []struct {
			ID                  int64
			Status, Mode, Brief string
			UserText            string `json:"user_text"`
			AssistantText       string `json:"assistant_text"`
			HandoffState        string `json:"handoff_state"`
			ConversationID      int64  `json:"conversation_id"`
		}
		Next int64
	}
	path := "/" + account + "/turns"
	first := inboxResponse[page](t, get(path, "control"), 200)
	if first.Label != label || len(first.Items) != 20 || first.Next != 3 {
		t.Fatalf("first page: %+v", first)
	}
	for i, turn := range first.Items {
		if turn.ID != int64(22-i) {
			t.Fatalf("unexpected order or cross-owner turn: %d", turn.ID)
		}
	}
	live, stale, handoff := first.Items[0], first.Items[1], first.Items[2]
	if live.Status != "pending" || live.ConversationID != 2 || live.Mode != "general" || stale.Status != "failed" ||
		handoff.ConversationID != 1 || handoff.Mode != "development" || handoff.UserText != "private question" ||
		handoff.AssistantText != "private answer" || handoff.HandoffState != "queued" || handoff.Brief != "approved task" {
		t.Fatalf("incorrect turn state: %+v %+v %+v", live, stale, handoff)
	}
	last := inboxResponse[page](t, get(fmt.Sprintf("%s?before=%d", path, first.Next), "control"), 200)
	if last.Next != 0 || len(last.Items) != 2 || last.Items[0].ID != 2 || last.Items[1].ID != 1 {
		t.Fatalf("last page: %+v", last)
	}
	empty := inboxResponse[page](t, get(path+"?before=1", "control"), 200)
	if empty.Label != label || empty.Items == nil || len(empty.Items) != 0 {
		t.Fatalf("empty page: %+v", empty)
	}
	guest := inboxResponse[page](t, get("/"+browser+"/turns", "control"), 200)
	if len(guest.Items) != 1 || guest.Items[0].UserText != "guest only" {
		t.Fatalf("guest history: %+v", guest)
	}
	requireInboxStatus(t, get(path+"?before=-1", "control"), 400)
	requireInboxStatus(t, get("/"+strings.Repeat("f", 64)+"/turns", "control"), 404)
	requireInboxStatus(t, get("/"+strings.ToUpper(account)+"/turns", "control"), 400)
}
