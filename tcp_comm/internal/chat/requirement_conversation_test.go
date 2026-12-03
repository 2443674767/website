package chat

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func enterRequirement(app *Server, rid int64, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", fmt.Sprintf("/api/ai/requirements/%d/conversation", rid), strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	for _, cookie := range cookies {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, r)
	return w
}

func TestRequirementConversationPrivateOwnersAndReplay(t *testing.T) {
	app, pg := postgresInbox(t, "worker")
	enableTestAI(t, pg, true)
	author := inboxAccount(t, app, "Author")
	reader := inboxAccount(t, app, "Reader")
	origin := inboxResponse[aiConversation](t, inboxRequest(app, "POST", aiCollection,
		`{"client_id":"original","title":"私聊项目细节"}`, author, ""), 201)
	submit := fmt.Sprintf("%s/%d/turns", aiCollection, origin.ID)
	requireInboxStatus(t, inboxRequest(app, "POST", submit, `{"client_id":"suggest","text":"提交需求 公共地图路标"}`, author, ""), 200)
	var rid int64
	if err := pg.db.QueryRow("SELECT id FROM ai_requirements WHERE title='公共地图路标'").Scan(&rid); err != nil {
		t.Fatal(err)
	}
	requireInboxStatus(t, enterRequirement(app, rid), 401)
	requireInboxStatus(t, enterRequirement(app, rid+1000, reader), 404)
	if got := inboxResponse[aiConversation](t, enterRequirement(app, rid, author), 200).ID; got != origin.ID {
		t.Fatalf("author routed to %d instead of %d", got, origin.ID)
	}
	const attempts = 6
	replies := make(chan *httptest.ResponseRecorder, attempts)
	for i := 0; i < attempts; i++ {
		go func() { replies <- enterRequirement(app, rid, reader) }()
	}
	var linked int64
	for i := 0; i < attempts; i++ {
		got := inboxResponse[aiConversation](t, <-replies, 200).ID
		if got == origin.ID || got == 0 || (linked != 0 && linked != got) {
			t.Fatalf("isolated conversation changed: %d versus %d original %d", got, linked, origin.ID)
		}
		linked = got
	}
	history := func(id int64, cookie *http.Cookie) *httptest.ResponseRecorder {
		return inboxRequest(app, "GET", fmt.Sprintf("%s/%d", aiCollection, id), "", cookie, "")
	}
	requireInboxStatus(t, history(origin.ID, reader), 404)
	requireInboxStatus(t, history(linked, author), 404)
	info := inboxResponse[struct {
		Conversation aiConversation
		Turns        []aiTurn
	}](t, history(linked, reader), 200)
	if info.Conversation.Mode != "development" || len(info.Turns) != 1 || !strings.Contains(info.Turns[0].AssistantText, "公共地图路标") || strings.Contains(info.Conversation.Title, "私聊项目细节") {
		t.Fatal(info)
	}
	recent := inboxRequest(app, "POST", fmt.Sprintf("%s/%d/turns", aiCollection, linked), `{"client_id":"look","text":"查询进度"}`, reader, "")
	if body := recent.Body.String(); recent.Code != 200 || !strings.Contains(body, "公共地图路标") || !strings.Contains(body, "待确认") {
		t.Fatal(body)
	}
	enableTestAI(t, pg, false)
	if got := inboxResponse[aiConversation](t, enterRequirement(app, rid, reader), 200).ID; got != linked {
		t.Fatal("existing history hidden while paused")
	}
	other := inboxAccount(t, app, "Other")
	if newID := inboxResponse[aiConversation](t, enterRequirement(app, rid, other), 200).ID; newID == linked || newID == origin.ID {
		t.Fatal("new visitor inherited a private conversation")
	}
}

func TestArchivedRequirementConversation(t *testing.T) {
	app, pg := postgresInbox(t, "worker")
	enableTestAI(t, pg, true)
	cookie := inboxAccount(t, app, "Reader")
	var id int64
	if err := pg.db.QueryRow(`INSERT INTO ai_requirements(title,state,result,release_version,archive_key) VALUES('历史书架','finished','可从地图进入','0.0.63','test-archive') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	c := inboxResponse[aiConversation](t, enterRequirement(app, id, cookie), 200)
	history := inboxResponse[struct{ Turns []aiTurn }](t, inboxRequest(app, "GET", fmt.Sprintf("%s/%d", aiCollection, c.ID), "", cookie, ""), 200)
	if len(history.Turns) != 1 || !strings.Contains(history.Turns[0].AssistantText, "0.0.63") || !strings.Contains(history.Turns[0].AssistantText, "可从地图进入") {
		t.Fatal(history)
	}
}

func TestRequirementConversationIsolatedByBrowserMemory(t *testing.T) {
	app, pg := postgresInbox(t, "worker")
	enableTestAI(t, pg, true)
	author := inboxAccount(t, app, "Author")
	origin := inboxResponse[aiConversation](t, inboxRequest(app, "POST", aiCollection, createAIExample, author, ""), 201)
	requireInboxStatus(t, inboxRequest(app, "POST", fmt.Sprintf("%s/%d/turns", aiCollection, origin.ID), `{"client_id":"submit","text":"提交需求 地图"}`, author, ""), 200)
	var id int64
	if err := pg.db.QueryRow("SELECT id FROM ai_requirements WHERE title='地图'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	guestRequest := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"nickname":"visitor"}`))
	guestRequest.Header.Set("Content-Type", "application/json")
	login := httptest.NewRecorder()
	app.ServeHTTP(login, guestRequest)
	requireInboxStatus(t, login, 200)
	guest := login.Result().Cookies()[0]
	requireInboxStatus(t, enterRequirement(app, id, guest), 409)
	establish := func() *http.Cookie {
		t.Helper()
		w := inboxRequest(app, "GET", aiCollection, "", guest, "")
		requireInboxStatus(t, w, 200)
		for _, cookie := range w.Result().Cookies() {
			if cookie.Name == browserMemoryCookie {
				return cookie
			}
		}
		t.Fatal("missing browser memory")
		return nil
	}
	left, right := establish(), establish()
	first := inboxResponse[aiConversation](t, enterRequirement(app, id, guest, left), 200).ID
	second := inboxResponse[aiConversation](t, enterRequirement(app, id, guest, right), 200).ID
	if first == second || first == origin.ID || second == origin.ID {
		t.Fatal("shared someone else's conversation")
	}
	if another := inboxResponse[aiConversation](t, enterRequirement(app, id, guest, left), 200).ID; another != first {
		t.Fatal("same browser lost conversation")
	}
	r := httptest.NewRequest("POST", fmt.Sprintf("/api/ai/requirements/%d/conversation", id), strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://other.example")
	r.AddCookie(guest)
	r.AddCookie(left)
	w := httptest.NewRecorder()
	app.ServeHTTP(w, r)
	requireInboxStatus(t, w, 403)
}
