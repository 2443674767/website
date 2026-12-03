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
	var online atomic.Int32
	online.Store(2)
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token || r.URL.Query().Get("channel_id") != "island" {
			w.WriteHeader(403)
			return
		}
		if r.URL.Query().Get("view") == "snapshot" {
			fmt.Fprintf(w, `{"id":"driver","nickname":"车友","map":{"online":%d,"x":29,"y":-7,"at":10000}}`, online.Load())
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
		expectedOnline := 2
		switch calls.Add(1) {
		case 2:
			expectedOnline = 3
			want = append(want, aiModelMessage{"assistant", "收到"}, aiModelMessage{"user", "继续"})
		case 3:
			expectedOnline = 3
			want = []aiModelMessage{{"system", publicMapAIInstructions}, {"user", "频道提问"}}
		}
		if len(input.Messages) > 0 {
			prompt := input.Messages[0].Content
			for _, fact := range []string{fmt.Sprintf("当前地图频道在线 %d 人", expectedOnline), "车辆坐标 (29.0, -7.0)", "博客书屋(29,-7)"} {
				if !strings.Contains(prompt, fact) {
					t.Errorf("missing %q in %s", fact, prompt)
				}
			}
			want[0].Content += (&mapObservation{Online: expectedOnline, X: 29, Y: -7, At: 10000}).instructions()
		}
		if len(input.Messages) != len(want) {
			t.Errorf("unexpected model context: %v", input.Messages)
			return
		}
		for i := range want {
			if i == 0 && input.Messages[i].Role == "system" && strings.HasPrefix(input.Messages[i].Content, want[i].Content+"\n全站导览") {
				continue
			}
			if i == len(want)-1 && input.Messages[i].Role == "user" && currentQuestionMatches(input.Messages[i].Content, want[i].Content) {
				continue
			}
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
	quick := fmt.Sprintf(`{"intent":"submit_requirement","client_id":"map-command","text":"增加地图标记","owner_key":%q}`, key)
	receipt := pathRequest("POST", path, quick, token, 200)
	if !strings.Contains(receipt["answer"].(string), "待确认") || pathRequest("POST", path, quick, token, 200)["turn_id"] != receipt["turn_id"] {
		t.Fatal("map submission did not replay its pending receipt", receipt)
	}
	body := fmt.Sprintf(`{"text":"你好","client_id":"first","owner_key":%q,"conversation_id":0}`, key)
	pathRequest("POST", path, body, token, 403)
	enableTestAI(t, pg, true)
	pathRequest("POST", path, `{"text":"a","history":[{"question":"external","answer":"context"}]}`, token, 400)
	first := pathRequest("POST", path, body, token, 200)
	retry := pathRequest("POST", path, body, token, 409)
	if retry["answer"] != nil || retry["code"] != "ai_processed" {
		t.Fatal("duplicated retry")
	}
	online.Store(3)
	id := int64(first["conversation_id"].(float64))
	pathRequest("POST", path, fmt.Sprintf(`{"text":"继续","client_id":"second","owner_key":%q,"conversation_id":%d}`, key, id), token, 200)
	list = pathRequest("GET", path, "", token, 200)
	if len(list["turns"].([]any)) != 0 || list["scope"] != "browser" || calls.Load() != 2 {
		t.Fatalf("wrong restored history %v", list)
	}
	var developmentID int64
	if err := pg.db.QueryRow(`INSERT INTO ai_conversations(scope_session,client_id,title,mode)
       SELECT scope_session,'dev','私密开发历史','development' FROM ai_conversations WHERE id=$1 RETURNING id`, id).Scan(&developmentID); err != nil {
		t.Fatal(err)
	}
	if current := pathRequest("GET", path, "", token, 200); int64(current["conversation_id"].(float64)) != 0 {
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
	turns, err := pg.aiTurns(t.Context(), id, 0, 20, false)
	if err != nil || len(turns) != 2 {
		t.Fatalf("public question changed private conversation: %v %v", turns, err)
	}
	client.Jar, _ = cookiejar.New(nil)
	other := pathRequest("GET", path, "", token, 200)
	if key == other["owner_key"] || len(other["turns"].([]any)) != 0 {
		t.Fatal("another browser read history")
	}
	pathRequest("POST", path, body, token, 409)
	pathRequest("POST", path, fmt.Sprintf(`{"text":"继续","client_id":"third","owner_key":%q,"conversation_id":%d}`, other["owner_key"], id), token, 404)
}

func TestMissingMapSnapshot(t *testing.T) {
	var missing *mapObservation
	prompt := missing.instructions()
	if !strings.Contains(prompt, "人数和位置未知") || strings.Contains(prompt, "频道在线 0 人") {
		t.Fatalf("missing snapshot prompt: %s", prompt)
	}
}
