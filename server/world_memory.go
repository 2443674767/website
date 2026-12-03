package main

import (
	"context"
	"strings"
	"unicode"

	"github.com/lib/pq"
)

type mapMemoryPair struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

const mapAssistantBusy = "小助理正在回答其他问题，请稍后再试。"

func mapMemoryTerms(question string) []string {
	// Chinese questions often have no whitespace. Adjacent Han characters
	// retain topical terms alongside full words such as model and project names.
	seen := map[string]bool{}
	var terms []string
	add := func(s string) {
		if !seen[s] && len(terms) < 24 {
			terms = append(terms, s)
			seen[s] = true
		}
	}
	var word []rune
	var prev rune
	flush := func() {
		if len(word) > 0 {
			add(string(word))
			word = nil
		}
	}
	for _, c := range strings.ToLower(question) {
		switch {
		case unicode.Is(unicode.Han, c):
			flush()
			if prev != 0 {
				add(string([]rune{prev, c}))
			}
			prev = c
		case unicode.IsLetter(c) || unicode.IsDigit(c):
			prev = 0
			word = append(word, c)
		default:
			prev = 0
			flush()
		}
	}
	flush()
	return terms
}

func (a *worldChatArchive) assistantMemory(ctx context.Context, question string, before chatPosition) ([]mapMemoryPair, error) {
	rows, err := a.db.QueryContext(ctx, `WITH pairs AS (
        SELECT q.ms,q.seq,substr(q.body,7) AS question,substr(r.body,char_length(q.name)+3) AS answer
        FROM personal_hub_map_chat_archive q JOIN personal_hub_map_chat_archive r
          ON r.room=q.room AND r.player=$2 AND r.nonce=q.ms::text||'-'||q.seq::text
        WHERE q.room=$1 AND q.nonce LIKE 'assistant:%' AND (r.ms,r.seq)<($3,$4)
          AND coalesce(r.assistant_success, r.body NOT IN ('@'||q.name||' '||$6,'@'||q.name||' '||$7))
    ), recent AS (
        SELECT * FROM pairs ORDER BY ms DESC,seq DESC LIMIT 4
    ), related AS (
        SELECT p.* FROM pairs p WHERE NOT EXISTS (SELECT 1 FROM recent n WHERE (n.ms,n.seq)=(p.ms,p.seq))
        ORDER BY (SELECT count(*) FROM unnest($5::text[]) term
                  WHERE strpos(lower(p.question||' '||p.answer),term)>0) DESC, ms DESC,seq DESC LIMIT 2
    )
    SELECT left(question,160),left(answer,900) FROM (SELECT * FROM recent UNION ALL SELECT * FROM related) selected ORDER BY ms,seq`,
		a.room, mapAssistantID, before.ms, before.seq, pq.Array(mapMemoryTerms(question)), mapAssistantFailure, mapAssistantBusy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pairs []mapMemoryPair
	for rows.Next() {
		var pair mapMemoryPair
		if err := rows.Scan(&pair.Question, &pair.Answer); err != nil {
			return nil, err
		}
		pairs = append(pairs, pair)
	}
	return pairs, rows.Err()
}
