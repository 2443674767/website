package chat

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReviewedStreamCommitAndReplay(t *testing.T) {
	app, pg := postgresInbox(t, "worker")
	inboxAccount(t, app, "ReviewerTest")
	srv := httptest.NewServer(app)
	defer srv.Close()
	client := &http.Client{Timeout: 8 * time.Second}
	connect := func() (*http.Response, *bufio.Scanner) {
		req, _ := http.NewRequest("GET", srv.URL+"/api/webmaster/development/reviewed/events", nil)
		req.Header.Set("Authorization", "Bearer worker")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 200 {
			t.Fatalf("stream: %d", resp.StatusCode)
		}
		return resp, bufio.NewScanner(resp.Body)
	}
	var cid, tid, rid, hid int64
	if err := pg.db.QueryRow("INSERT INTO ai_conversations(account_id,scope_session,client_id,title) SELECT id,'','c','review' FROM accounts WHERE username='ReviewerTest' RETURNING id").Scan(&cid); err != nil {
		t.Fatal(err)
	}
	if err := pg.db.QueryRow("INSERT INTO ai_turns(conversation_id,client_id,user_text,assistant_text,status) VALUES($1,'a','private user','private assistant','completed') RETURNING id", cid).Scan(&tid); err != nil {
		t.Fatal(err)
	}
	if err := pg.db.QueryRow("INSERT INTO ai_requirements(turn_id,title) VALUES($1,'test') RETURNING id", tid).Scan(&rid); err != nil {
		t.Fatal(err)
	}
	resp, lines := connect()
	defer resp.Body.Close()
	if !lines.Scan() || lines.Text() != ": listening" {
		t.Fatal("unexpected initial backlog")
	}
	tx, err := pg.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err = tx.QueryRow("INSERT INTO ai_handoffs(conversation_id,turn_id,brief,approved_by,user_text,assistant_text) VALUES($1,$2,'approved scope','gemini','private user','private assistant') RETURNING id", cid, tid).Scan(&hid); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("UPDATE ai_requirements SET handoff_id=$1,state='queued' WHERE id=$2", hid, rid); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	readJob := func(s *bufio.Scanner) {
		for s.Scan() {
			raw, ok := strings.CutPrefix(s.Text(), "data: ")
			if !ok {
				continue
			}
			var b reviewedBrief
			if json.Unmarshal([]byte(raw), &b) != nil || b.ID != hid || b.RequirementID != rid || b.Brief != "approved scope" || strings.Contains(raw, "private") {
				t.Fatal("wrong event", raw)
			}
			return
		}
		t.Fatalf("no event: %v", s.Err())
	}
	readJob(lines)
	resp.Body.Close()
	replay, again := connect()
	readJob(again)
	replay.Body.Close()
	body := fmt.Sprintf(`{"id":%d}`, hid)
	requireInboxStatus(t, inboxRequest(app, "POST", "development/reviewed/received", body, nil, "bad"), 401)
	for range 2 {
		requireInboxStatus(t, inboxRequest(app, "POST", "development/reviewed/received", body, nil, "worker"), 200)
	}
	empty, done := connect()
	defer empty.Body.Close()
	if !done.Scan() || done.Text() != ": listening" {
		t.Fatal("acknowledged job replayed")
	}
	if _, err = pg.db.Exec("UPDATE ai_handoffs SET approved_by='ai-reviewer', acknowledged_at=NULL WHERE id=$1", hid); err != nil {
		t.Fatal(err)
	}
	requireInboxStatus(t, inboxRequest(app, "POST", "development/reviewed/received", body, nil, "worker"), 404)
}
