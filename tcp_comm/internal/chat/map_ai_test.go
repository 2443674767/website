package chat

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestMapAssistantIdentitySwitchAndContext(t *testing.T) {
	token := strings.Repeat("a", 64)
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token || r.URL.Query().Get("channel_id") != "island" {
			w.WriteHeader(403)
			return
		}
		fmt.Fprint(w, `{"id":"driver","nickname":"车友"}`)
	}))
	defer auth.Close()
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Messages []aiModelMessage }
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
			return
		}
		want := []aiModelMessage{{"system", mapAIInstructions}, {"user", "你好"}}
		switch calls.Add(1) {
		case 2:
			want = append(want, aiModelMessage{"assistant", "收到"}, aiModelMessage{"user", "继续"})
		case 3:
			want = []aiModelMessage{{"system", publicMapAIInstructions}, {"user", "频道提问"}}
		}
		if len(input.Messages) != len(want) {
			t.Errorf("unexpected model context: %v", input.Messages)
			return
		}
		for i := range want {
			if input.Messages[i] != want[i] {
				t.Errorf("message %d: %v", i, input.Messages[i])
			}
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"收到\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer model.Close()
	t.Setenv("MAP_IDENTITY_URL", auth.URL)
	t.Setenv("AI_MODEL_BASE_URL", model.URL)
	t.Setenv("AI_MODEL_NAME", "test-local")
	app, pg := postgresInbox(t, "unused")
	ts := httptest.NewServer(app)
	defer ts.Close()
	path := "/api/map/ai?channel_id=island"
	client := *ts.Client()
	client.Jar, _ = cookiejar.New(nil)
	pathRequest := func(method, path, body, bearer string, status int) map[string]any {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+bearer)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		if err = json.NewDecoder(res.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != status {
			t.Fatalf("%s %s: %d %v, want %d", method, path, res.StatusCode, out, status)
		}
		return out
	}
	pathRequest("GET", path, "", "", 401)
	pathRequest("GET", "/api/map/ai", "", token, 403)
	list := pathRequest("GET", path, "", token, 200)
	key := list["owner_key"].(string)
	body := fmt.Sprintf(`{"text":"你好","client_id":"first","owner_key":%q,"conversation_id":0}`, key)
	pathRequest("POST", path, body, token, 403)
	enableTestAI(t, pg, true)
	pathRequest("POST", path, `{"text":"a","history":[{"question":"external","answer":"context"}]}`, token, 400)
	first := pathRequest("POST", path, body, token, 200)
	retry := pathRequest("POST", path, body, token, 200)
	if retry["turn_id"] != first["turn_id"] {
		t.Fatal("duplicated retry")
	}
	id := int64(first["conversation_id"].(float64))
	pathRequest("POST", path, fmt.Sprintf(`{"text":"继续","client_id":"second","owner_key":%q,"conversation_id":%d}`, key, id), token, 200)
	list = pathRequest("GET", path, "", token, 200)
	if len(list["turns"].([]any)) != 2 || list["scope"] != "browser" || calls.Load() != 2 {
		t.Fatalf("wrong restored history %v", list)
	}
	var developmentID int64
	if err := pg.db.QueryRow(`INSERT INTO ai_conversations(scope_session,client_id,title,mode)
       SELECT scope_session,'dev','私密开发历史','development' FROM ai_conversations WHERE id=$1 RETURNING id`, id).Scan(&developmentID); err != nil {
		t.Fatal(err)
	}
	if current := pathRequest("GET", path, "", token, 200); int64(current["conversation_id"].(float64)) != id {
		t.Fatalf("map opened development history: %v", current)
	}
	pathRequest("POST", path, fmt.Sprintf(`{"text":"提交需求 私密内容","client_id":"reject-dev","owner_key":%q,"conversation_id":%d}`, key, developmentID), token, 404)
	public := "/api/map/assistant-answer?channel_id=island"
	pathRequest("POST", public, `{"question":"频道提问","conversation_id":1}`, token, 400)
	pathRequest("POST", public, `{"question":"频道提问"}`, "", 401)
	pathRequest("POST", "/api/map/assistant-answer", `{"question":"频道提问"}`, token, 403)
	result := pathRequest("POST", public, `{"question":"频道提问"}`, token, 200)
	if result["answer"] != "收到" || calls.Load() != 3 {
		t.Fatal("public model response missing")
	}
	enableTestAI(t, pg, false)
	pathRequest("POST", public, `{"question":"频道提问"}`, token, 403)
	enableTestAI(t, pg, true)
	if turns := pathRequest("GET", path, "", token, 200)["turns"].([]any); len(turns) != 2 {
		t.Fatal("public question changed private memory")
	}
	client.Jar, _ = cookiejar.New(nil)
	other := pathRequest("GET", path, "", token, 200)
	if key == other["owner_key"] || len(other["turns"].([]any)) != 0 {
		t.Fatal("another browser read history")
	}
	pathRequest("POST", path, body, token, 409)
	pathRequest("POST", path, fmt.Sprintf(`{"text":"继续","client_id":"third","owner_key":%q,"conversation_id":%d}`, other["owner_key"], id), token, 404)
}
