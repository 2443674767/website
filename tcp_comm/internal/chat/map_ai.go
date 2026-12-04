package chat

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const mapAIInstructions = "你是源大侠的小助理，与访客进行普通对话。用对方的语言简明直接地回答，也可帮忙介绍地图上的项目画板、博客书屋、赛车和聊天室。你可以闲聊、回答日常问题或介绍网站。不要承诺提交需求或修改网站，有开发想法时可引导访客切换到开发对话。"

const publicMapAIInstructions = "你是源大侠的小助理，在张源的 3D 驾驶地图频道里公开回答车手的问题。同频道的所有车手都可以看见提问和回答。用提问者的语言简明作答。地图有项目画板、博客书屋、赛车和聊天室。你可以读取当前地图快照，不能读取任何私聊或执行地图操作。"

type mapObservation struct {
	Online int     `json:"online"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	At     int64   `json:"at"`
}

// Landmark positions use the driving map's X/Y plane (MapLayout.js).
func (m *mapObservation) instructions() string {
	const layout = "\n驾驶地图地标坐标（X向东、Y向北）：起点广场(0,0)、需求书架(-4.2,8.6)、博客书屋(29,-7)、中央广场(0,-30)、聊天室(6.4,-34.8)、山地越野入口(-9,-24)、项目画板(30,-30)、保龄球场(-38,-34)、长城联系展区(1.2,-55)。"
	const limits = "只按本轮快照回答实时问题，历史对话中的数值可能已过期。小地图会显示同频道其他车辆的位置标记；给小助理的快照仅提供提问者的坐标。被问到其他人的活动时，简答“我看不到其他玩家正在做什么”。各地标人数和天气也未知。"
	if m == nil || m.At <= 0 || m.Online < 1 {
		return layout + "当前没有可用的实时快照，人数和位置未知。" + limits
	}
	return layout + fmt.Sprintf("\n提问时的服务器快照（%s）：当前地图频道在线 %d 人，包含提问者。提问者车辆坐标 (%.1f, %.1f)。", time.UnixMilli(m.At).UTC().Format(time.RFC3339), m.Online, m.X, m.Y) + limits
}

func (api *aiConversationAPI) authenticateMapPlayer(w http.ResponseWriter, r *http.Request) (*mapObservation, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		fail(w, 401, "无法验证当前地图玩家")
		return nil, false
	}
	identity, status := api.server.mapVoice.playerIdentity(r.Context(), token, mapVoiceScope{channel: requestChannel(r)}, r.Method == http.MethodPost)
	if status != http.StatusOK {
		fail(w, status, "无法验证当前地图玩家")
		return nil, false
	}
	return identity.Map, true
}

// The world service publishes the result. This route has no conversation owner
// and receives neither browser credentials nor history from the world service.
func (api *aiConversationAPI) publicMapAnswer(w http.ResponseWriter, r *http.Request) {
	observation, ok := api.authenticateMapPlayer(w, r)
	if !ok {
		return
	}
	var input struct {
		Question string                              `json:"question"`
		History  []struct{ Question, Answer string } `json:"history"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	question := strings.TrimSpace(input.Question)
	if question == "" || utf8.RuneCountInString(question) > 160 || strings.IndexFunc(question, unicode.IsControl) >= 0 {
		fail(w, 400, "请输入 1–160 个字的频道问题")
		return
	}
	var history []aiTurn
	if len(input.History) > 0 {
		token := os.Getenv("AI_CONTROL_TOKEN")
		if token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-AI-Control-Token")), []byte(token)) != 1 {
			fail(w, 403, "频道历史来源无效")
			return
		}
		if len(input.History) > 6 {
			fail(w, 400, "频道上下文过长")
			return
		}
		terms := memoryTerms(question)
		for _, pair := range input.History {
			if utf8.RuneCountInString(pair.Question) > 160 || utf8.RuneCountInString(pair.Answer) > 900 {
				fail(w, 400, "频道上下文过长")
				return
			}
			history = append(history, aiTurn{UserText: pair.Question, AssistantText: memoryPassage(pair.Answer, terms, 200), Status: "completed"})
		}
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
	answer, err := api.generateAnswer(ctx, publicMapAIInstructions+observation.instructions(), history, nil, question, nil)
	if err != nil {
		fail(w, 502, errAIReplyInterrupted.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"answer": answer})
}

// Older map pages use the private route until they reload.
func (api *aiConversationAPI) mapDialogue(w http.ResponseWriter, r *http.Request) {
	observation, ok := api.authenticateMapPlayer(w, r)
	if !ok {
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
		writeJSON(w, 200, map[string]any{"scope": aiOwnerScope(owner), "owner_key": key, "conversation_id": 0, "turns": []aiTurn{}})
		return
	}
	var input struct {
		Intent         string `json:"intent"`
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
	if input.Intent == "submit_requirement" {
		api.submitQuickRequirement(w, r, owner, input.ClientID, input.Text)
		return
	}
	msg := strings.TrimSpace(input.Text)
	if !validClientID(input.ClientID) || msg == "" || utf8.RuneCountInString(msg) > 160 || strings.ContainsRune(msg, 0) || input.ConversationID < 0 {
		fail(w, 400, "请输入 1–160 个字的问题并提供有效请求编号")
		return
	}
	id := input.ConversationID
	if id == 0 {
		conversation, _, err := api.db.createAIConversation(r.Context(), owner, "map:"+input.ClientID, "地图私聊", "general")
		if err != nil {
			api.problem(w, err)
			return
		}
		id = conversation.ID
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(aiModelTimeout + 10*time.Second))
	var answer strings.Builder
	var turnID int64
	err := api.runTurn(r.Context(), owner, id, input.ClientID, msg, "general", observation, func(event aiStreamEvent) error {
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
