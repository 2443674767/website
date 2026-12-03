package chat

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type aiConversationAPI struct {
	*webmasterInbox
	model *aiModel
	slots chan struct{}
}

func (s *Server) registerAIConversations() {
	pg, _ := s.store.metadata.(*postgresStore)
	api := &aiConversationAPI{webmasterInbox: &webmasterInbox{server: s, db: pg}, model: newAIModel(), slots: make(chan struct{}, 4)}
	const base = "/api/webmaster/ai/conversations"
	s.mux.HandleFunc("GET "+base, api.aiSession(api.list))
	s.mux.HandleFunc("POST "+base, api.aiSession(api.create))
	s.mux.HandleFunc("GET "+base+"/{id}", api.aiSession(api.history))
	s.mux.HandleFunc("POST "+base+"/{id}/turns", api.aiSession(api.turn))
	s.mux.HandleFunc("POST /api/ai/requirements/{id}/conversation", api.aiSession(api.requirementConversation))
	s.mux.HandleFunc("GET /api/map/ai", api.mapDialogue)
	s.mux.HandleFunc("POST /api/map/ai", api.mapDialogue)
	s.mux.HandleFunc("POST /api/map/assistant-answer", api.publicMapAnswer)
	s.registerAIControl()
}

func (api *aiConversationAPI) problem(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errAIDisabled):
		writeJSON(w, 403, map[string]string{"code": "ai_disabled", "error": err.Error()})
	case errors.Is(err, sql.ErrNoRows):
		fail(w, 404, "找不到此对话")
	case errors.Is(err, errAIPending):
		writeJSON(w, 409, map[string]string{"code": "ai_pending", "error": err.Error()})
	case errors.Is(err, errAIFailed):
		writeJSON(w, 409, map[string]string{"code": "ai_failed", "error": err.Error()})
	case errors.Is(err, errAIConflict):
		fail(w, 409, err.Error())
	case errors.Is(err, errAIRate):
		fail(w, 429, err.Error())
	case errors.Is(err, errAIUnavailable):
		fail(w, 503, err.Error())
	default:
		api.server.internalError(w, err)
	}
}

func (api *aiConversationAPI) list(w http.ResponseWriter, r *http.Request, owner webmasterOwner) {
	before, valid := aiBefore(w, r)
	if !valid {
		return
	}
	var enabled bool
	if err := api.db.db.QueryRowContext(r.Context(), "SELECT enabled FROM ai_settings WHERE id=1").Scan(&enabled); err != nil {
		api.problem(w, err)
		return
	}
	mode, valid := visitorAIMode(w, r.URL.Query().Get("mode"))
	if !valid {
		return
	}
	list, err := api.db.listAIConversations(r.Context(), owner, before, mode)
	if err != nil {
		api.problem(w, err)
		return
	}
	scope := aiOwnerScope(owner)
	writeJSON(w, 200, map[string]any{"enabled": enabled, "conversations": list, "history_scope": scope})
}

func visitorAIMode(w http.ResponseWriter, mode string) (string, bool) {
	switch mode {
	case "", "development":
		return "development", true
	case "general":
		return mode, true
	default:
		fail(w, 400, "对话模式无效")
		return "", false
	}
}

func (api *aiConversationAPI) create(w http.ResponseWriter, r *http.Request, owner webmasterOwner) {
	var input struct {
		ClientID string `json:"client_id"`
		Title    string `json:"title"`
		Mode     string `json:"mode"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	title := strings.TrimSpace(input.Title)
	if !validClientID(input.ClientID) || title == "" || utf8.RuneCountInString(title) > 100 || strings.ContainsRune(title, 0) {
		fail(w, 400, "请提供有效编号及 1–100 个字符的标题")
		return
	}
	mode, valid := visitorAIMode(w, input.Mode)
	if !valid {
		return
	}
	c, created, err := api.db.createAIConversation(r.Context(), owner, input.ClientID, title, mode)
	if err != nil {
		api.problem(w, err)
		return
	}
	status := 200
	if created {
		status = 201
	}
	writeJSON(w, status, c)
}

func aiPathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, 404, "找不到此对话")
		return 0, false
	}
	return id, true
}
func (api *aiConversationAPI) history(w http.ResponseWriter, r *http.Request, owner webmasterOwner) {
	id, ok := aiPathID(w, r)
	if !ok {
		return
	}
	c, err := readAIConversation(api.db.db.QueryRowContext(r.Context(), `SELECT `+aiConversationFields+` FROM ai_conversations WHERE id=$1 AND account_id IS NOT DISTINCT FROM NULLIF($2,'') AND scope_session=$3`, id, owner.account, owner.session))
	if err != nil {
		api.problem(w, err)
		return
	}
	before, valid := aiBefore(w, r)
	if !valid {
		return
	}
	const pageSize = 50
	turns, err := api.db.aiTurns(r.Context(), id, before, pageSize+1, false)
	if err != nil {
		api.problem(w, err)
		return
	}
	var next int64
	if len(turns) > pageSize {
		turns = turns[1:]
		next = turns[0].ID
	}
	writeJSON(w, 200, map[string]any{"conversation": c, "turns": turns, "next": next})
}

type aiStreamEvent struct {
	Type   string `json:"type"`
	TurnID int64  `json:"turn_id,omitempty"`
	Text   string `json:"text,omitempty"`
	Error  string `json:"error,omitempty"`
}

func (api *aiConversationAPI) turn(w http.ResponseWriter, r *http.Request, owner webmasterOwner) {
	id, ok := aiPathID(w, r)
	if !ok {
		return
	}
	var input struct {
		ClientID string `json:"client_id"`
		Text     string `json:"text"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	msg := strings.TrimSpace(input.Text)
	if !validClientID(input.ClientID) || msg == "" || utf8.RuneCountInString(msg) > 4000 || strings.ContainsRune(msg, 0) {
		fail(w, 400, "需求须为 1–4000 个字符，并提供有效请求编号")
		return
	}
	if len(msg)+len(aiInstructions) > aiContextBytes {
		fail(w, 400, "需求超过模型单轮容量，请分两次发送")
		return
	}
	ctrl := http.NewResponseController(w)
	_ = ctrl.SetWriteDeadline(time.Now().Add(aiModelTimeout + 10*time.Second))
	started := false
	enc := json.NewEncoder(w)
	emit := func(event aiStreamEvent) error {
		if !started {
			started = true
			w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
			w.Header().Set("X-Accel-Buffering", "no")
		}
		if err := enc.Encode(event); err != nil {
			return err
		}
		return ctrl.Flush()
	}
	err := api.runTurn(r.Context(), owner, id, input.ClientID, msg, "", emit)
	if err != nil {
		if !started {
			api.problem(w, err)
			return
		}
		_ = emit(aiStreamEvent{Type: "error", Error: "AI 回复中断，请重试"})
	}
}
