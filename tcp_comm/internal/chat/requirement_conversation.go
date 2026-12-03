package chat

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
)

const requirementConversationSchema = `
CREATE TABLE IF NOT EXISTS ai_requirement_conversations (
    requirement_id bigint NOT NULL REFERENCES ai_requirements(id),
    owner_key text NOT NULL, conversation_id bigint NOT NULL UNIQUE REFERENCES ai_conversations(id),
    PRIMARY KEY(requirement_id,owner_key)
);
`

func (api *aiConversationAPI) requirementConversation(w http.ResponseWriter, r *http.Request, owner webmasterOwner) {
	id, ok := aiPathID(w, r)
	if !ok || !decodeJSON(w, r, &struct{}{}) {
		return
	}
	conversationID, err := api.db.openRequirementConversation(r.Context(), owner, id)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "找不到这条公开需求")
		return
	}
	if err != nil {
		api.problem(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]int64{"id": conversationID})
}

func (pg *postgresStore) openRequirementConversation(ctx context.Context, owner webmasterOwner, id int64) (int64, error) {
	tx, _, err := beginAITransaction(ctx, pg, owner)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var conversation int64
	var title, state, result, version string
	ownerKey := aiOwnerKey(owner)
	err = tx.QueryRowContext(ctx, `SELECT q.title,q.state,q.result,COALESCE(q.release_version,''),
	    COALESCE(source.id,link.conversation_id,0)
	    FROM ai_requirements q LEFT JOIN ai_turns t ON t.id=q.turn_id
	    LEFT JOIN ai_conversations source ON source.id=t.conversation_id AND source.mode='development'
	        AND source.account_id IS NOT DISTINCT FROM NULLIF($2,'') AND source.scope_session=$3
	    LEFT JOIN ai_requirement_conversations link ON link.requirement_id=q.id AND link.owner_key=$4
	    WHERE q.id=$1`, id, owner.account, owner.session, ownerKey).Scan(&title, &state, &result, &version, &conversation)
	if err != nil {
		return 0, err
	}
	if conversation != 0 {
		return conversation, tx.Commit()
	}

	heading := []rune(fmt.Sprintf("需求 #%d · %s", id, title))
	c, err := insertAIConversation(ctx, tx, owner, randomID(), string(heading[:min(len(heading), 100)]), "development")
	if err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO ai_requirement_conversations(requirement_id,owner_key,conversation_id) VALUES($1,$2,$3)", id, ownerKey, c.ID); err != nil {
		return 0, err
	}
	contextText := "打开书架时的公开记录\n" + requirementProgressText(id, title, state, result)
	if version != "" {
		contextText += "\n发布版本：" + version
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO ai_turns(conversation_id,client_id,user_text,assistant_text,status)
		VALUES($1,$2,$3,$4,'completed')`, c.ID, randomID(), fmt.Sprintf("查询进度 #%d", id), contextText)
	if err != nil {
		return 0, err
	}
	return c.ID, tx.Commit()
}
