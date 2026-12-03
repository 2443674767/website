package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAdminMessageArchive(t *testing.T) {
	t.Setenv("AI_CONTROL_TOKEN", "admin")
	app, pg := postgresInbox(t, "worker")
	alice := inboxAccount(t, app, "Alice")
	get := func(path, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/internal/ai/messages"+path, nil)
		r.AddCookie(alice)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		return w
	}
	requireInboxStatus(t, get("", "worker"), 401)
	type row struct {
		ID                         int64
		Sender, Source, Kind, Text string
	}
	type batch struct {
		Items []row
		Next  string
	}
	for _, query := range []string{
		"INSERT INTO messages(channel_id,client_id,session_id,nickname,kind,text,created_at) SELECT 'public',i::text,'u','Alice','text','channel msg','2026-01-01T00:00:00Z' FROM generate_series(1,21) i",
		"INSERT INTO friendships(id,account_a,account_b,name_a,name_b,requester,generation,state) VALUES('a:b','a','b','Alice','Bob','a','gen','removed'),('a:c','a','c','Alice','Claire','a','gen','accepted')",
		"INSERT INTO direct_messages(pair,id,sender_id,client_id,text,created_at) SELECT pair,i,'a',i::text,'dm msg','2026-01-01T00:00:00Z' FROM generate_series(1,11) i, unnest(ARRAY['a:b','a:c']) pair",
	} {
		if _, err := pg.db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	requireInboxStatus(t, inboxRequest(app, "POST", "messages", `{"client_id":"a","text":"inbox msg"}`, alice, ""), 201)
	for _, tc := range []struct {
		kind, text string
		count      int
	}{{"channel", "channel msg", 21}, {"direct", "dm msg", 22}, {"webmaster", "inbox msg", 1}} {
		path := "?kind=" + tc.kind
		page := inboxResponse[batch](t, get(path, "admin"), 200)
		seen := map[row]bool{}
		for i := 0; ; i++ {
			if i > 1 || len(page.Items) != min(20, tc.count-len(seen)) {
				t.Fatalf("invalid page %+v", page)
			}
			for _, r := range page.Items {
				if seen[r] || r.Text != tc.text || r.Sender != "Alice" || r.Source == "" || r.Kind != "text" {
					t.Fatalf("unexpected %+v", r)
				}
				seen[r] = true
			}
			if page.Next == "" {
				break
			}
			page = inboxResponse[batch](t, get(path+"&before="+url.QueryEscape(page.Next), "admin"), 200)
		}
		if len(seen) != tc.count {
			t.Fatal(tc.kind, len(seen))
		}
	}
	requireInboxStatus(t, get("?kind=???", "admin"), 400)
	requireInboxStatus(t, get("?before=invalid", "admin"), 400)
}

func TestPrivateMessagesDeliveredLiveOnce(t *testing.T) {
	app, pg := postgresInbox(t, "worker")
	cookie := inboxAccount(t, app, "First")
	me, err := pg.Session(cookie.Value)
	if err != nil {
		t.Fatal(err)
	}
	friend := inboxAccount(t, app, "Friend")
	them, err := pg.Session(friend.Value)
	if err != nil {
		t.Fatal(err)
	}
	gen := randomID()
	_, err = pg.db.Exec("INSERT INTO friendships(id,account_a,account_b,name_a,name_b,requester,generation,state) VALUES($1,$2,$3,'First','Friend',$2,$4,'accepted')", friendPair(me.AccountID, them.AccountID), me.AccountID, them.AccountID, gen)
	if err != nil {
		t.Fatal(err)
	}
	sockets := []*client{}
	for _, id := range []string{me.AccountID, them.AccountID, "other", ""} {
		c := &client{user: Session{AccountID: id}, send: make(chan []byte, 10)}
		app.hub.clients[c] = true
		defer delete(app.hub.clients, c)
		sockets = append(sockets, c)
	}
	for range 2 {
		r := httptest.NewRequest("POST", "/api/friends/"+them.AccountID+"/messages", strings.NewReader(`{"client_id":"once","text":"实时"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("If-Match", gen)
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		requireInboxStatus(t, w, 200)
	}
	for i, c := range sockets {
		if i >= 2 {
			if len(c.send) > 0 {
				t.Fatal("private message leaked")
			}
			continue
		}
		if len(c.send) != 1 {
			t.Fatalf("wanted one live delivery, got %d", len(c.send))
		}
		var e struct {
			Type, Generation string
			Message          directMessage
		}
		if err := json.Unmarshal(<-c.send, &e); err != nil || e.Type != "direct_message" || e.Generation != gen || e.Message.Text != "实时" {
			t.Fatal(e, err)
		}
	}
	r := httptest.NewRequest("GET", "/api/friends/"+them.AccountID+"/messages?before=3", nil)
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	app.ServeHTTP(w, r)
	requireInboxStatus(t, w, 403)
}

func TestAdminMediaRangeAndAuthentication(t *testing.T) {
	t.Setenv("AI_CONTROL_TOKEN", "media-admin")
	app, pg := postgresInbox(t, "worker")
	payload := "example photo binary"
	if err := app.objects.putMedia(context.Background(), "photo.jpg", "image/jpeg", strings.NewReader(payload), int64(len(payload))); err != nil {
		t.Fatal(err)
	}
	msg, _, err := pg.saveMessage(Message{SessionID: "u", ClientID: "photo", Nickname: "u", Kind: "photo", Media: "photo.jpg", MIME: "image/jpeg"})
	if err != nil {
		t.Fatal(err)
	}
	get := func(id int64, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", fmt.Sprintf("/internal/ai/messages/%d/media", id), nil)
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Range", "bytes=1-3")
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		return w
	}
	requireInboxStatus(t, get(msg.ID, "worker"), 401)
	requireInboxStatus(t, get(msg.ID+1, "media-admin"), 404)
	w := get(msg.ID, "media-admin")
	requireInboxStatus(t, w, 206)
	if w.Body.String() != payload[1:4] || w.Header().Get("Content-Type") != "image/jpeg" || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("unexpected range", w.Header(), w.Body)
	}
}
