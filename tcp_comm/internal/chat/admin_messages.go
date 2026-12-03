package chat

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
)

type archiveCursor struct {
	Kind      string
	ID        int64
	CreatedAt string
	Pair      string
}

type archiveItem struct {
	ID        int64   `json:"id"`
	Source    string  `json:"source"`
	Sender    string  `json:"sender"`
	Kind      string  `json:"kind"`
	Text      string  `json:"text"`
	CreatedAt string  `json:"created_at"`
	Media     string  `json:"media,omitempty"`
	MIME      string  `json:"mime,omitempty"`
	Duration  float64 `json:"duration,omitempty"`
}

func (s *Server) registerMessageArchive() {
	pg, _ := s.store.metadata.(*postgresStore)
	api := webmasterInbox{server: s, db: pg, token: os.Getenv("AI_CONTROL_TOKEN")}
	s.mux.HandleFunc("GET /internal/ai/messages", api.worker(api.messageArchive))
	s.mux.HandleFunc("GET /internal/ai/messages/{id}/media", api.worker(api.archiveMedia))
}

func (api *webmasterInbox) archiveMedia(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 400, "无效消息编号")
		return
	}
	var name, mime string
	err = api.db.db.QueryRowContext(r.Context(), "SELECT media,mime FROM messages WHERE id=$1 AND kind IN ('photo','audio')", id).Scan(&name, &mime)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	api.server.serveStoredMedia(w, r, name, mime)
}

func (api *webmasterInbox) messageArchive(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind == "" {
		kind = "channel"
	}
	cur := archiveCursor{Kind: kind}
	if raw := r.URL.Query().Get("before"); raw != "" {
		data, err := base64.RawURLEncoding.DecodeString(raw)
		if err != nil || json.Unmarshal(data, &cur) != nil || cur.Kind != kind || cur.ID < 1 || kind == "direct" && (cur.Pair == "" || cur.CreatedAt == "") {
			fail(w, 400, "分页游标无效")
			return
		}
	}
	var query string
	args := []any{cur.ID, controlPageSize + 1}
	switch kind {
	case "channel":
		query = `SELECT m.id,COALESCE(c.name,m.channel_id),m.nickname,m.kind,CASE WHEN m.kind='file' THEN COALESCE(convert_to(f.name,'UTF8'),m.text) ELSE m.text END,m.created_at,m.media,m.mime,m.duration,''
     FROM messages m LEFT JOIN channels c ON c.id=m.channel_id LEFT JOIN files f ON f.message_id=m.id
     WHERE $1::bigint=0 OR m.id<$1 ORDER BY m.id DESC LIMIT $2`
	case "webmaster":
		query = `SELECT m.id,'站长留言',a.username,'text',m.body,to_char(m.created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),'','',0,''
     FROM webmaster_messages m JOIN accounts a ON a.id=m.account_id WHERE $1::bigint=0 OR m.id<$1 ORDER BY m.id DESC LIMIT $2`
	case "direct":
		query = `SELECT m.id,f.name_a || ' ↔ ' || f.name_b,CASE WHEN m.sender_id=f.account_a THEN f.name_a ELSE f.name_b END,'text',m.text,m.created_at,'','',0,m.pair
     FROM direct_messages m JOIN friendships f ON f.id=m.pair
     WHERE $1::bigint=0 OR (m.created_at,m.pair,m.id)<($3,$4,$1)
     ORDER BY m.created_at DESC,m.pair DESC,m.id DESC LIMIT $2`
		args = append(args, cur.CreatedAt, cur.Pair)
	default:
		fail(w, 400, "消息类别无效")
		return
	}
	rows, err := api.db.db.QueryContext(r.Context(), query, args...)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	defer rows.Close()
	items := []archiveItem{}
	next := ""
	for rows.Next() {
		if len(items) == controlPageSize {
			data, _ := json.Marshal(cur)
			next = base64.RawURLEncoding.EncodeToString(data)
			break
		}
		var m archiveItem
		if err = rows.Scan(&m.ID, &m.Source, &m.Sender, &m.Kind, &m.Text, &m.CreatedAt, &m.Media, &m.MIME, &m.Duration, &cur.Pair); err != nil {
			api.server.internalError(w, err)
			return
		}
		items = append(items, m)
		cur.ID = m.ID
		cur.CreatedAt = m.CreatedAt
	}
	if err = rows.Err(); err != nil {
		api.server.internalError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "next": next})
}
