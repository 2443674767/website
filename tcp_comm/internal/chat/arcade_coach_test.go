package chat

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArcadeRuleCatalogMatchesEveryGame(t *testing.T) {
	ids := strings.Fields("gomoku connect4 reversi dice 2048 snake memory tidecape crazy8 oldmaid gofish boxes pairs ladders numberbomb nim shutbox")
	for _, dir := range []string{"catalog", "solo-catalog"} {
		files, err := filepath.Glob("../../../frontend/3d/src/games/" + dir + "/*.json")
		if err != nil || len(files) == 0 {
			t.Fatal(err, dir)
		}
		for _, f := range files {
			ids = append(ids, strings.TrimSuffix(filepath.Base(f), ".json"))
		}
	}
	if len(ids) != 45 {
		t.Fatalf("game count %d", len(ids))
	}
	for _, id := range ids {
		s, err := arcadeRule("", id)
		if err != nil || !strings.Contains(s, "## 局面读法") || !strings.Contains(s, "## 玩法和结算") {
			t.Fatal(id, err)
		}
	}
	if _, err := arcadeRule("", "../站点资料"); err == nil {
		t.Fatal("accepted invalid game")
	}
}

func TestArcadeCoachUsesExactlyOneRuleAndPrivateState(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "游戏规则"), 0755)
	os.WriteFile(filepath.Join(dir, "游戏规则", "crazy8.md"), []byte("# 疯狂八点\nCURRENT_ONLY"), 0644)
	os.WriteFile(filepath.Join(dir, "游戏规则", "oldmaid.md"), []byte("# 抽鬼牌\nOTHER_RULE"), 0644)
	var body string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		if r.Header.Get("Authorization") != "Bearer model-key" {
			t.Error("wrong provider credential")
		}
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"可先接同花色。\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n")
	}))
	defer up.Close()
	c := arcadeCoach{token: "control-secret", vault: dir, slots: make(chan struct{}, 1), model: &aiModel{endpoint: up.URL, key: "model-key", model: "test", client: up.Client()}, enabled: func(context.Context) (bool, error) { return true, nil }}
	reqBody := `{"game":"crazy8","question":"这手怎么出？","state":{"side":1,"detail":{"hand":[1,2]}}}`
	call := func(key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/internal/ai/arcade-advice", strings.NewReader(reqBody))
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		return w
	}
	if w := call("wrong"); w.Code != 403 || body != "" {
		t.Fatal(w.Code, body)
	}
	w := call("control-secret")
	var reply struct{ Answer string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.Answer != "可先接同花色。" {
		t.Fatal(w.Code, w.Body)
	}
	if !strings.Contains(body, "CURRENT_ONLY") || strings.Contains(body, "OTHER_RULE") || strings.Contains(body, "control-secret") || strings.Contains(body, "需求书架") || !strings.Contains(body, "hand") {
		t.Fatal("incorrect model context", body)
	}
}
