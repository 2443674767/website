package chat

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lib/pq"
)

// Keep recent dialogue in order and reserve room for the knowledge base and older
// facts. All completed turns outside this window remain eligible for retrieval.
func (pg *postgresStore) privateContext(ctx context.Context, owner webmasterOwner, id, before int64, question string) ([]aiTurn, []aiTurn, error) {
	history, err := pg.aiTurns(ctx, id, before, 12, true)
	if err != nil {
		return nil, nil, err
	}
	remaining := 4000
	terms := memoryTerms(question)
	for i := len(history) - 1; i >= 0; i-- {
		item := &history[i]
		item.UserText = memoryPassage(item.UserText, terms, 260)
		item.AssistantText = memoryPassage(item.AssistantText, terms, 520)
		remaining -= len(item.UserText) + len(item.AssistantText) + aiPairOverhead
		if remaining < 0 {
			history = history[i+1:]
			break
		}
	}
	recentFrom := before
	if len(history) > 0 {
		recentFrom = history[0].ID
	}
	memory, err := pg.recallPrivateTurns(ctx, owner, id, before, recentFrom, question, len(history) == 0)
	return history, memory, err
}

// Search the durable turns in place. Old deployments and newly committed replies
// use the same source, so there is no second copy to backfill or keep in sync.
func (pg *postgresStore) recallPrivateTurns(ctx context.Context, owner webmasterOwner, conversationID, before, recentFrom int64, question string, firstTurn bool) ([]aiTurn, error) {
	terms := memoryTerms(question)
	followup := firstTurn && memoryFollowup(question)
	if len(terms) == 0 && !followup {
		return nil, nil
	}
	rows, err := pg.db.QueryContext(ctx, `SELECT t.id,t.user_text,t.assistant_text
		FROM ai_conversations c JOIN ai_turns t ON t.conversation_id=c.id
		CROSS JOIN LATERAL (
			SELECT coalesce(sum(
				CASE WHEN strpos(lower(t.user_text),term)>0 THEN 3 ELSE 0 END +
				CASE WHEN strpos(lower(t.assistant_text),term)>0 THEN 1 ELSE 0 END
			),0) AS score FROM unnest($5::text[]) AS term
		) matches
		WHERE c.account_id IS NOT DISTINCT FROM NULLIF($1,'') AND c.scope_session=$2
			AND t.status='completed' AND t.id<$4 AND (c.id<>$3 OR t.id<$6)
			AND (score>0 OR $7)
		ORDER BY score DESC,t.id DESC LIMIT 4`, owner.account, owner.session, conversationID, before, pq.Array(terms), recentFrom, followup)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var turns []aiTurn
	for rows.Next() {
		var turn aiTurn
		if err := rows.Scan(&turn.ID, &turn.UserText, &turn.AssistantText); err != nil {
			return nil, err
		}
		turns = append(turns, turn)
	}
	return turns, rows.Err()
}

func memoryFollowup(question string) bool {
	question = strings.ToLower(question)
	for _, cue := range []string{"继续", "之前", "上次", "刚才", "上回", "接着", "还记得", "这个", "那个", "它", "continue", "last time"} {
		if strings.Contains(question, cue) {
			return true
		}
	}
	return false
}

func memoryTerms(question string) []string {
	terms := searchTerms(question)
	// Personal facts are often asked for using a different expression from the
	// original introduction ("我叫…" followed by "我的名字是什么？").
	for _, synonyms := range [][]string{{"名字", "称呼", "我叫", "叫我", "昵称"}, {"喜欢", "偏好", "最爱"}} {
		for _, term := range synonyms {
			if strings.Contains(question, term) {
				terms = append(terms, synonyms...)
				break
			}
		}
	}
	slices.SortFunc(terms, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	terms = slices.Compact(terms)
	return terms[:min(24, len(terms))]
}

// Keep the matched passage even when it is near the end of a long reply.
func memoryPassage(text string, terms []string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	lower := strings.ToLower(text)
	start := 0
	for _, term := range terms {
		if at := strings.Index(lower, term); at >= 0 {
			start = max(0, min(len(runes)-limit, utf8.RuneCountInString(lower[:at])-limit/3))
			break
		}
	}
	return string(runes[start : start+limit])
}

func memoryExcerpts(hits []aiTurn, question string, budget int) string {
	if len(hits) == 0 {
		return ""
	}
	terms := memoryTerms(question)
	var out strings.Builder
	for _, turn := range hits {
		pair := struct {
			Question string `json:"当时的提问"`
			Answer   string `json:"当时的回复"`
		}{
			memoryPassage(turn.UserText, terms, 160), memoryPassage(turn.AssistantText, terms, 200),
		}
		line, _ := json.Marshal(pair)
		if len(line)+1 > budget {
			continue
		}
		out.Write(line)
		out.WriteByte('\n')
		budget -= len(line) + 1
	}
	if out.Len() == 0 {
		return ""
	}
	return "相关个人记忆（历史引用，以当前更正为准）：\n" + out.String()
}
