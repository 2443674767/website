package chat

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"
)

const aiControlSchema = `
CREATE TABLE IF NOT EXISTS ai_handoffs (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 conversation_id bigint NOT NULL REFERENCES ai_conversations(id),
 turn_id bigint NOT NULL UNIQUE REFERENCES ai_turns(id),
 brief text NOT NULL, approved_by text NOT NULL, approved_at timestamptz NOT NULL DEFAULT now(),
 user_text text NOT NULL, assistant_text text NOT NULL,
 lease_token text, lease_until timestamptz, acknowledged_at timestamptz
);
CREATE TABLE IF NOT EXISTS ai_requirements (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 turn_id bigint NOT NULL UNIQUE REFERENCES ai_turns(id),
 title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 160),
 handoff_id bigint UNIQUE REFERENCES ai_handoffs(id),
 state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','queued','started','finished')),
 result text NOT NULL DEFAULT '',
 updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK ((state='pending') = (handoff_id IS NULL)),
 CHECK ((state='finished') = (result <> ''))
);
-- Older versions required every published entry to originate in a chat turn.
DO $$ BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid='ai_requirements'::regclass AND attname='archive_key' AND NOT attisdropped) THEN
  ALTER TABLE ai_requirements
   ADD COLUMN archive_key text UNIQUE,
   ADD COLUMN release_version text NOT NULL DEFAULT '',
   ALTER COLUMN turn_id DROP NOT NULL,
   DROP CONSTRAINT ai_requirements_check,
   ADD CONSTRAINT ai_requirement_source CHECK (
    (archive_key IS NULL AND turn_id IS NOT NULL AND ((state='pending') = (handoff_id IS NULL)))
    OR (archive_key IS NOT NULL AND turn_id IS NULL AND handoff_id IS NULL AND state='finished' AND release_version<>'')
   );
 END IF;
END $$;
CREATE INDEX IF NOT EXISTS ai_requirement_releases ON ai_requirements(release_version,id DESC) WHERE release_version<>'';
CREATE INDEX IF NOT EXISTS ai_handoffs_pending ON ai_handoffs(id) WHERE acknowledged_at IS NULL;
`

const controlPageSize = 20

type aiDevelopmentHandoff struct {
	RequirementID  int64     `json:"requirement_id,omitempty"`
	ID             int64     `json:"id"`
	ConversationID int64     `json:"conversation_id"`
	TurnID         int64     `json:"turn_id"`
	Brief          string    `json:"brief"`
	ApprovedBy     string    `json:"approved_by"`
	ApprovedAt     time.Time `json:"approved_at"`
	UserText       string    `json:"user_text"`
	AssistantText  string    `json:"assistant_text"`
}

type aiAdminConversation struct {
	Mode      string    `json:"mode"`
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Username  string    `json:"username"`
	UpdatedAt time.Time `json:"updated_at"`
}

type aiAdminTurn struct {
	ConversationID int64      `json:"conversation_id,omitempty"`
	Mode           string     `json:"mode,omitempty"`
	ID             int64      `json:"id"`
	UserText       string     `json:"user_text"`
	AssistantText  string     `json:"assistant_text"`
	Status         string     `json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
	HandoffID      int64      `json:"handoff_id,omitempty"`
	HandoffState   string     `json:"handoff_state,omitempty"`
	Brief          string     `json:"brief,omitempty"`
	ApprovedBy     string     `json:"approved_by,omitempty"`
	ApprovedAt     *time.Time `json:"approved_at,omitempty"`
}

func (s *Server) registerAIControl() {
	pg, _ := s.store.metadata.(*postgresStore)
	ctrl := webmasterInbox{server: s, db: pg, token: os.Getenv("AI_CONTROL_TOKEN")}
	worker := webmasterInbox{server: s, db: pg, token: os.Getenv("WEBMASTER_INBOX_TOKEN")}
	s.mux.HandleFunc("GET /internal/ai/settings", ctrl.worker(ctrl.aiSettings))
	s.mux.HandleFunc("PUT /internal/ai/settings", ctrl.worker(ctrl.aiSettings))
	s.mux.HandleFunc("GET /internal/ai/users", ctrl.worker(ctrl.adminAIUsers))
	s.mux.HandleFunc("GET /internal/ai/users/{owner}/turns", ctrl.worker(ctrl.adminAIUserTurns))
	s.mux.HandleFunc("GET /internal/ai/conversations", ctrl.worker(ctrl.adminConversations))
	s.mux.HandleFunc("GET /internal/ai/conversations/{id}/turns", ctrl.worker(ctrl.adminTurns))
	s.mux.HandleFunc("POST /internal/ai/conversations/{id}/handoffs", ctrl.worker(ctrl.approveDevelopment))
	s.mux.HandleFunc("GET /api/requirements", ctrl.requirementShelf)
	s.mux.HandleFunc("POST /internal/ai/requirements/{id}/approve", ctrl.worker(ctrl.approveRequirement))
	s.mux.HandleFunc("GET /api/webmaster/development/reviewed/events", worker.worker(worker.reviewedEvents))
	s.mux.HandleFunc("POST /api/webmaster/development/reviewed/received", worker.worker(worker.reviewedReceived))
	s.mux.HandleFunc("POST /api/webmaster/development/progress", worker.worker(worker.developmentProgress))
	s.mux.HandleFunc("POST /api/webmaster/development/claim", worker.worker(worker.claimDevelopment))
	s.mux.HandleFunc("POST /api/webmaster/development/ack", worker.worker(worker.ackDevelopment))
}

func (api *webmasterInbox) aiSettings(w http.ResponseWriter, r *http.Request) {
	var enabled bool
	var err error
	if r.Method == http.MethodPut {
		var body struct {
			Enabled *bool `json:"enabled"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if body.Enabled == nil {
			fail(w, 400, "请选择开关状态")
			return
		}
		err = api.db.db.QueryRowContext(r.Context(), `UPDATE ai_settings SET enabled=$1 WHERE id=1 RETURNING enabled`, *body.Enabled).Scan(&enabled)
	} else {
		err = api.db.db.QueryRowContext(r.Context(), `SELECT enabled FROM ai_settings WHERE id=1`).Scan(&enabled)
	}
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"enabled": enabled})
}

func aiBefore(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := r.URL.Query().Get("before")
	if raw == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		fail(w, 400, "分页游标无效")
		return 0, false
	}
	return id, true
}

func aiControlConversationID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 400, "对话编号无效")
		return 0, false
	}
	return id, true
}

func (api *webmasterInbox) adminConversations(w http.ResponseWriter, r *http.Request) {
	before, valid := aiBefore(w, r)
	if !valid {
		return
	}
	rows, err := api.db.db.QueryContext(r.Context(), `SELECT c.id,c.title,COALESCE(a.username,'游客'),c.updated_at,c.mode
		FROM ai_conversations c LEFT JOIN accounts a ON c.account_id=a.id
		WHERE $1::bigint=0 OR c.id < $1 ORDER BY c.id DESC LIMIT $2`, before, controlPageSize+1)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	defer rows.Close()
	list := []aiAdminConversation{}
	var next int64
	for rows.Next() {
		var c aiAdminConversation
		if len(list) == controlPageSize {
			next = list[len(list)-1].ID
			break
		}
		if err = rows.Scan(&c.ID, &c.Title, &c.Username, &c.UpdatedAt, &c.Mode); err != nil {
			api.server.internalError(w, err)
			return
		}
		list = append(list, c)
	}
	if err = rows.Err(); err != nil {
		api.server.internalError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": list, "next": next})
}

func (api *webmasterInbox) adminTurns(w http.ResponseWriter, r *http.Request) {
	id, valid := aiControlConversationID(w, r)
	if !valid {
		return
	}
	before, valid := aiBefore(w, r)
	if !valid {
		return
	}
	api.writeAdminTurnPage(w, r, "", `SELECT `+adminTurnFields+`,0,'' `+adminTurnSource+`
		WHERE t.conversation_id=$1 AND ($2::bigint=0 OR t.id<$2) ORDER BY t.id DESC LIMIT $3`, id, before)
}

const adminTurnFields = `t.id,t.user_text,t.assistant_text,CASE WHEN ` + aiStale + ` THEN 'failed' ELSE t.status END,t.created_at,
		COALESCE(h.id,0), CASE WHEN h.id IS NULL THEN '' WHEN h.acknowledged_at IS NOT NULL THEN 'received'
		WHEN h.lease_until>now() THEN 'claimed' ELSE 'queued' END,COALESCE(h.brief,''),COALESCE(h.approved_by,''),h.approved_at`
const adminTurnSource = ` FROM ai_turns t LEFT JOIN ai_handoffs h ON h.turn_id=t.id `

func (api *webmasterInbox) writeAdminTurnPage(w http.ResponseWriter, r *http.Request, label, query string, owner any, before int64) {
	rows, err := api.db.db.QueryContext(r.Context(), query, owner, before, controlPageSize+1)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	defer rows.Close()
	list := []aiAdminTurn{}
	var next int64
	for rows.Next() {
		var t aiAdminTurn
		if len(list) == controlPageSize {
			next = list[len(list)-1].ID
			break
		}
		if err = rows.Scan(&t.ID, &t.UserText, &t.AssistantText, &t.Status, &t.CreatedAt, &t.HandoffID, &t.HandoffState, &t.Brief, &t.ApprovedBy, &t.ApprovedAt, &t.ConversationID, &t.Mode); err != nil {
			api.server.internalError(w, err)
			return
		}
		list = append(list, t)
	}
	if err = rows.Err(); err != nil {
		api.server.internalError(w, err)
		return
	}
	result := map[string]any{"items": list, "next": next}
	if label != "" {
		result["label"] = label
	}
	writeJSON(w, 200, result)
}

func (api *webmasterInbox) approveDevelopment(w http.ResponseWriter, r *http.Request) {
	cid, valid := aiControlConversationID(w, r)
	if !valid {
		return
	}
	by := strings.TrimSpace(r.Header.Get("X-Site-Admin"))
	if by == "" {
		fail(w, 403, "需要站长身份")
		return
	}
	var in struct {
		TurnID int64  `json:"turn_id"`
		Brief  string `json:"brief"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Brief = strings.TrimSpace(in.Brief)
	if in.TurnID < 1 || in.Brief == "" || strings.IndexByte(in.Brief, 0) >= 0 || utf8.RuneCountInString(in.Brief) > 2000 {
		fail(w, 400, "请选择一轮需求，并填写 1–2000 字的开发说明")
		return
	}
	api.saveApproval(w, r, by, cid, in.TurnID, 0, in.Brief)
}

func (api *webmasterInbox) claimDevelopment(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Limit int `json:"limit"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Limit < 1 || in.Limit > maxInboxBatch {
		fail(w, 400, "每次可领取 1–50 个开发交接")
		return
	}
	token := randomID()
	rows, err := api.db.db.QueryContext(r.Context(), `WITH available AS (
		SELECT id FROM ai_handoffs WHERE acknowledged_at IS NULL AND (lease_until IS NULL OR lease_until<=statement_timestamp())
		ORDER BY id LIMIT $2 FOR UPDATE SKIP LOCKED
	), claimed AS (
		UPDATE ai_handoffs h SET lease_token=$1,lease_until=statement_timestamp()+interval '15 minutes'
		FROM available a WHERE h.id=a.id RETURNING h.*
	)
	SELECT h.id,h.conversation_id,h.turn_id,h.brief,h.approved_by,h.approved_at,h.user_text,h.assistant_text, COALESCE(q.id,0) FROM claimed h LEFT JOIN ai_requirements q ON q.handoff_id=h.id ORDER BY h.id`, token, in.Limit)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	defer rows.Close()
	list := []aiDevelopmentHandoff{}
	for rows.Next() {
		var h aiDevelopmentHandoff
		if err = rows.Scan(&h.ID, &h.ConversationID, &h.TurnID, &h.Brief, &h.ApprovedBy, &h.ApprovedAt, &h.UserText, &h.AssistantText, &h.RequirementID); err != nil {
			api.server.internalError(w, err)
			return
		}
		list = append(list, h)
	}
	if err = rows.Err(); err != nil {
		api.server.internalError(w, err)
		return
	}
	if len(list) == 0 {
		token = ""
	}
	writeJSON(w, 200, map[string]any{"lease_token": token, "handoffs": list})
}

func (api *webmasterInbox) ackDevelopment(w http.ResponseWriter, r *http.Request) {
	input, ok := decodeInboxAck(w, r)
	if !ok {
		return
	}
	tx, err := api.db.db.BeginTx(r.Context(), nil)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), `UPDATE ai_handoffs SET acknowledged_at=COALESCE(acknowledged_at,statement_timestamp())
	WHERE id=ANY($1) AND lease_token=$2 AND (acknowledged_at IS NOT NULL OR lease_until>clock_timestamp())`, pq.Array(input.IDs), input.LeaseToken)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	if n != int64(len(input.IDs)) {
		fail(w, 409, "开发交接租约已失效或不匹配")
		return
	}
	if err = tx.Commit(); err != nil {
		api.server.internalError(w, err)
		return
	}
	writeJSON(w, 200, map[string]int{"acknowledged": len(input.IDs)})
}
