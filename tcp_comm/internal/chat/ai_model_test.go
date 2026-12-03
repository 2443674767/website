package chat

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAIContextForFirstSiteQuestion(t *testing.T) {
	current := "赛车发车区管理山地越野游戏，之前的不再需要的"
	msgs := dialogueMessages(aiInstructions, nil, current)
	if len(msgs) != 2 || msgs[0].Role != "system" || msgs[1] != (aiModelMessage{"user", current}) {
		t.Fatalf("unexpected first turn: %v", msgs)
	}
	for _, place := range []string{"赛车发车区", "青湾环线", "山地越野", "云脊越野赛"} {
		if !strings.Contains(msgs[0].Content, place) {
			t.Errorf("missing site context for %s", place)
		}
	}
}

func TestAIContextKeepsOlderRequirementsWhenTheyFit(t *testing.T) {
	var history []aiTurn
	for i := 0; i < 12; i++ {
		history = append(history, aiTurn{Status: "completed", UserText: fmt.Sprintf("需求 %d", i), AssistantText: "收到"})
	}
	history = append(history, aiTurn{Status: "failed", UserText: "失败的轮次"}, aiTurn{Status: "pending", UserText: "当前追问"})
	msgs := dialogueMessages(aiInstructions, history, "当前追问")
	if len(msgs) != 26 {
		t.Fatalf("expected 12 completed pairs and the current question, got %d messages", len(msgs))
	}
	for i := 0; i < 12; i++ {
		if msgs[1+2*i] != (aiModelMessage{"user", fmt.Sprintf("需求 %d", i)}) || msgs[2+2*i] != (aiModelMessage{"assistant", "收到"}) {
			t.Fatalf("incorrect pair at %d", i)
		}
	}
	if msgs[25] != (aiModelMessage{"user", "当前追问"}) {
		t.Fatal("missing latest question")
	}
}

func TestAIContextDropsOldestWholePairAtCapacity(t *testing.T) {
	msgs := dialogueMessages(aiInstructions, []aiTurn{
		{Status: "completed", UserText: "较早", AssistantText: strings.Repeat("大", 6000)},
		{Status: "completed", UserText: "保留入口", AssistantText: "保留哪个入口？"},
	}, "地图上的")
	if len(msgs) != 4 || msgs[1].Content != "保留入口" || msgs[2].Content != "保留哪个入口？" || msgs[3].Content != "地图上的" {
		t.Fatal("over-budget history displaced the recent exchange")
	}
}

func TestDeepSeekKeySwitchesModel(t *testing.T) {
	t.Setenv("AI_MODEL_BASE_URL", "http://local-model/v1")
	t.Setenv("AI_MODEL_NAME", "local")
	t.Setenv("AI_MODEL_API_KEY", "local-test-key")
	for _, tc := range []struct {
		name, key, endpoint, model, token string
	}{
		{"cloud", "cloud-test-key", "https://api.deepseek.com/chat/completions", "deepseek-flash", "cloud-test-key"},
		{"local", "", "http://local-model/v1/chat/completions", "local", "local-test-key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DEEPSEEK_API_KEY", tc.key)
			t.Setenv("AI_MODEL_SOCKET", "")
			if tc.name == "cloud" {
				t.Setenv("AI_MODEL_SOCKET", "/unused/local-model.sock")
			}
			m := newAIModel()
			if m == nil || m.endpoint != tc.endpoint {
				t.Fatal("wrong model endpoint")
			}
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Model    string
					Stream   bool
					Thinking map[string]string
				}
				if r.Header.Get("Authorization") != "Bearer "+tc.token || json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != tc.model || !req.Stream {
					t.Error("wrong authentication, model or streaming mode")
				}
				if tc.key != "" && req.Thinking["type"] != "disabled" || tc.key == "" && req.Thinking != nil {
					t.Error("wrong thinking mode")
				}
				fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`)
				fmt.Fprintln(w, "data: [DONE]")
			}))
			defer upstream.Close()
			m.endpoint = upstream.URL
			var answer strings.Builder
			err := m.stream(t.Context(), []aiModelMessage{{"user", "hello"}}, func(s string) error {
				answer.WriteString(s)
				return nil
			})
			if err != nil || answer.String() != "ok" {
				t.Fatalf("stream failed: %v", err)
			}
		})
	}
}
