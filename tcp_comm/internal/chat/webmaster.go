package chat

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type webmasterMessage struct {
	ID        int64     `json:"id"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

type claimedWebmasterMessage struct {
	webmasterMessage
	Username string `json:"username"`
}

type webmasterOwner struct {
	account string
	// Empty for password-protected accounts, otherwise the submitting session's ID.
	session string
}

type webmasterInbox struct {
	server *Server
	db     *postgresStore
	token  string
}

func (s *Server) registerWebmasterInbox() {
	pg, _ := s.store.metadata.(*postgresStore)
	api := &webmasterInbox{server: s, db: pg, token: os.Getenv("WEBMASTER_INBOX_TOKEN")}
	s.mux.HandleFunc("GET /api/webmaster/messages", api.registered(api.history))
	s.mux.HandleFunc("POST /api/webmaster/messages", api.registered(api.submit))
	s.mux.HandleFunc("POST /api/webmaster/claim", api.worker(api.claim))
	s.mux.HandleFunc("POST /api/webmaster/ack", api.worker(api.ack))
}

func (api *webmasterInbox) registered(next func(http.ResponseWriter, *http.Request, webmasterOwner)) http.HandlerFunc {
	return api.server.auth(func(w http.ResponseWriter, r *http.Request, u Session) {
		if expected := r.Header.Values("X-Expected-Session"); len(expected) != 0 && (len(expected) != 1 || expected[0] != u.ID) {
			writeJSON(w, http.StatusConflict, map[string]string{"code": "session_changed", "error": "登录会话已切换，请刷新页面后重试"})
			return
		}
		if u.AccountID == "" {
			fail(w, 403, "请注册或登录账号后给站长留言")
			return
		}
		if api.db == nil {
			fail(w, 503, "留言存储暂不可用")
			return
		}
		protected, err := api.db.accountHasPassword(r.Context(), u.AccountID)
		if err != nil {
			api.server.internalError(w, err)
			return
		}
		owner := webmasterOwner{account: u.AccountID}
		if !protected {
			owner.session = u.ID
		}
		next(w, r, owner)
	})
}

func (api *webmasterInbox) worker(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if api.token == "" {
			fail(w, 503, "收件服务暂不可用")
			return
		}
		auth, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(auth), []byte(api.token)) != 1 {
			fail(w, 401, "收件凭证无效")
			return
		}
		if api.db == nil {
			fail(w, 503, "留言存储暂不可用")
			return
		}
		next(w, r)
	}
}

func (api *webmasterInbox) submit(w http.ResponseWriter, r *http.Request, owner webmasterOwner) {
	var input struct {
		ClientID string `json:"client_id"`
		Text     string `json:"text"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	body := strings.TrimSpace(input.Text)
	if !validClientID(input.ClientID) || body == "" || utf8.RuneCountInString(body) > 4000 {
		fail(w, 400, "留言需为 1–4000 个字符，并带有效消息 ID")
		return
	}
	saved, created, err := api.db.submitWebmasterMessage(r.Context(), owner, input.ClientID, body)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	if saved.Text != body {
		fail(w, 409, "此消息 ID 已用于其他留言")
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, saved)
}

func (api *webmasterInbox) history(w http.ResponseWriter, r *http.Request, owner webmasterOwner) {
	var before int64
	if raw := r.URL.Query().Get("before"); raw != "" {
		var err error
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before <= 0 {
			fail(w, 400, "留言游标无效")
			return
		}
	}
	list, err := api.db.webmasterHistory(r.Context(), owner, before)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	scope := "account"
	if owner.session != "" {
		scope = "session"
	}
	writeJSON(w, 200, map[string]any{"messages": list, "history_scope": scope})
}

const maxInboxBatch = 50

func (api *webmasterInbox) claim(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Limit int `json:"limit"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Limit < 1 || input.Limit > maxInboxBatch {
		fail(w, 400, "每次可领取 1–50 条留言")
		return
	}
	token := randomID()
	list, err := api.db.claimWebmasterMessages(r.Context(), token, input.Limit)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	if len(list) == 0 {
		token = ""
	}
	writeJSON(w, 200, map[string]any{"messages": list, "lease_token": token})
}

type inboxAck struct {
	LeaseToken string  `json:"lease_token"`
	IDs        []int64 `json:"ids"`
}

func decodeInboxAck(w http.ResponseWriter, r *http.Request) (inboxAck, bool) {
	var input inboxAck
	if !decodeJSON(w, r, &input) {
		return input, false
	}
	if len(input.LeaseToken) != 48 || !validClientID(input.LeaseToken) || len(input.IDs) < 1 || len(input.IDs) > maxInboxBatch {
		fail(w, 400, "请提供有效的租约和 1–50 个留言编号")
		return input, false
	}
	seen := make(map[int64]bool, len(input.IDs))
	for _, id := range input.IDs {
		if id <= 0 || seen[id] {
			fail(w, 400, "留言编号无效或重复")
			return input, false
		}
		seen[id] = true
	}
	return input, true
}

func (api *webmasterInbox) ack(w http.ResponseWriter, r *http.Request) {
	input, ok := decodeInboxAck(w, r)
	if !ok {
		return
	}
	err := api.db.ackWebmasterMessages(r.Context(), input.LeaseToken, input.IDs)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 409, "留言租约已失效或不匹配")
		return
	}
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	writeJSON(w, 200, map[string]int{"acknowledged": len(input.IDs)})
}
