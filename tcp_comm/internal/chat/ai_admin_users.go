package chat

import (
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"time"
)

// Keep these identities compatible with the archives published by deploy/dsh/feed.py.
// Passwordless logins have distinct session scopes but share their DSH account key.
// Private map conversations are stored in general mode.
const adminAIOwners = `WITH owners AS (
	SELECT c.id,c.mode,a.username,encode(sha256(convert_to(
		CASE WHEN a.id IS NOT NULL THEN 'account:' || a.id ELSE 'browser:' || c.scope_session END,
		'UTF8')), 'hex') AS owner_key
	FROM ai_conversations c LEFT JOIN accounts a ON a.id=c.account_id
	WHERE c.mode IN ('general','development')
	  AND (a.id IS NOT NULL OR (c.account_id IS NULL AND c.scope_session ~ '^[0-9a-f]{64}$'))
) `
const adminAIOwnerLabel = `coalesce('账号 · ' || o.username,'游客') || ' · ' || left(o.owner_key,8)`

var adminAIOwnerKey = regexp.MustCompile(`^[0-9a-f]{64}$`)

type aiAdminUser struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	TurnCount int64     `json:"turn_count"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (api *webmasterInbox) adminAIUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := api.db.db.QueryContext(r.Context(), adminAIOwners+`SELECT o.owner_key,`+adminAIOwnerLabel+`,
		count(*),max(t.created_at) AS updated_at
		FROM owners o JOIN ai_turns t ON t.conversation_id=o.id GROUP BY o.owner_key,o.username
		ORDER BY updated_at DESC,o.owner_key`)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	defer rows.Close()
	users := []aiAdminUser{}
	for rows.Next() {
		var user aiAdminUser
		if err := rows.Scan(&user.ID, &user.Label, &user.TurnCount, &user.UpdatedAt); err != nil {
			api.server.internalError(w, err)
			return
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		api.server.internalError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": users})
}

func (api *webmasterInbox) adminAIUserTurns(w http.ResponseWriter, r *http.Request) {
	owner := r.PathValue("owner")
	if !adminAIOwnerKey.MatchString(owner) {
		fail(w, 400, "用户标识无效")
		return
	}
	before, valid := aiBefore(w, r)
	if !valid {
		return
	}
	var label string
	err := api.db.db.QueryRowContext(r.Context(), adminAIOwners+`SELECT `+adminAIOwnerLabel+` FROM owners o
		WHERE o.owner_key=$1 AND EXISTS (SELECT 1 FROM ai_turns t WHERE t.conversation_id=o.id) LIMIT 1`, owner).Scan(&label)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "没有该用户的 AI 对话记录")
		return
	}
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	api.writeAdminTurnPage(w, r, label, adminAIOwners+`SELECT `+adminTurnFields+`,o.id,o.mode `+adminTurnSource+`
		JOIN owners o ON o.id=t.conversation_id
		WHERE o.owner_key=$1 AND ($2::bigint=0 OR t.id<$2) ORDER BY t.id DESC LIMIT $3`, owner, before)
}
