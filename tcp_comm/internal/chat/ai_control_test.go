package chat

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAIControlHandoffLifecycle(t *testing.T) {
	t.Setenv("AI_CONTROL_TOKEN", "control")
	app, pg := postgresInbox(t, "worker")
	inboxAccount(t, app, "Visitor")
	admin := func(method, path, body, bearer string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/internal/ai/"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Site-Admin", "site-owner")
		r.Header.Set("Authorization", "Bearer "+bearer)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		return w
	}
	type setting struct{ Enabled bool }
	if inboxResponse[setting](t, admin("GET", "settings", "", "control"), 200).Enabled {
		t.Fatal("enabled by default")
	}
	requireInboxStatus(t, admin("PUT", "settings", `{"enabled":true}`, "worker"), 401)
	requireInboxStatus(t, admin("PUT", "settings", `{}`, "control"), 400)
	if !inboxResponse[setting](t, admin("PUT", "settings", `{"enabled":true}`, "control"), 200).Enabled {
		t.Fatal("not enabled")
	}
	var cid, tid int64
	if err := pg.db.QueryRow(`INSERT INTO ai_conversations(account_id,scope_session,client_id,title) SELECT id,'','c','title' FROM accounts WHERE username='Visitor' RETURNING id`).Scan(&cid); err != nil {
		t.Fatal(err)
	}
	if err := pg.db.QueryRow(`INSERT INTO ai_turns(conversation_id,client_id,user_text,assistant_text,status) VALUES($1,'first','selected','my answer','completed') RETURNING id`, cid).Scan(&tid); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.db.Exec(`INSERT INTO ai_turns(conversation_id,client_id,user_text,status) VALUES($1,'later','never authorized','completed')`, cid); err != nil {
		t.Fatal(err)
	}
	claim := func(auth string) *httptest.ResponseRecorder {
		return inboxRequest(app, "POST", "development/claim", `{"limit":3}`, nil, auth)
	}
	type batch struct {
		Lease    string `json:"lease_token"`
		Handoffs []struct {
			ID        int64
			Brief     string
			User      string `json:"user_text"`
			Assistant string `json:"assistant_text"`
			Admin     string `json:"approved_by"`
		}
	}
	requireInboxStatus(t, claim("control"), 401)
	if len(inboxResponse[batch](t, claim("worker"), 200).Handoffs) != 0 {
		t.Fatal("unapproved turn claimed")
	}
	path := fmt.Sprintf("conversations/%d/handoffs", cid)
	body := fmt.Sprintf(`{"turn_id":%d,"brief":"only this scope"}`, tid)
	requireInboxStatus(t, admin("POST", path, body, ""), 401)
	requireInboxStatus(t, admin("POST", fmt.Sprintf("conversations/%d/handoffs", cid+999), body, "control"), 404)
	approvals := make(chan *httptest.ResponseRecorder, 5)
	for range cap(approvals) {
		go func() { approvals <- admin("POST", path, body, "control") }()
	}
	var id int64
	created := 0
	for range cap(approvals) {
		w := <-approvals
		if w.Code == 201 {
			created++
		} else {
			requireInboxStatus(t, w, 200)
		}
		receipt := inboxResponse[struct{ ID int64 }](t, w, w.Code)
		if receipt.ID < 1 || (id != 0 && id != receipt.ID) {
			t.Fatal("approval returned inconsistent ID")
		}
		id = receipt.ID
	}
	if created != 1 {
		t.Fatal("expected one new handoff", created)
	}
	requireInboxStatus(t, admin("POST", path, strings.ReplaceAll(body, "only this scope", "different scope"), "control"), 409)
	b := inboxResponse[batch](t, claim("worker"), 200)
	if len(b.Handoffs) != 1 || b.Handoffs[0].ID != id || b.Handoffs[0].Admin != "site-owner" || b.Handoffs[0].Brief != "only this scope" || b.Handoffs[0].User != "selected" || b.Handoffs[0].Assistant != "my answer" {
		t.Fatalf("invalid snapshot %+v", b)
	}
	if len(inboxResponse[batch](t, claim("worker"), 200).Handoffs) != 0 {
		t.Fatal("concurrently reoffered")
	}
	ack := func(lease string, ids string) *httptest.ResponseRecorder {
		return inboxRequest(app, "POST", "development/ack", fmt.Sprintf(`{"lease_token":%q,"ids":[%s]}`, lease, ids), nil, "worker")
	}
	ackID := fmt.Sprint(id)
	if _, err := pg.db.Exec(`UPDATE ai_handoffs SET lease_until=now()-interval '1 minute' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	requireInboxStatus(t, ack(b.Lease, ackID), 409)
	b2 := inboxResponse[batch](t, claim("worker"), 200)
	if len(b2.Handoffs) != 1 || b2.Lease == b.Lease {
		t.Fatal("lost expired claim")
	}
	requireInboxStatus(t, ack(b.Lease, ackID), 409)
	requireInboxStatus(t, ack(b2.Lease, ackID+",99999"), 409)
	requireInboxStatus(t, ack(b2.Lease, ackID), 200)
	requireInboxStatus(t, ack(b2.Lease, ackID), 200)
	turns := admin("GET", fmt.Sprintf("conversations/%d/turns", cid), "", "control")
	requireInboxStatus(t, turns, 200)
	if !strings.Contains(turns.Body.String(), `"handoff_state":"received"`) {
		t.Fatal("missing final handoff status", turns.Body)
	}
}
