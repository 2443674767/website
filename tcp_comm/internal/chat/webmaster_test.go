package chat

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const inboxPath = "/api/webmaster/"

func inboxRequest(app *Server, method, path, body string, cookie *http.Cookie, bearer string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, inboxPath+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+bearer)
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, r)
	return w
}

func requireInboxStatus(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("got HTTP %d, want %d: %s", w.Code, status, w.Body)
	}
}

type inboxTestMessage struct {
	ID        int64     `json:"id"`
	Text      string    `json:"text"`
	Username  string    `json:"username"`
	CreatedAt time.Time `json:"created_at"`
}
type inboxTestBatch struct {
	LeaseToken   string             `json:"lease_token"`
	HistoryScope string             `json:"history_scope"`
	Messages     []inboxTestMessage `json:"messages"`
}

func inboxResponse[T any](t *testing.T, w *httptest.ResponseRecorder, status int) T {
	t.Helper()
	requireInboxStatus(t, w, status)
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func postgresInbox(t *testing.T, bearer string) (*Server, *postgresStore) {
	t.Helper()
	t.Setenv("WEBMASTER_INBOX_TOKEN", bearer)
	store := isolatedPostgres(t)
	app := NewServer(store, t.TempDir(), nil, nil)
	t.Cleanup(app.Close)
	return app, store.metadata.(*postgresStore)
}

func inboxAccount(t *testing.T, app *Server, name string) *http.Cookie {
	t.Helper()
	return inboxIdentity(t, app, "register", name, "test-password")
}

func inboxIdentity(t *testing.T, app *Server, action, name, password string) *http.Cookie {
	t.Helper()
	body := fmt.Sprintf(`{"username":%q,"password":%q}`, name, password)
	r := httptest.NewRequest("POST", "/api/accounts/"+action, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	app.ServeHTTP(w, r)
	requireInboxStatus(t, w, 200)
	return w.Result().Cookies()[0]
}

func TestWebmasterAuthentication(t *testing.T) {
	t.Setenv("WEBMASTER_INBOX_TOKEN", "worker-fixture")
	ts, _ := testServer(t)
	guest := login(t, ts, "worker-fixture")
	for _, path := range []string{"claim", "ack"} {
		for _, cookie := range []*http.Cookie{nil, guest} {
			resp := request(t, ts, "POST", inboxPath+path+"?token=worker-fixture", "{}", cookie)
			resp.Body.Close()
			if resp.StatusCode != 401 {
				t.Fatalf("%s status %d", path, resp.StatusCode)
			}
		}
	}
	for _, method := range []string{"GET", "POST"} {
		for i, cookie := range []*http.Cookie{nil, guest} {
			resp := request(t, ts, method, inboxPath+"messages", "{}", cookie)
			resp.Body.Close()
			if want := []int{401, 403}[i]; resp.StatusCode != want {
				t.Fatalf("%s got %d want %d", method, resp.StatusCode, want)
			}
		}
	}
}

func TestWebmasterUnconfiguredCollector(t *testing.T) {
	app, _ := postgresInbox(t, "")
	requireInboxStatus(t, inboxRequest(app, "POST", "claim", `{"limit":1}`, nil, "worker-fixture"), 503)
}

func TestWebmasterPasswordlessAccountsOnlySeeTheirSubmittingSession(t *testing.T) {
	app, pg := postgresInbox(t, "worker-fixture")
	first := inboxIdentity(t, app, "register", "Open", "")
	req := `{"client_id":"same","text":"my private note"}`
	submit := func(c *http.Cookie, body string, status int) inboxTestMessage {
		return inboxResponse[inboxTestMessage](t, inboxRequest(app, "POST", "messages", body, c, ""), status)
	}
	history := func(c *http.Cookie) inboxTestBatch {
		return inboxResponse[inboxTestBatch](t, inboxRequest(app, "GET", "messages", "", c, ""), 200)
	}
	original := submit(first, req, 201)
	if replay := submit(first, req, 200); replay != original {
		t.Fatalf("session replay %+v", replay)
	}
	other := inboxIdentity(t, app, "login", "Open", "")
	if batch := history(other); batch.HistoryScope != "session" || len(batch.Messages) != 0 {
		t.Fatalf("passwordless history leaked: %+v", batch)
	}
	own := submit(other, `{"client_id":"same","text":"different session"}`, 201)
	if own.ID == original.ID {
		t.Fatal("shared idempotency key namespace")
	}
	protected := inboxAccount(t, app, "Protected")
	if _, err := pg.db.Exec("UPDATE accounts SET password_set=NULL"); err != nil {
		t.Fatal(err)
	}
	if batch := history(first); batch.HistoryScope != "session" || len(batch.Messages) != 1 || batch.Messages[0] != original {
		t.Fatalf("original history %+v", batch)
	}
	if batch := history(other); batch.HistoryScope != "session" || len(batch.Messages) != 1 || batch.Messages[0] != own {
		t.Fatalf("second history %+v", batch)
	}
	if batch := history(protected); batch.HistoryScope != "account" {
		t.Fatalf("protected history %+v", batch)
	}
}

func TestWebmasterPrivateHistoryAndIdempotency(t *testing.T) {
	app, _ := postgresInbox(t, "worker-fixture")
	alice, bob := inboxAccount(t, app, "Alice"), inboxAccount(t, app, "Bob")
	post := func(cookie *http.Cookie, body string) *httptest.ResponseRecorder {
		return inboxRequest(app, "POST", "messages", body, cookie, "")
	}
	requestBody := `{"client_id":"one","text":"  给站长的意见  "}`
	const n = 6
	var wg sync.WaitGroup
	responses := make([]*httptest.ResponseRecorder, n)
	for i := range responses {
		wg.Add(1)
		go func() { defer wg.Done(); responses[i] = post(alice, requestBody) }()
	}
	wg.Wait()
	created := 0
	var original inboxTestMessage
	for _, w := range responses {
		if w.Code == 201 {
			created++
		} else {
			requireInboxStatus(t, w, 200)
		}
		msg := inboxResponse[inboxTestMessage](t, w, w.Code)
		if msg.ID <= 0 || msg.Text != "给站长的意见" || msg.Username != "" || msg.CreatedAt.IsZero() || original.ID != 0 && original != msg {
			t.Fatalf("receipt %+v", msg)
		}
		original = msg
	}
	if created != 1 {
		t.Fatalf("created %d rows", created)
	}
	requireInboxStatus(t, post(alice, `{"client_id":"one","text":"修改内容"}`), 409)
	bobMessage := inboxResponse[inboxTestMessage](t, post(bob, requestBody), 201)
	if bobMessage.ID == original.ID {
		t.Fatal("reused another account's receipt")
	}
	for _, body := range []string{`{"client_id":"x","text":"  "}`, `{"client_id":"x","text":"` + strings.Repeat("字", 4001) + `"}`, `{"client_id":"!","text":"test"}`, `{"client_id":"x","text":"test","account_id":"Bob"}`} {
		requireInboxStatus(t, post(alice, body), 400)
	}
	last := inboxResponse[inboxTestMessage](t, post(alice, `{"client_id":"two","text":"下一条"}`), 201)
	page := func(cookie *http.Cookie, path string) []inboxTestMessage {
		return inboxResponse[inboxTestBatch](t, inboxRequest(app, "GET", path, "", cookie, ""), 200).Messages
	}
	alice = inboxIdentity(t, app, "login", "Alice", "test-password")
	if items := page(alice, "messages"); len(items) != 2 || items[0] != last || items[1] != original {
		t.Fatalf("Alice history %+v", items)
	}
	if items := page(alice, fmt.Sprintf("messages?before=%d", last.ID)); len(items) != 1 || items[0] != original {
		t.Fatalf("history cursor %+v", items)
	}
	if items := page(bob, "messages?account_id="+url.QueryEscape("Alice")); len(items) != 1 || items[0] != bobMessage {
		t.Fatalf("Bob history %+v", items)
	}
	requireInboxStatus(t, inboxRequest(app, "GET", "messages?before=-1", "", alice, ""), 400)
}

func TestWebmasterClaimExpiryAndAtomicAck(t *testing.T) {
	const bearer = "worker-fixture"
	app, pg := postgresInbox(t, bearer)
	alice := inboxAccount(t, app, "Alice")
	post := func(body string) inboxTestMessage {
		return inboxResponse[inboxTestMessage](t, inboxRequest(app, "POST", "messages", body, alice, ""), 201)
	}
	a := post(`{"client_id":"a","text":"first"}`)
	b := post(`{"client_id":"b","text":"second"}`)
	claim := func(n int) *httptest.ResponseRecorder {
		return inboxRequest(app, "POST", "claim", fmt.Sprintf(`{"limit":%d}`, n), nil, bearer)
	}
	requireInboxStatus(t, inboxRequest(app, "POST", "claim", `{"limit":1}`, alice, "wrong"), 401)
	requireInboxStatus(t, claim(0), 400)
	requireInboxStatus(t, claim(51), 400)
	claims := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { claims <- claim(1) }()
	}
	leased := map[int64]string{}
	for range 2 {
		batch := inboxResponse[inboxTestBatch](t, <-claims, 200)
		if len(batch.Messages) != 1 || batch.Messages[0].Username != "Alice" || batch.LeaseToken == "" {
			t.Fatalf("bad claim %+v", batch)
		}
		leased[batch.Messages[0].ID] = batch.LeaseToken
	}
	if leased[a.ID] == "" || leased[b.ID] == "" || leased[a.ID] == leased[b.ID] {
		t.Fatalf("concurrent claims %#v", leased)
	}
	empty := func() {
		batch := inboxResponse[inboxTestBatch](t, claim(50), 200)
		if batch.Messages == nil || len(batch.Messages) != 0 {
			t.Fatalf("unexpected claim %+v", batch)
		}
	}
	empty()
	ack := func(lease string, ids ...int64) *httptest.ResponseRecorder {
		payload, err := json.Marshal(map[string]any{"lease_token": lease, "ids": ids})
		if err != nil {
			t.Fatal(err)
		}
		return inboxRequest(app, "POST", "ack", string(payload), nil, bearer)
	}
	requireInboxStatus(t, ack(leased[a.ID], a.ID, b.ID), 409)
	requireInboxStatus(t, ack(leased[a.ID], a.ID, a.ID), 400)
	if _, err := pg.db.Exec("UPDATE webmaster_messages SET lease_until=now()-interval '1 second' WHERE id=$1", a.ID); err != nil {
		t.Fatal(err)
	}
	requireInboxStatus(t, ack(leased[a.ID], a.ID), 409)
	retry := inboxResponse[inboxTestBatch](t, claim(50), 200)
	if len(retry.Messages) != 1 || retry.Messages[0].ID != a.ID || retry.LeaseToken == leased[a.ID] {
		t.Fatalf("expired retry %+v", retry)
	}
	requireInboxStatus(t, ack(leased[a.ID], a.ID), 409)
	for range 2 {
		result := inboxResponse[map[string]int](t, ack(retry.LeaseToken, a.ID), 200)
		if result["acknowledged"] != 1 {
			t.Fatalf("bad ACK %v", result)
		}
	}
	requireInboxStatus(t, ack(leased[b.ID], b.ID), 200)
	empty()
}

func TestWebmasterRejectsDisplayedSessionAfterCookieSwitch(t *testing.T) {
	app, pg := postgresInbox(t, "worker-fixture")
	old := inboxAccount(t, app, "Alice")
	current := inboxAccount(t, app, "Bob")
	before, err := pg.Session(old.Value)
	if err != nil {
		t.Fatal(err)
	}
	after, err := pg.Session(current.Value)
	if err != nil {
		t.Fatal(err)
	}
	fromPage := func(method, expected string) *httptest.ResponseRecorder {
		body := `{"client_id":"only-once","text":"draft on the old tab"}`
		r := httptest.NewRequest(method, inboxPath+"messages", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Expected-Session", expected)
		r.AddCookie(current)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		return w
	}
	for _, expected := range []string{before.ID, ""} {
		for _, method := range []string{"GET", "POST"} {
			problem := inboxResponse[map[string]string](t, fromPage(method, expected), 409)
			if problem["code"] != "session_changed" {
				t.Fatalf("ambiguous conflict: %v", problem)
			}
		}
	}
	history := inboxResponse[inboxTestBatch](t, fromPage("GET", after.ID), 200)
	if len(history.Messages) != 0 {
		t.Fatalf("stale submission was stored: %+v", history)
	}
	requireInboxStatus(t, fromPage("POST", after.ID), 201)
}
