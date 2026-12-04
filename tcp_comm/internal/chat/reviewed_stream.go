package chat

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/lib/pq"
)

// The review writer commits its decision and the public handoff together.
// NOTIFY is delivered only after commit. The table snapshot covers offline time.
const reviewedSchema = `
CREATE TABLE IF NOT EXISTS ai_requirement_reviews (
 requirement_id bigint PRIMARY KEY REFERENCES ai_requirements(id),
 reviewed_turn_id bigint NOT NULL,
 decision text NOT NULL CHECK (decision IN ('approved','rejected')),
 reviewer text NOT NULL, brief text NOT NULL DEFAULT '', reply_text text NOT NULL,
 reply_turn_id bigint REFERENCES ai_turns(id), handoff_id bigint REFERENCES ai_handoffs(id),
 reviewed_at timestamptz NOT NULL DEFAULT now()
);
CREATE OR REPLACE FUNCTION notify_public_handoff() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN PERFORM pg_notify('personal_hub_reviewed',''); RETURN NULL; END $$;
CREATE OR REPLACE TRIGGER public_handoff_queued AFTER INSERT OR UPDATE OF handoff_id,state ON ai_requirements
 FOR EACH ROW WHEN (NEW.state='queued' AND NEW.handoff_id IS NOT NULL) EXECUTE FUNCTION notify_public_handoff();
CREATE OR REPLACE TRIGGER public_review_approved AFTER INSERT OR UPDATE ON ai_requirement_reviews
 FOR EACH ROW WHEN (NEW.decision='approved' AND NEW.handoff_id IS NOT NULL) EXECUTE FUNCTION notify_public_handoff();
`

const reviewedSource = ` FROM ai_handoffs h JOIN ai_requirements q ON q.handoff_id=h.id AND q.turn_id=h.turn_id
 WHERE q.archive_key IS NULL AND (lower(trim(h.approved_by))='gemini' OR EXISTS (
 SELECT 1 FROM ai_requirement_reviews v WHERE v.requirement_id=q.id AND v.handoff_id=h.id
 AND v.decision='approved' AND lower(trim(v.reviewer))='gemini'))`

type reviewedBrief struct {
	ID            int64  `json:"id"`
	RequirementID int64  `json:"requirement_id"`
	Brief         string `json:"brief"`
}

func (api *webmasterInbox) reviewedEvents(w http.ResponseWriter, r *http.Request) {
	listener := pq.NewListener(api.db.uri, time.Second, 20*time.Second, nil)
	defer listener.Close()
	if err := listener.Listen("personal_hub_reviewed"); err != nil {
		api.server.internalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	ctrl := http.NewResponseController(w)
	send := func(line string) bool {
		_ = ctrl.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_, err := fmt.Fprint(w, line, "\n\n")
		return err == nil && ctrl.Flush() == nil
	}
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	snapshot := true
	for {
		if snapshot {
			rows, err := api.db.db.QueryContext(r.Context(), "SELECT h.id,q.id,h.brief"+reviewedSource+
				" AND q.state IN ('queued','started') AND h.acknowledged_at IS NULL ORDER BY h.id")
			if err != nil {
				return
			}
			for rows.Next() {
				var b reviewedBrief
				if err = rows.Scan(&b.ID, &b.RequirementID, &b.Brief); err != nil {
					rows.Close()
					return
				}
				data, err := json.Marshal(b)
				if err != nil || !send("data: "+string(data)) {
					rows.Close()
					return
				}
			}
			err = rows.Err()
			rows.Close()
			if err != nil || !send(": listening") {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case _, ok := <-listener.Notify:
			if !ok {
				return
			}
			snapshot = true
		case <-tick.C:
			snapshot = false
			if err := listener.Ping(); err != nil || !send(": keepalive") {
				return
			}
		}
	}
}

func (api *webmasterInbox) reviewedReceived(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID int64 `json:"id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	result, err := api.db.db.ExecContext(r.Context(), "UPDATE ai_handoffs SET acknowledged_at=COALESCE(acknowledged_at,now()) WHERE id=$1 AND id IN (SELECT h.id"+reviewedSource+" AND h.id=$1)", in.ID)
	if err != nil {
		api.server.internalError(w, err)
		return
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		fail(w, 404, "找不到已评审的公开交接")
		return
	}
	writeJSON(w, 200, map[string]int64{"id": in.ID})
}
