package chat

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const mapAIInstructions = "你是源大侠的小助理，与访客进行普通对话。用对方的语言简明直接地回答，也可帮忙介绍地图上的项目画板、博客书屋、赛车和聊天室。你通过站长部署的本地大模型回复，可以闲聊、回答日常问题或介绍网站。不要承诺提交需求或修改网站，有开发想法时可引导访客切换到开发对话。"

const publicMapAIInstructions = "你是源大侠的小助理，在张源的 3D 驾驶地图频道里公开回答车手的问题。同频道的所有车手都可以看见提问和回答。用提问者的语言简明作答。地图有项目画板、博客书屋、赛车和聊天室。你只能看到本次公开提问，不能读取任何私聊或执行地图操作。"

func (api *aiConversationAPI) authenticateMapPlayer(w http.ResponseWriter, r *http.Request) bool {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		fail(w, 401, "无法验证当前地图玩家")
		return false
	}
	if _, status := api.server.mapVoice.authenticate(r.Context(), token, requestChannel(r)); status != http.StatusOK {
		fail(w, status, "无法验证当前地图玩家")
		return false
	}
	return true
}

// The world service publishes the result. This route has no conversation owner
// and receives neither browser credentials nor history from the world service.
func (api *aiConversationAPI) publicMapAnswer(w http.ResponseWriter, r *http.Request) {
	if !api.authenticateMapPlayer(w, r) {
		return
	}
	var input struct {
		Question string `json:"question"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	question := strings.TrimSpace(input.Question)
	if question == "" || utf8.RuneCountInString(question) > 160 || strings.IndexFunc(question, unicode.IsControl) >= 0 {
		fail(w, 400, "请输入 1–160 个字的频道问题")
		return
	}
	if api.db == nil || api.model == nil {
		api.problem(w, errAIUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), aiModelTimeout)
	defer cancel()
	var enabled bool
	if err := api.db.db.QueryRowContext(ctx, "SELECT enabled FROM ai_settings WHERE id=1").Scan(&enabled); err != nil {
		api.problem(w, err)
		return
	}
	if !enabled {
		api.problem(w, errAIDisabled)
		return
	}
	select {
	case api.slots <- struct{}{}:
		defer func() { <-api.slots }()
	default:
		api.problem(w, errAIRate)
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(aiModelTimeout + 10*time.Second))
	answer, err := api.generateAnswer(ctx, publicMapAIInstructions, nil, question, nil)
	if err != nil {
		fail(w, 502, errAIReplyInterrupted.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"answer": answer})
}

// Older map pages use the private route until they reload.
func (api *aiConversationAPI) mapDialogue(w http.ResponseWriter, r *http.Request) {
	if !api.authenticateMapPlayer(w, r) {
		return
	}
	var user Session
	if cookie, err := r.Cookie(cookieName); err == nil {
		user, err = api.server.store.Session(cookie.Value)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			api.problem(w, err)
			return
		}
	}
	owner, ok := api.aiOwner(w, r, user)
	if !ok {
		return
	}
	key := aiOwnerKey(owner)
	if r.Method == http.MethodGet {
		id, err := api.db.latestAIConversation(r.Context(), owner)
		if err != nil {
			api.problem(w, err)
			return
		}
		turns := []aiTurn{}
		if id != 0 {
			turns, err = api.db.aiTurns(r.Context(), id, 0, 20, false)
			if err != nil {
				api.problem(w, err)
				return
			}
		}
		writeJSON(w, 200, map[string]any{"scope": aiOwnerScope(owner), "owner_key": key, "conversation_id": id, "turns": turns})
		return
	}
	var input struct {
		Text           string `json:"text"`
		ClientID       string `json:"client_id"`
		OwnerKey       string `json:"owner_key"`
		ConversationID int64  `json:"conversation_id"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.OwnerKey != key {
		aiSessionChanged(w)
		return
	}
	msg := strings.TrimSpace(input.Text)
	if !validClientID(input.ClientID) || msg == "" || utf8.RuneCountInString(msg) > 160 || strings.ContainsRune(msg, 0) || input.ConversationID < 0 {
		fail(w, 400, "请输入 1–160 个字的问题并提供有效请求编号")
		return
	}
	id := input.ConversationID
	if id == 0 {
		conversation, _, err := api.db.createAIConversation(r.Context(), owner, "map-private", "地图私聊", "general")
		if err != nil {
			api.problem(w, err)
			return
		}
		id = conversation.ID
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(aiModelTimeout + 10*time.Second))
	var answer strings.Builder
	var turnID int64
	err := api.runTurn(r.Context(), owner, id, input.ClientID, msg, "general", func(event aiStreamEvent) error {
		if event.Type == "delta" {
			answer.WriteString(event.Text)
		}
		if event.Type == "done" {
			turnID = event.TurnID
		}
		return nil
	})
	if errors.Is(err, errAIReplyInterrupted) {
		writeJSON(w, 502, map[string]string{"code": "ai_failed", "error": err.Error()})
		return
	}
	if err != nil {
		api.problem(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"answer": answer.String(), "turn_id": turnID, "conversation_id": id})
}
