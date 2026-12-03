package chat

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequirementShelfAndApproval(t *testing.T) {
	t.Setenv("AI_CONTROL_TOKEN", "admin-key")
	t.Setenv("SITE_VERSION", "0.0.1")
	app, pg := postgresInbox(t, "worker-key")
	call := func(method, path, body, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("X-Site-Admin", "site-owner")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		return w
	}
	type book struct {
		ID                            int64
		State, Title, Result, Version string
	}
	shelf := func() []book {
		t.Helper()
		w := call("GET", "/api/requirements", "", "")
		res := inboxResponse[struct{ Items []book }](t, w, 200)
		if strings.Contains(w.Body.String(), "private") {
			t.Fatal("private dialogue published")
		}
		return res.Items
	}
	if len(shelf()) != 0 {
		t.Fatal("nonempty shelf")
	}
	var cid, tid, rid int64
	if err := pg.db.QueryRow("INSERT INTO ai_conversations(scope_session,client_id,title) VALUES('browser','c','private') RETURNING id").Scan(&cid); err != nil {
		t.Fatal(err)
	}
	if err := pg.db.QueryRow("INSERT INTO ai_turns(conversation_id,client_id,user_text,status) VALUES($1,'submission','private turn','completed') RETURNING id", cid).Scan(&tid); err != nil {
		t.Fatal(err)
	}
	if err := pg.db.QueryRow("INSERT INTO ai_requirements(turn_id,title) VALUES($1,'地图增加路标') RETURNING id", tid).Scan(&rid); err != nil {
		t.Fatal(err)
	}
	approve := "/internal/ai/requirements/" + fmt.Sprint(rid) + "/approve"
	requireInboxStatus(t, call("POST", approve, "{}", "worker-key"), 401)
	if got := shelf(); len(got) != 1 || got[0].State != "pending" {
		t.Fatal(got)
	}
	receipt := inboxResponse[struct{ ID int64 }](t, call("POST", approve, "{}", "admin-key"), 201)
	duplicate := inboxResponse[struct{ ID int64 }](t, call("POST", approve, "{}", "admin-key"), 200)
	if receipt.ID < 1 || receipt.ID != duplicate.ID || shelf()[0].State != "queued" {
		t.Fatal("approval not idempotent")
	}
	got := inboxResponse[struct {
		Handoffs []struct {
			RequirementID int64 `json:"requirement_id"`
			Brief         string
		}
	}](t, call("POST", "/api/webmaster/development/claim", `{"limit":1}`, "worker-key"), 200)
	if len(got.Handoffs) != 1 || got.Handoffs[0].RequirementID != rid || got.Handoffs[0].Brief != "地图增加路标" {
		t.Fatal(got)
	}
	progress := func(state, result, token string) *httptest.ResponseRecorder {
		return call("POST", "/api/webmaster/development/progress", fmt.Sprintf(`{"id":%d,"state":%q,"result":%q}`, receipt.ID, state, result), token)
	}
	requireInboxStatus(t, progress("finished", "未经领取", "worker-key"), 409)
	requireInboxStatus(t, progress("started", "", ""), 401)
	requireInboxStatus(t, progress("started", "", "worker-key"), 200)
	if shelf()[0].State != "started" {
		t.Fatal(shelf())
	}
	requireInboxStatus(t, progress("finished", "", "worker-key"), 400)
	requireInboxStatus(t, progress("finished", "路口已新增指路牌", "worker-key"), 200)
	requireInboxStatus(t, progress("finished", "路口已新增指路牌", "worker-key"), 200)
	requireInboxStatus(t, progress("started", "", "worker-key"), 200)
	requireInboxStatus(t, progress("finished", "覆盖结果", "worker-key"), 409)
	if got := shelf()[0]; got.State != "finished" || got.Result != "路口已新增指路牌" || got.Version != "0.0.1" {
		t.Fatal(got)
	}
}
