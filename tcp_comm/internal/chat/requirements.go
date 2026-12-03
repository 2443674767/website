package chat

import (
	"database/sql"
	"errors"
	"net/http"
	"os"
	"regexp"

	"github.com/lib/pq"
	"strconv"
	"strings"
	"unicode/utf8"
)

var requirementVersion = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

type shelfRequirement struct {
	Version string `json:"version"`
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	State   string `json:"state"`
	Result  string `json:"result"`
}

func (api *webmasterInbox) requirementShelf(w http.ResponseWriter, r *http.Request) {
	if api.db == nil {
		fail(w, 503, "需求书架暂不可用")
		return
	}
	before, ok := aiBefore(w, r)
	if !ok {
		return
	}
	limit := controlPageSize
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 50 {
			fail(w, 400, "每页可查看 1–50 条需求")
			return
		}
		limit = n
	}
	version, state := r.URL.Query().Get("version"), r.URL.Query().Get("state")
	if version != "" && !requirementVersion.MatchString(version) {
		fail(w, 400, "版本号无效")
		return
	}
	switch state {
	case "", "active", "pending", "queued", "started", "finished":
	default:
		fail(w, 400, "需求状态无效")
		return
	}
	rows, err := api.db.db.QueryContext(r.Context(), `SELECT id,title,state,result,release_version FROM ai_requirements
      WHERE ($1::bigint=0 OR id<$1) AND ($3='' OR release_version=$3)
      AND ($4='' OR state=$4 OR ($4='active' AND state IN ('queued','started')))
      ORDER BY id DESC LIMIT $2`, before, limit+1, version, state)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	defer rows.Close()
	items := []shelfRequirement{}
	var next int64
	for rows.Next() {
		if len(items) == limit {
			next = items[limit-1].ID
			break
		}
		var item shelfRequirement
		if err := rows.Scan(&item.ID, &item.Title, &item.State, &item.Result, &item.Version); err != nil {
			api.server.internalError(w, err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		api.server.internalError(w, err)
		return
	}
	rows.Close()
	// Keep the entire version directory visible when a page or state filter is selected.
	var versions pq.StringArray
	err = api.db.db.QueryRowContext(r.Context(), `SELECT ARRAY(
      SELECT v FROM (SELECT DISTINCT release_version AS v FROM ai_requirements WHERE release_version<>'') AS releases
      ORDER BY CASE WHEN v ~ '^[0-9]+([.][0-9]+)*$' THEN string_to_array(v,'.')::numeric[] END DESC NULLS LAST, v DESC)`).Scan(&versions)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"items": items, "next": next, "versions": []string(versions)})
}

// The content service sets this identity after validating the administrator's session and origin.
func (api *webmasterInbox) approveRequirement(w http.ResponseWriter, r *http.Request) {
	rid, ok := aiControlConversationID(w, r)
	if !ok {
		return
	}
	by := strings.TrimSpace(r.Header.Get("X-Site-Admin"))
	if by == "" {
		fail(w, 403, "需要站长身份")
		return
	}
	var in struct {
		Brief string `json:"brief"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	brief := strings.TrimSpace(in.Brief)
	if strings.ContainsRune(brief, 0) || utf8.RuneCountInString(brief) > 2000 {
		fail(w, 400, "开发说明最多 2000 字")
		return
	}
	api.saveApproval(w, r, by, 0, 0, rid, brief)
}

// Both administrator entry points lock the same submission before creating a handoff.
// An exact command approves the public title, or the administrator can supply a narrower brief.
func (api *webmasterInbox) saveApproval(w http.ResponseWriter, r *http.Request, by string, cid, tid, rid int64, brief string) {
	ctx := r.Context()
	tx, err := api.db.db.BeginTx(ctx, nil)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	defer tx.Rollback()
	var title string
	if rid != 0 {
		err = tx.QueryRowContext(ctx, `SELECT q.title,t.conversation_id,q.turn_id FROM ai_requirements q JOIN ai_turns t ON t.id=q.turn_id WHERE q.id=$1 FOR UPDATE OF q`, rid).Scan(&title, &cid, &tid)
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 404, "找不到这条需求")
			return
		}
		if brief == "" {
			brief = title
		}
	} else {
		err = tx.QueryRowContext(ctx, "SELECT id FROM ai_requirements WHERE turn_id=$1 FOR UPDATE", tid).Scan(&rid)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
	}
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO ai_handoffs(conversation_id,turn_id,brief,approved_by,user_text,assistant_text)
        SELECT t.conversation_id,t.id,$3,$4,t.user_text,t.assistant_text FROM ai_turns t JOIN ai_conversations c ON c.id=t.conversation_id
        WHERE t.conversation_id=$1 AND t.id=$2 AND t.status='completed' AND c.mode='development'
        ON CONFLICT(turn_id) DO NOTHING RETURNING id`, cid, tid, brief, by).Scan(&id)
	status := http.StatusCreated
	if errors.Is(err, sql.ErrNoRows) {
		var approvedBrief string
		err = tx.QueryRowContext(ctx, "SELECT id,brief FROM ai_handoffs WHERE conversation_id=$1 AND turn_id=$2", cid, tid).Scan(&id, &approvedBrief)
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 404, "找不到已完成的开发对话轮次")
			return
		}
		if err == nil && approvedBrief != brief {
			fail(w, 409, "已按另一份说明确认，请查看原交接")
			return
		}
		status = http.StatusOK
	}
	if err == nil && rid != 0 {
		_, err = tx.ExecContext(ctx, "UPDATE ai_requirements SET handoff_id=$2,state='queued',updated_at=now() WHERE id=$1 AND handoff_id IS NULL", rid, id)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	writeJSON(w, status, map[string]int64{"id": id})
}

func (api *webmasterInbox) developmentProgress(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID      int64  `json:"id"`
		State   string `json:"state"`
		Result  string `json:"result"`
		Version string `json:"version,omitempty"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Result = strings.TrimSpace(in.Result)
	if (in.Version != "" && (in.State != "finished" || !requirementVersion.MatchString(in.Version))) || in.ID < 1 || (in.State != "started" && in.State != "finished") || (in.State == "started" && in.Result != "") || utf8.RuneCountInString(in.Result) > 2000 || strings.ContainsRune(in.Result, 0) {
		fail(w, 400, "开发进度或公开结果无效")
		return
	}
	ctx := r.Context()
	tx, err := api.db.db.BeginTx(ctx, nil)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	defer tx.Rollback()
	var state, result, version string
	err = tx.QueryRowContext(ctx, "SELECT state,result,release_version FROM ai_requirements WHERE handoff_id=$1 FOR UPDATE", in.ID).Scan(&state, &result, &version)
	if errors.Is(err, sql.ErrNoRows) {
		// Private handoffs have no public progress record.
		var exists bool
		err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM ai_handoffs WHERE id=$1)", in.ID).Scan(&exists)
		if err == nil && !exists {
			fail(w, 404, "开发交接不存在")
			return
		}
	} else if err == nil {
		if in.State == "finished" && in.Result == "" {
			fail(w, 400, "请填写经过验证的公开实现结果")
			return
		}
		if state == "queued" && in.State == "finished" {
			fail(w, 409, "请先回传开发领取进度")
			return
		}
		if state == "finished" {
			if in.State == "finished" && (in.Result != result || (in.Version != "" && in.Version != version)) {
				fail(w, 409, "已记录其他实现结果")
				return
			}
			in.State, in.Result, in.Version = state, result, version
		} else if state != in.State {
			if in.State == "finished" && in.Version == "" {
				in.Version = os.Getenv("SITE_VERSION")
			}
			_, err = tx.ExecContext(ctx, "UPDATE ai_requirements SET state=$2,result=$3,release_version=$4,updated_at=now() WHERE handoff_id=$1", in.ID, in.State, in.Result, in.Version)
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	writeJSON(w, 200, in)
}
