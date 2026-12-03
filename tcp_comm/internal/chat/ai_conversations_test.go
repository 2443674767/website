package chat

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const aiCollection = "ai/conversations"
const createAIExample = `{"client_id":"idea","title":"日历"}`

func enableTestAI(t *testing.T, pg *postgresStore, enabled bool) {
	t.Helper()
	if _, err := pg.db.Exec("UPDATE ai_settings SET enabled=$1 WHERE id=1", enabled); err != nil {
		t.Fatal(err)
	}
}

func TestAIConversationSwitchAndSessionPrivacy(t *testing.T) {
	app, pg := postgresInbox(t, "inbox-test")
	first := inboxIdentity(t, app, "register", "Open", "")
	req := func(method, path, body string, c *http.Cookie) *httptest.ResponseRecorder {
		return inboxRequest(app, method, path, body, c, "")
	}
	requireInboxStatus(t, req("GET", aiCollection, "", nil), 401)
	guestRequest := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"nickname":"visitor"}`))
	guestRequest.Header.Set("Content-Type", "application/json")
	guestLogin := httptest.NewRecorder()
	app.ServeHTTP(guestLogin, guestRequest)
	requireInboxStatus(t, guestLogin, 200)
	guest := guestLogin.Result().Cookies()[0]
	requireInboxStatus(t, req("GET", aiCollection, "", guest), 200)
	// A nickname alone cannot authorize a write without the browser memory cookie.
	requireInboxStatus(t, req("POST", aiCollection, createAIExample, guest), 409)
	list := inboxResponse[struct {
		Enabled      bool
		HistoryScope string `json:"history_scope"`
	}](t, req("GET", aiCollection, "", first), 200)
	if list.Enabled || list.HistoryScope != "" {
		t.Fatalf("unexpected defaults: %+v", list)
	}
	requireInboxStatus(t, req("POST", aiCollection, `{"client_id":"other","mode":"general","title":"普通"}`, first), 403)
	enableTestAI(t, pg, true)
	conv := inboxResponse[struct{ ID int64 }](t, req("POST", aiCollection, createAIExample, first), 201)
	requireInboxStatus(t, req("POST", aiCollection, createAIExample, first), 200)
	requireInboxStatus(t, req("POST", aiCollection, `{"client_id":"idea","title":"changed"}`, first), 409)
	idPath := fmt.Sprintf("%s/%d", aiCollection, conv.ID)
	other := inboxIdentity(t, app, "login", "Open", "")
	requireInboxStatus(t, req("GET", idPath, "", other), 404)
	requireInboxStatus(t, req("POST", idPath+"/turns", `{"client_id":"x","text":"private"}`, other), 404)
	if rec := req("GET", aiCollection, "", other); strings.Contains(rec.Body.String(), "日历") {
		t.Fatal("conversation leaked across unprotected logins")
	}
	enableTestAI(t, pg, false)
	requireInboxStatus(t, req("POST", idPath+"/turns", `{"client_id":"new","text":"私密讨论"}`, first), 200)
	requireInboxStatus(t, req("GET", idPath, "", first), 404)
	requireInboxStatus(t, req("POST", "messages", `{"client_id":"unchanged","text":"留言"}`, first), 201)
}

// Even the same authenticated account can only read the live response.
func TestVisitorCannotRestoreAITranscripts(t *testing.T) {
	t.Setenv("AI_CONTROL_TOKEN", "admin")
	app, _ := postgresInbox(t, "worker")
	user := inboxAccount(t, app, "Private")
	const create = `{"client_id":"test","title":"private conversation title"}`
	c := inboxResponse[aiConversation](t, inboxRequest(app, "POST", aiCollection, create, user, ""), 201)
	path := fmt.Sprintf("%s/%d", aiCollection, c.ID)
	const send = `{"client_id":"secret","text":"previously private description"}`
	requireInboxStatus(t, inboxRequest(app, "POST", path+"/turns", send, user, ""), 200)
	for _, url := range []string{aiCollection, aiCollection + "?before=90&mode=development", path, path + "?before=88"} {
		r := inboxRequest(app, "GET", url, "", user, "")
		if strings.Contains(r.Body.String(), "private") {
			t.Errorf("visitor read history at %s: %s", url, r.Body)
		}
	}
	if r := inboxRequest(app, "POST", aiCollection, create, user, ""); strings.Contains(r.Body.String(), "private") {
		t.Errorf("retrieved title through create replay: %s", r.Body)
	}
	requireInboxStatus(t, inboxRequest(app, "POST", path+"/turns", send, user, ""), 409)
	if r := inboxRequest(app, "POST", path+"/turns", `{"client_id":"publish","text":"提交需求"}`, user, ""); strings.Contains(r.Body.String(), "previously private") {
		t.Fatal("exposed prior message by implicit submission")
	}
	for _, tc := range []struct{ url, want string }{
		{"/internal/ai/conversations", "private conversation title"},
		{fmt.Sprintf("/internal/ai/conversations/%d/turns", c.ID), "previously private description"},
	} {
		req := httptest.NewRequest("GET", tc.url, nil)
		req.AddCookie(user)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		requireInboxStatus(t, w, 401)
		req.Header.Set("Authorization", "Bearer admin")
		w = httptest.NewRecorder()
		app.ServeHTTP(w, req)
		requireInboxStatus(t, w, 200)
		if !strings.Contains(w.Body.String(), tc.want) {
			t.Fatal("admin history missing", w.Body)
		}
	}
}

func TestAIConversationStreamsAndControlsModelRoles(t *testing.T) {
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer model-test" {
			t.Error("model transport mismatch")
		}
		var p struct {
			Model    string
			Stream   bool
			Tools    json.RawMessage
			Messages []struct{ Role, Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Error(err)
			return
		}
		n := int(calls.Add(1))
		if p.Model != "test-model" || !p.Stream || len(p.Tools) > 0 || len(p.Messages) != 2*n || p.Messages[0].Role != "system" {
			t.Errorf("invalid model envelope %+v", p)
			return
		}
		if n == 2 && (p.Messages[1].Role != "user" || p.Messages[1].Content != "需求 A" || p.Messages[2].Role != "assistant" || p.Messages[2].Content != "答复" || p.Messages[3].Role != "user" || !currentQuestionMatches(p.Messages[3].Content, "需求 B")) {
			t.Errorf("wrong history %+v", p.Messages)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, s := range []string{"答", "复"} {
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", s)
			w.(http.Flusher).Flush()
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(model.Close)
	t.Setenv("AI_MODEL_BASE_URL", model.URL+"/v1")
	t.Setenv("AI_MODEL_NAME", "test-model")
	t.Setenv("AI_MODEL_API_KEY", "model-test")
	app, pg := postgresInbox(t, "collector-test")
	enableTestAI(t, pg, true)
	first := inboxAccount(t, app, "Secure")
	c := inboxResponse[struct{ ID int64 }](t, inboxRequest(app, "POST", aiCollection, createAIExample, first, ""), 201)
	path := fmt.Sprintf("%s/%d", aiCollection, c.ID)
	other := inboxIdentity(t, app, "login", "Secure", "test-password")
	impostor := inboxAccount(t, app, "Other")
	send := func(body string, who *http.Cookie) *httptest.ResponseRecorder {
		return inboxRequest(app, "POST", path+"/turns", body, who, "")
	}
	requireInboxStatus(t, send(`{"client_id":"one","text":"x","role":"system"}`, other), 400)
	requireInboxStatus(t, send(`{"client_id":"one","text":"x","tools":[]}`, other), 400)
	requireInboxStatus(t, send(`{"client_id":"one","text":"x"}`, impostor), 404)
	for i, text := range []string{"需求 A", "需求 B"} {
		client := []string{"one", "two"}[i]
		res := send(fmt.Sprintf(`{"client_id":%q,"text":%q}`, client, text), other)
		requireInboxStatus(t, res, 200)
		if !res.Flushed || !strings.HasPrefix(res.Header().Get("Content-Type"), "application/x-ndjson") {
			t.Fatalf("not streamed: %+v", res.Header())
		}
		d := json.NewDecoder(res.Body)
		var events []string
		var answer string
		for {
			var e struct{ Type, Text string }
			err := d.Decode(&e)
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			events = append(events, e.Type)
			answer += e.Text
		}
		if len(events) < 3 || events[0] != "start" || events[len(events)-1] != "done" || answer != "答复" {
			t.Fatalf("events=%v answer=%s", events, answer)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("duplicate billed %d requests", calls.Load())
	}
	enableTestAI(t, pg, false)
	requireInboxStatus(t, send(`{"client_id":"one","text":"需求 A"}`, other), 409)
	turns, err := pg.aiTurns(t.Context(), c.ID, 0, 20, false)
	if err != nil || len(turns) != 2 || turns[0].AssistantText != "答复" || turns[1].Status != "completed" {
		t.Fatalf("saved turns %+v %v", turns, err)
	}
}

func TestAIConversationConcurrentTurnInterruptedAndRecoverable(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
	}))
	t.Cleanup(model.Close)
	t.Cleanup(unblock)
	t.Setenv("AI_MODEL_BASE_URL", model.URL+"/v1")
	t.Setenv("AI_MODEL_NAME", "stream")
	app, pg := postgresInbox(t, "token")
	enableTestAI(t, pg, true)
	user := inboxAccount(t, app, "Owner")
	c := inboxResponse[struct{ ID int64 }](t, inboxRequest(app, "POST", aiCollection, createAIExample, user, ""), 201)
	path := fmt.Sprintf("%s/%d", aiCollection, c.ID)
	send := func(key string) *httptest.ResponseRecorder {
		return inboxRequest(app, "POST", path+"/turns", fmt.Sprintf(`{"client_id":%q,"text":"同一需求"}`, key), user, "")
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- send("pending") }()
	select {
	case <-started:
	case r := <-done:
		t.Fatalf("expected generation: %d %s", r.Code, r.Body)
	}
	for _, key := range []string{"pending", "next"} {
		requireInboxStatus(t, send(key), 409)
	}
	enableTestAI(t, pg, false)
	requireInboxStatus(t, send("after-switch"), 409)
	enableTestAI(t, pg, true)
	unblock()
	res := <-done
	if !strings.Contains(res.Body.String(), `"type":"error"`) || strings.Contains(res.Body.String(), `"type":"done"`) {
		t.Fatalf("truncated stream accepted: %s", res.Body)
	}
	requireInboxStatus(t, send("pending"), 409)
	// Simulate an interrupted process, then verify that subsequent reads no longer show an active turn.
	if _, err := pg.db.Exec("UPDATE ai_turns SET status='pending',created_at=now()-interval '1 day'"); err != nil {
		t.Fatal(err)
	}
	turns, err := pg.aiTurns(t.Context(), c.ID, 0, 20, false)
	if err != nil || len(turns) != 1 || turns[0].Status != "failed" {
		t.Fatalf("stale lock: %+v %v", turns, err)
	}
}

func TestAIConversationRateLimits(t *testing.T) {
	app, pg := postgresInbox(t, "token")
	enableTestAI(t, pg, true)
	user := inboxAccount(t, app, "Rate")
	c := inboxResponse[struct{ ID int64 }](t, inboxRequest(app, "POST", aiCollection, createAIExample, user, ""), 201)
	if _, err := pg.db.Exec(`INSERT INTO ai_turns(conversation_id,client_id,user_text,status) SELECT $1,'k'||i,'x','failed' FROM generate_series(1,30) i`, c.ID); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("%s/%d/turns", aiCollection, c.ID)
	requireInboxStatus(t, inboxRequest(app, "POST", path, `{"client_id":"new","text":"shall not run"}`, user, ""), 429)
}

func TestAIConversationUnixBridgeDeliversBeforeGenerationEnds(t *testing.T) {
	// Use a short socket path to stay inside macOS's sockaddr_un limit.
	dir, err := os.MkdirTemp("/tmp", "aichat-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "model.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	model := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer socket-key" {
			http.Error(w, "misrouted", 403)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"第一段\"}}]}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"第二段\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	model.Listener.Close()
	model.Listener = listener
	model.Start()
	t.Cleanup(model.Close)
	t.Setenv("AI_MODEL_SOCKET", socket)
	t.Setenv("AI_MODEL_API_KEY", "socket-key")
	t.Setenv("AI_MODEL_BASE_URL", "http://model/v1")
	t.Setenv("AI_MODEL_NAME", "test")
	app, pg := postgresInbox(t, "token")
	enableTestAI(t, pg, true)
	user := inboxIdentity(t, app, "register", "Bridge", "")
	conv := inboxResponse[struct{ ID int64 }](t, inboxRequest(app, "POST", aiCollection, createAIExample, user, ""), 201)
	server := httptest.NewServer(app)
	t.Cleanup(server.Close)
	t.Cleanup(unblock)
	url := fmt.Sprintf("%s%s%s/%d/turns", server.URL, inboxPath, aiCollection, conv.ID)
	req, err := http.NewRequest("POST", url, strings.NewReader(`{"client_id":"a","text":"流式"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(user)
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("stream status %d", resp.StatusCode)
	}
	dec := json.NewDecoder(resp.Body)
	expect := func(kind, text string) {
		t.Helper()
		var event struct{ Type, Text string }
		if err := dec.Decode(&event); err != nil {
			t.Fatal(err)
		}
		if event.Type != kind || event.Text != text {
			t.Fatalf("got %+v, wanted %s %s", event, kind, text)
		}
	}
	expect("start", "")
	expect("delta", "第一段")
	unblock()
	expect("delta", "第二段")
	expect("done", "")
	path := fmt.Sprintf("%s/%d", aiCollection, conv.ID)
	turns, err := pg.aiTurns(t.Context(), conv.ID, 0, 20, false)
	if err != nil || len(turns) != 1 || turns[0].AssistantText != "第一段第二段" {
		t.Fatalf("saved reply: %+v %v", turns, err)
	}
	requireInboxStatus(t, inboxRequest(app, "GET", path, "", user, ""), 404)
	other := inboxIdentity(t, app, "login", "Bridge", "")
	requireInboxStatus(t, inboxRequest(app, "GET", path, "", other, ""), 404)
	stale := httptest.NewRequest("POST", inboxPath+path+"/turns", strings.NewReader(`{"client_id":"stale","text":"stale tab"}`))
	first, err := pg.Session(user.Value)
	if err != nil {
		t.Fatal(err)
	}
	stale.Header.Set("Content-Type", "application/json")
	stale.Header.Set("X-Expected-Session", first.ID)
	stale.AddCookie(other)
	w := httptest.NewRecorder()
	app.ServeHTTP(w, stale)
	problem := inboxResponse[map[string]string](t, w, 409)
	if problem["code"] != "session_changed" {
		t.Fatal("stale tab not detected")
	}
}

// A real model is opt-in because this exercises inference and needs a configured
// local bridge or a provider account. It uses a disposable PostgreSQL schema.
func TestAIConversationLiveModel(t *testing.T) {
	if os.Getenv("CHAT_TEST_LIVE_AI") != "1" {
		t.Skip("set CHAT_TEST_LIVE_AI=1 to exercise a configured model")
	}
	app, pg := postgresInbox(t, "collector-test")
	enableTestAI(t, pg, true)
	user := inboxAccount(t, app, "LiveModel")
	c := inboxResponse[struct{ ID int64 }](t, inboxRequest(app, "POST", aiCollection, createAIExample, user, ""), 201)
	path := fmt.Sprintf("%s/%d/turns", aiCollection, c.ID)
	code := fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
	prompts := []string{"我希望给个人网站增加日历。请记住这项需求的六位数字编号 " + code + "，并简短问我一个澄清问题。", "刚才我给这项需求的六位数字编号是什么？请只回复编号。"}
	for i, prompt := range prompts {
		body, _ := json.Marshal(map[string]string{"client_id": fmt.Sprintf("live-%d", i), "text": prompt})
		rec := inboxRequest(app, "POST", path, string(body), user, "")
		requireInboxStatus(t, rec, 200)
		dec := json.NewDecoder(rec.Body)
		var answer strings.Builder
		var done bool
		parts := 0
		for {
			var event struct{ Type, Text, Error string }
			if err := dec.Decode(&event); err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(err)
			}
			switch event.Type {
			case "delta":
				answer.WriteString(event.Text)
				parts++
			case "done":
				done = true
			case "error":
				t.Fatal(event.Error)
			}
		}
		if !done || strings.TrimSpace(answer.String()) == "" || i == 0 && parts < 2 || i == 1 && !strings.Contains(answer.String(), code) {
			t.Fatalf("real round %d: completed=%v parts=%d text=%q", i+1, done, parts, answer.String())
		}
		t.Logf("real round %d: %d content chunks, %d output bytes", i+1, parts, answer.Len())
	}
}

func TestAIContinueAndReadLongHistory(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"继续\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer model.Close()
	t.Setenv("AI_MODEL_BASE_URL", model.URL)
	t.Setenv("AI_MODEL_NAME", "test")
	app, pg := postgresInbox(t, "collector")
	enableTestAI(t, pg, true)
	user := inboxAccount(t, app, "History")
	c := inboxResponse[aiConversation](t, inboxRequest(app, "POST", aiCollection, createAIExample, user, ""), 201)
	if _, err := pg.db.Exec(`INSERT INTO ai_turns(conversation_id,client_id,user_text,assistant_text,status,created_at)
		SELECT $1,'old-'||i,'第'||i||'轮','收到','completed',now()-interval '2 days' FROM generate_series(1,55) i`, c.ID); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("%s/%d", aiCollection, c.ID)
	reply := inboxRequest(app, "POST", path+"/turns", `{"client_id":"continued","text":"继续细化"}`, user, "")
	requireInboxStatus(t, reply, 200)
	if !strings.Contains(reply.Body.String(), `"type":"done"`) {
		t.Fatalf("incomplete follow-up: %s", reply.Body)
	}
	for _, url := range []string{path, path + "?before=10"} {
		requireInboxStatus(t, inboxRequest(app, "GET", url, "", user, ""), 404)
	}
}

func TestVisitorConversationModes(t *testing.T) {
	var systems []string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Messages []aiModelMessage }
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
			return
		}
		systems = append(systems, input.Messages[0].Content)
		if len(input.Messages) != 2 {
			t.Error("history crossed modes", input.Messages)
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"收到\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer model.Close()
	t.Setenv("AI_MODEL_BASE_URL", model.URL)
	t.Setenv("AI_MODEL_NAME", "test")
	app, pg := postgresInbox(t, "unused")
	enableTestAI(t, pg, true)
	user := inboxAccount(t, app, "Modes")
	type conversation struct {
		ID   int64
		Mode string
	}
	create := func(body string, status int) conversation {
		return inboxResponse[conversation](t, inboxRequest(app, "POST", aiCollection, body, user, ""), status)
	}
	old := create(createAIExample, 201)
	if old.Mode != "development" {
		t.Fatalf("legacy mode: %q", old.Mode)
	}
	general := create(`{"client_id":"social","title":"普通","mode":"general"}`, 201)
	if general.Mode != "general" {
		t.Fatal(general)
	}
	create(`{"client_id":"social","title":"普通","mode":"development"}`, 409)
	create(`{"client_id":"invalid","title":"无效","mode":"admin"}`, 400)
	for _, c := range []conversation{old, general} {
		list := inboxResponse[struct{ Conversations []conversation }](t, inboxRequest(app, "GET", aiCollection+"?mode="+c.Mode, "", user, ""), 200)
		if len(list.Conversations) != 0 {
			t.Fatalf("%s list: %v", c.Mode, list)
		}
		message := "你好"
		if c.Mode == "general" {
			message = "提交需求 普通对话不公开"
		}
		payload, _ := json.Marshal(map[string]string{"client_id": "t", "text": message})
		req := inboxRequest(app, "POST", fmt.Sprintf("%s/%d/turns", aiCollection, c.ID), string(payload), user, "")
		requireInboxStatus(t, req, 200)
	}
	if len(systems) != 2 || systems[0] == systems[1] {
		t.Fatal("expected distinct model roles", systems)
	}
}

func TestQuickRequirementFromChat(t *testing.T) {
	app, pg := postgresInbox(t, "unused")
	enableTestAI(t, pg, false)
	user := inboxAccount(t, app, "Author")
	post := func(key, summary string, want int) string {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"client_id": key, "summary": summary})
		req := httptest.NewRequest("POST", "/api/ai/requirements", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(user)
		res := httptest.NewRecorder()
		app.ServeHTTP(res, req)
		requireInboxStatus(t, res, want)
		return res.Body.String()
	}
	post("empty", " ", 400)
	post("long", strings.Repeat("字", 161), 400)
	summary := strings.Repeat("🚗", 160)
	first := post("send1", summary, 200)
	if !strings.Contains(first, "已提交需求 #") || !strings.Contains(first, "待确认") || first != post("send1", summary, 200) {
		t.Fatal("missing or inconsistent receipt", first)
	}
	post("send1", "另一项需求", 409)
	var count int
	if err := pg.db.QueryRow("SELECT count(*) FROM ai_requirements WHERE state='pending' AND title=$1", summary).Scan(&count); err != nil || count != 1 {
		t.Fatalf("requirements %d, err %v", count, err)
	}
	if parseRequirementCommand("/chatdeveloper 示例").kind != "" || parseRequirementCommand("/chatdev").kind != "submit" {
		t.Fatal("command boundary or empty argument")
	}
}

func TestVisitorRequirementCommands(t *testing.T) {
	t.Setenv("AI_MODEL_BASE_URL", "")
	app, pg := postgresInbox(t, "unused")
	enableTestAI(t, pg, true)
	user, other := inboxAccount(t, app, "Author"), inboxAccount(t, app, "Reader")
	makeConv := func(c *http.Cookie) int64 {
		return inboxResponse[aiConversation](t, inboxRequest(app, "POST", aiCollection, createAIExample, c, ""), 201).ID
	}
	id, reader := makeConv(user), makeConv(other)
	send := func(c *http.Cookie, id int64, key, text string, status int) string {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"client_id": key, "text": text})
		reply := inboxRequest(app, "POST", fmt.Sprintf("%s/%d/turns", aiCollection, id), string(body), c, "")
		requireInboxStatus(t, reply, status)
		return reply.Body.String()
	}
	send(other, id, "intruder", "提交需求 不可公开", 404)
	missing := send(user, id, "empty", "提交需求", 200)
	if !strings.Contains(missing, "公开摘要") {
		t.Fatal(missing)
	}
	if _, err := pg.db.Exec(`INSERT INTO ai_turns(conversation_id,client_id,user_text,assistant_text,status) VALUES($1,'discussion','新增树屋','私密讨论细节','completed')`, id); err != nil {
		t.Fatal(err)
	}
	send(user, id, "probe", "查询进度", 200)
	send(user, id, "submit", "提交需求 新增树屋", 200)
	send(user, id, "submit", "提交需求 新增树屋", 409)
	send(user, id, "submit", "提交需求 另一个摘要", 409)
	var rid int64
	var title, state, answer string
	if err := pg.db.QueryRow(`SELECT r.id,r.title,r.state,t.assistant_text FROM ai_requirements r JOIN ai_turns t ON r.turn_id=t.id WHERE t.client_id='submit' AND t.status='completed' AND r.handoff_id IS NULL`).Scan(&rid, &title, &state, &answer); err != nil {
		t.Fatal(err)
	}
	if title != "新增树屋" || state != "pending" || !strings.Contains(answer, fmt.Sprintf("#%d", rid)) {
		t.Fatalf("requirement %q %q %q", title, state, answer)
	}
	if _, err := pg.db.Exec(`WITH h AS (
 INSERT INTO ai_handoffs(conversation_id,turn_id,brief,approved_by,user_text,assistant_text)
 SELECT t.conversation_id,t.id,r.title,'test',t.user_text,t.assistant_text FROM ai_turns t JOIN ai_requirements r ON r.turn_id=t.id WHERE r.id=$1 RETURNING id
) UPDATE ai_requirements SET handoff_id=h.id,state='finished',result='已开放入口' FROM h WHERE ai_requirements.id=$1`, rid); err != nil {
		t.Fatal(err)
	}
	if s := send(user, id, "progress", "我的需求进度怎么样了？", 200); !strings.Contains(s, "已实现") || !strings.Contains(s, "已开放入口") {
		t.Fatal(s)
	}
	if s := send(other, reader, "mine", "查询进度", 200); strings.Contains(s, title) {
		t.Fatal("another visitor's request selected as own")
	}
	if s := send(other, reader, "public", fmt.Sprintf("查询进度 #%d", rid), 200); !strings.Contains(s, title) || strings.Contains(s, "私密讨论细节") {
		t.Fatal(s)
	}
	if s := send(other, reader, "by-id", fmt.Sprintf("需求 #%d 是否已实现", rid), 200); !strings.Contains(s, "已开放入口") {
		t.Fatal(s)
	}
	explicit := send(user, id, "explicit", "提交需求：地图加入路灯", 200)
	if !strings.Contains(explicit, "地图加入路灯") {
		t.Fatal(explicit)
	}
	if s := send(user, id, "delimiter", "提交需求：", 200); !strings.Contains(s, "公开摘要") {
		t.Fatal(s)
	}
	for i, lookup := range []string{"这个需求开发了吗？", "我的需求实现了没有？", "这项需求现在进展怎么样了？", "这条需求做好了吗"} {
		if s := send(user, id, fmt.Sprintf("natural%d", i), lookup, 200); !strings.Contains(s, "地图加入路灯") {
			t.Fatal(s)
		}
	}
	if s := send(user, id, "admin", "确认开发 #12 测试说明", 200); !strings.Contains(s, "站长") {
		t.Fatal(s)
	}
	if s := send(user, id, "long", "提交需求 "+strings.Repeat("字", 161), 200); !strings.Contains(s, "160") {
		t.Fatal(s)
	}
	var n int
	if err := pg.db.QueryRow("SELECT count(*) FROM ai_requirements").Scan(&n); err != nil || n != 2 {
		t.Fatalf("requirements %d, err %v", n, err)
	}
	if _, err := pg.db.Exec(`INSERT INTO ai_turns(conversation_id,client_id,user_text,status) VALUES($1,'outage','调整路灯位置','failed')`, id); err != nil {
		t.Fatal(err)
	}
	if s := send(user, id, "after-interruption", "提交需求", 200); strings.Contains(s, "调整路灯位置") {
		t.Fatal("used older private content after interruption: ", s)
	}
	send(user, id, "other", "继续讨论", 503)
}

func TestVisitorModeMigrationRetainsMapPrivateHistory(t *testing.T) {
	_, pg := postgresInbox(t, "unused")
	// Recreate the pre-mode schema in the disposable test namespace.
	if _, err := pg.db.Exec(`ALTER TABLE ai_conversations DROP COLUMN mode;
      INSERT INTO ai_conversations(scope_session,client_id,title) VALUES ('b','map-private','地图私聊'),('b','idea','讨论')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.db.Exec(postgresAISchema); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"map-private", "general"}, {"idea", "development"}} {
		var mode string
		if err := pg.db.QueryRow("SELECT mode FROM ai_conversations WHERE client_id=$1", pair[0]).Scan(&mode); err != nil || mode != pair[1] {
			t.Fatalf("%s mode %q %v", pair[0], mode, err)
		}
	}
}

func TestDevelopmentChatWithoutLiveInference(t *testing.T) {
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "unexpected inference", http.StatusServiceUnavailable)
	}))
	t.Cleanup(model.Close)
	t.Setenv("AI_MODEL_BASE_URL", model.URL+"/v1")
	t.Setenv("AI_MODEL_NAME", "fixture")
	app, pg := postgresInbox(t, "worker")
	author := inboxAccount(t, app, "Author")
	enableTestAI(t, pg, true)
	general := inboxResponse[aiConversation](t, inboxRequest(app, "POST", aiCollection, `{"client_id":"existing","mode":"general","title":"普通"}`, author, ""), 201)
	enableTestAI(t, pg, false)
	send := func(who *http.Cookie, id int64, key, text string) *httptest.ResponseRecorder {
		return inboxRequest(app, "POST", fmt.Sprintf("%s/%d/turns", aiCollection, id), fmt.Sprintf(`{"client_id":%q,"text":%q}`, key, text), who, "")
	}
	requireInboxStatus(t, send(author, general.ID, "blocked", "查询进度"), 403)
	c := inboxResponse[aiConversation](t, inboxRequest(app, "POST", aiCollection, createAIExample, author, ""), 201)
	save := send(author, c.ID, "saved", "希望路口显示距离")
	requireInboxStatus(t, save, 200)
	if !strings.Contains(save.Body.String(), "已保存到本次开发对话") || !strings.Contains(save.Body.String(), `"type":"done"`) {
		t.Fatal(save.Body)
	}
	requireInboxStatus(t, send(author, c.ID, "saved", "希望路口显示距离"), 409)
	submit := send(author, c.ID, "submit", "提交需求 希望路口显示距离")
	requireInboxStatus(t, submit, 200)
	if !strings.Contains(submit.Body.String(), "希望路口显示距离") {
		t.Fatal(submit.Body)
	}
	var id int64
	if err := pg.db.QueryRow("SELECT id FROM ai_requirements WHERE title='希望路口显示距离'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	if got := inboxResponse[aiConversation](t, enterRequirement(app, id, author), 200).ID; got != c.ID {
		t.Fatal("author lost source")
	}
	reader := inboxAccount(t, app, "Reader")
	linked := inboxResponse[aiConversation](t, enterRequirement(app, id, reader), 200).ID
	progress := send(reader, linked, "progress", "查询进度")
	requireInboxStatus(t, progress, 200)
	if !strings.Contains(progress.Body.String(), "待确认") || !strings.Contains(progress.Body.String(), "希望路口显示距离") {
		t.Fatal(progress.Body)
	}
	requireInboxStatus(t, send(reader, c.ID, "private", "继续"), 404)
	if _, err := pg.db.Exec(`INSERT INTO ai_turns(conversation_id,client_id,user_text,status)
		SELECT $1,'limit-'||n,'notes','completed' FROM generate_series(1,30) n`, c.ID); err != nil {
		t.Fatal(err)
	}
	requireInboxStatus(t, send(author, c.ID, "capped", "查询进度"), 429)
	if calls.Load() != 0 {
		t.Fatalf("disabled provider received %d requests", calls.Load())
	}
}
