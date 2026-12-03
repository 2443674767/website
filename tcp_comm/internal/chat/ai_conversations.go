package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type aiConversationAPI struct {
	*webmasterInbox
	sources []*publicSource
	model   *aiModel
	slots   chan struct{}
}

func (s *Server) registerAIConversations() {
	pg, _ := s.store.metadata.(*postgresStore)
	api := &aiConversationAPI{webmasterInbox: &webmasterInbox{server: s, db: pg}, sources: publicSources(os.Getenv("AI_SITE_CONTENT_URL"), "http://127.0.0.1:18084/api/requirements?limit=50"), model: newAIModel(), slots: make(chan struct{}, 4)}
	const base = "/api/webmaster/ai/conversations"
	s.mux.HandleFunc("GET "+base, api.aiSession(api.status))
	s.mux.HandleFunc("POST "+base, api.aiSession(api.create))
	s.mux.HandleFunc("GET "+base+"/{id}", http.NotFound)
	s.mux.HandleFunc("POST "+base+"/{id}/turns", api.aiSession(api.turn))
	s.mux.HandleFunc("POST /api/ai/requirements", api.aiSession(api.quickRequirement))
	s.mux.HandleFunc("POST /api/ai/requirements/{id}/conversation", api.aiSession(api.requirementConversation))
	s.mux.HandleFunc("GET /api/map/ai", api.mapDialogue)
	s.mux.HandleFunc("POST /api/map/ai", api.mapDialogue)
	s.mux.HandleFunc("POST /api/map/assistant-answer", api.publicMapAnswer)
	s.mux.Handle("POST /internal/ai/arcade-advice", arcadeCoach{
		token: os.Getenv("AI_CONTROL_TOKEN"), vault: os.Getenv("AI_SITE_VAULT"), model: api.model, slots: api.slots,
		enabled: func(ctx context.Context) (bool, error) {
			if pg == nil {
				return false, errAIUnavailable
			}
			var enabled bool
			err := pg.db.QueryRowContext(ctx, "SELECT enabled FROM ai_settings WHERE id=1").Scan(&enabled)
			return enabled, err
		},
	})
	s.registerAIControl()
}

func (api *aiConversationAPI) quickRequirement(w http.ResponseWriter, r *http.Request, owner webmasterOwner) {
	var input struct {
		ClientID string `json:"client_id"`
		Summary  string `json:"summary"`
	}
	if decodeJSON(w, r, &input) {
		api.submitQuickRequirement(w, r, owner, input.ClientID, input.Summary)
	}
}

func (api *aiConversationAPI) submitQuickRequirement(w http.ResponseWriter, r *http.Request, owner webmasterOwner, clientID, summary string) {
	summary = strings.TrimSpace(summary)
	if !validClientID(clientID) || summary == "" || utf8.RuneCountInString(summary) > 160 || strings.ContainsRune(summary, 0) {
		fail(w, 400, "用法：/chatdev 需求描述（1–160 个字，将公开展示在需求书架）")
		return
	}
	// Each shelf entry opens its own discussion. The prefix reserves its retry key.
	title := []rune(summary)
	c, _, err := api.db.createAIConversation(r.Context(), owner, "chatdev:"+clientID, string(title[:min(len(title), 48)]), "development")
	if err != nil {
		api.problem(w, err)
		return
	}
	turn, err := api.db.beginAITurn(r.Context(), owner, c.ID, clientID, "/chatdev "+summary, "development", false, false)
	if errors.Is(err, errAIProcessed) {
		// A quick submission can repeat its public receipt without reading a stored reply.
		var id int64
		err = api.db.db.QueryRowContext(r.Context(), "SELECT id FROM ai_requirements WHERE turn_id=$1", turn.ID).Scan(&id)
		if err == nil {
			turn.AssistantText = submissionReceipt(id, summary)
		}
	}
	if err != nil {
		api.problem(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"answer": turn.AssistantText, "turn_id": turn.ID, "conversation_id": c.ID})
}

func (api *aiConversationAPI) problem(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errAIDisabled):
		writeJSON(w, 403, map[string]string{"code": "ai_disabled", "error": err.Error()})
	case errors.Is(err, sql.ErrNoRows):
		fail(w, 404, "找不到此对话")
	case errors.Is(err, errAIPending):
		writeJSON(w, 409, map[string]string{"code": "ai_pending", "error": err.Error()})
	case errors.Is(err, errAIProcessed):
		writeJSON(w, 409, map[string]string{"code": "ai_processed", "error": err.Error()})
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

// Older clients bootstrap their guest cookie and enabled state at this URL.
func (api *aiConversationAPI) status(w http.ResponseWriter, r *http.Request, _ webmasterOwner) {
	var enabled bool
	if err := api.db.db.QueryRowContext(r.Context(), "SELECT enabled FROM ai_settings WHERE id=1").Scan(&enabled); err != nil {
		api.problem(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"enabled": enabled, "conversations": []aiConversation{}})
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
	writeJSON(w, status, map[string]any{"id": c.ID, "mode": c.Mode})
}

func aiPathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, 404, "找不到此对话")
		return 0, false
	}
	return id, true
}

type aiStreamEvent struct {
	Type      string `json:"type"`
	TurnID    int64  `json:"turn_id,omitempty"`
	Text      string `json:"text,omitempty"`
	Error     string `json:"error,omitempty"`
	CanSubmit bool   `json:"can_submit,omitempty"`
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
		if event.Type == "start" {
			event.CanSubmit = isRequirementDescription(msg)
		}
		if err := enc.Encode(event); err != nil {
			return err
		}
		return ctrl.Flush()
	}
	err := api.runTurn(r.Context(), owner, id, input.ClientID, msg, "", nil, emit)
	if err != nil {
		if !started {
			api.problem(w, err)
			return
		}
		_ = emit(aiStreamEvent{Type: "error", Error: "AI 回复中断，请重试"})
	}
}
