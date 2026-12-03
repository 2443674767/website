package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const chatLifetime = 24 * time.Hour
const chatHistoryPageSize = 50
const chatTailSize = 256

type chatPosition struct {
	ms, seq int64
}

func parseChatPosition(s string) chatPosition {
	ms, seq, _ := strings.Cut(s, "-")
	m, _ := strconv.ParseInt(ms, 10, 64)
	n, _ := strconv.ParseInt(seq, 10, 64)
	return chatPosition{m, n}
}

func (p chatPosition) String() string {
	return strconv.FormatInt(p.ms, 10) + "-" + strconv.FormatInt(p.seq, 10)
}

func (p chatPosition) less(other chatPosition) bool {
	return p.ms < other.ms || p.ms == other.ms && p.seq < other.seq
}

type worldChatMessage struct {
	ID       string `json:"id"`
	PlayerID string `json:"playerId"`
	Name     string `json:"name"`
	Time     int64  `json:"time"`
	Text     string `json:"text,omitempty"`
	Sticker  string `json:"sticker,omitempty"`
	pos      chatPosition
}

type worldChatArchive struct {
	db              *sql.DB
	room            string
	mu              sync.Mutex
	tail            []worldChatMessage // ascending, immutable after publishing to readers
	overflow        bool
	attempt         time.Time
	loaded, loading bool
}

// The primary key is also the public cursor. It preserves the IDs of messages
// imported from Redis, including simultaneous messages in the same millisecond.
const worldChatSchema = `
CREATE TABLE IF NOT EXISTS personal_hub_map_channels (
	world text NOT NULL, id text NOT NULL, name text NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY (world,id)
);
CREATE UNIQUE INDEX IF NOT EXISTS personal_hub_map_channel_name ON personal_hub_map_channels(world,lower(name));
CREATE TABLE IF NOT EXISTS personal_hub_map_messages (
	room text NOT NULL, ms bigint NOT NULL, seq integer NOT NULL,
	player text NOT NULL, name text NOT NULL, body text NOT NULL, sticker text NOT NULL,
	nonce text, PRIMARY KEY (room, ms, seq), UNIQUE(room,player,nonce)
);
CREATE INDEX IF NOT EXISTS personal_hub_map_assistant_questions ON personal_hub_map_messages(ms) WHERE nonce LIKE 'assistant:%';
CREATE INDEX IF NOT EXISTS personal_hub_map_messages_sender ON personal_hub_map_messages(room,player,ms DESC);
`

func prepareWorldChat(ctx context.Context, db *sql.DB, client *redis.Client, room string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(720420362)`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, worldChatSchema); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if err := importLegacyWorldChat(ctx, db, client, room); err != nil {
		log.Printf("deferred legacy map history import: %v", err)
	}
	return nil
}

func importLegacyWorldChat(ctx context.Context, db *sql.DB, client *redis.Client, room string) error {
	if client == nil {
		return nil
	}
	cutoff := time.Now().Add(-chatLifetime).UnixMilli()
	entries, err := client.XRange(ctx, room+":messages", strconv.FormatInt(cutoff+1, 10), "+").Result()
	if err != nil || len(entries) == 0 {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,86400))`, room); err != nil {
		return err
	}
	messages := make([]worldChatMessage, 0, len(entries))
	for _, entry := range entries {
		var msg worldChatMessage
		raw, ok := entry.Values["message"].(string)
		if !ok || !streamID.MatchString(entry.ID) || json.Unmarshal([]byte(raw), &msg) != nil {
			continue
		}
		msg.ID = entry.ID
		messages = append(messages, msg)
	}
	payload, err := json.Marshal(messages)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO personal_hub_map_messages(room,ms,seq,player,name,body,sticker)
		SELECT $1,split_part(m->>'id','-',1)::bigint,split_part(m->>'id','-',2)::integer,
		       m->>'playerId',m->>'name',coalesce(m->>'text',''),coalesce(m->>'sticker','')
		FROM jsonb_array_elements($2::jsonb) m ON CONFLICT DO NOTHING`, room, payload)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// During the rolling upgrade, an older server may still publish to its ten-minute Redis stream.
func maintainWorldChat(ctx context.Context, db *sql.DB, client *redis.Client, room string) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if _, err := db.ExecContext(ctx, `DELETE FROM personal_hub_map_messages WHERE ms <= $2
			AND (room=$1 OR room IN (SELECT world || ':channel:' || id FROM personal_hub_map_channels WHERE world=$1))`, room, time.Now().Add(-chatLifetime).UnixMilli()); err != nil && ctx.Err() == nil {
			log.Printf("expire map history: %v", err)
		}
		if err := recoverMapAssistantReplies(ctx, db, room); err != nil && ctx.Err() == nil {
			log.Printf("recover map assistant replies: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := importLegacyWorldChat(ctx, db, client, room); err != nil && ctx.Err() == nil {
			log.Printf("import map history: %v", err)
		}
	}
}

const chatColumns = "ms,seq,player,name,body,sticker"

func scanChatMessage(row interface{ Scan(...any) error }) (worldChatMessage, error) {
	var m worldChatMessage
	err := row.Scan(&m.pos.ms, &m.pos.seq, &m.PlayerID, &m.Name, &m.Text, &m.Sticker)
	m.Time = m.pos.ms
	m.ID = m.pos.String()
	return m, err
}

var errChatLimited = errors.New("chat cooldown")

func (a *worldChatArchive) publish(ctx context.Context, id, name string, input *worldMessageInput) (worldChatMessage, bool, error) {
	var m worldChatMessage
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return m, false, err
	}
	defer tx.Rollback()
	// A cursor must never advance past an uncommitted message from another server.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,86400))`, a.room); err != nil {
		return m, false, err
	}
	m, err = scanChatMessage(tx.QueryRowContext(ctx, "SELECT "+chatColumns+" FROM personal_hub_map_messages WHERE room=$1 AND player=$2 AND nonce=$3", a.room, id, input.Nonce))
	if err == nil {
		if m.Time > time.Now().Add(-chatLifetime).UnixMilli() {
			return m, false, nil
		}
		// A tab can reuse a nonce after the message expires but before the next sweep.
		if _, err = tx.ExecContext(ctx, `DELETE FROM personal_hub_map_messages WHERE room=$1 AND ms=$2 AND seq=$3`, a.room, m.pos.ms, m.pos.seq); err != nil {
			return m, false, err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return m, false, err
	}
	body, sticker := "", ""
	if input.Text != nil {
		body = *input.Text
	} else {
		sticker = *input.Sticker
	}
	// Reserve the upper sequence range for the new writer. A still-running old
	// container can emit Redis IDs in the same millisecond during a rolling upgrade.
	m, err = scanChatMessage(tx.QueryRowContext(ctx, `WITH clock AS (
		SELECT floor(extract(epoch FROM clock_timestamp()) * 1000)::bigint AS now
	), last_message AS (
		SELECT ms,seq FROM personal_hub_map_messages WHERE room=$1 ORDER BY ms DESC,seq DESC LIMIT 1
	)
	INSERT INTO personal_hub_map_messages(room,ms,seq,player,name,body,sticker,nonce)
	SELECT $1,greatest(clock.now,last_message.ms),CASE WHEN last_message.ms >= clock.now THEN greatest(1000000,last_message.seq+1) ELSE 1000000 END,$2,$3,$4,$5,$6
	FROM clock LEFT JOIN last_message ON true
	WHERE $7 OR NOT EXISTS (SELECT 1 FROM personal_hub_map_messages WHERE room=$1 AND player=$2 AND ms>clock.now-1000)
	RETURNING `+chatColumns, a.room, id, name, body, sticker, input.Nonce, id == mapAssistantID))
	if errors.Is(err, sql.ErrNoRows) {
		return m, false, errChatLimited
	}
	if err != nil {
		return m, false, err
	}
	if err = tx.Commit(); err != nil {
		return m, false, err
	}
	return m, true, nil
}

func (a *worldChatArchive) read(ctx context.Context, after, before chatPosition, limit int, newest bool) ([]worldChatMessage, error) {
	args := []any{a.room, time.Now().Add(-chatLifetime).UnixMilli(), limit}
	query := "SELECT " + chatColumns + " FROM personal_hub_map_messages WHERE room=$1 AND ms > $2"
	if after != (chatPosition{}) {
		args = append(args, after.ms, after.seq)
		query += " AND (ms,seq)>($4,$5)"
	} else if before != (chatPosition{}) {
		args = append(args, before.ms, before.seq)
		query += " AND (ms,seq)<($4,$5)"
	}
	if newest {
		query += " ORDER BY ms DESC,seq DESC"
	} else {
		query += " ORDER BY ms,seq"
	}
	rows, err := a.db.QueryContext(ctx, query+" LIMIT $3", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := make([]worldChatMessage, 0)
	for rows.Next() {
		m, err := scanChatMessage(rows)
		if err != nil {
			return nil, err
		}
		messages = append(messages, m)
	}
	if newest {
		slices.Reverse(messages)
	}
	return messages, rows.Err()
}

var errChatRefreshing = errors.New("map chat is refreshing")

func (a *worldChatArchive) recent(ctx context.Context) ([]worldChatMessage, bool, error) {
	now := time.Now()
	a.mu.Lock()
	if !a.loading && now.Sub(a.attempt) >= 200*time.Millisecond {
		var after chatPosition
		if n := len(a.tail); n > 0 {
			after = a.tail[n-1].pos
		}
		a.loading = true
		a.attempt = now
		a.mu.Unlock()

		// Movement requests can continue using the previous tail while one client
		// refreshes it, including when PostgreSQL is slow or unavailable.
		readCtx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
		newRows, err := a.read(readCtx, after, chatPosition{}, chatTailSize+1, true)
		cancel()
		a.mu.Lock()
		a.loading = false
		if err == nil {
			a.loaded = true
			if len(newRows) > 0 {
				rows := append(slices.Clone(a.tail), newRows...)
				if len(rows) > chatTailSize {
					rows = rows[len(rows)-chatTailSize:]
					a.overflow = true
				}
				a.tail = rows
			}
		}
	}
	defer a.mu.Unlock()
	if !a.loaded {
		return nil, false, errChatRefreshing
	}
	cutoff := now.Add(-chatLifetime).UnixMilli()
	if len(a.tail) > 0 && a.tail[0].Time <= cutoff {
		start := sort.Search(len(a.tail), func(i int) bool { return a.tail[i].Time > cutoff })
		a.tail = a.tail[start:]
		a.overflow = false
	}
	return a.tail, a.overflow, nil
}

func (a *worldChatArchive) live(ctx context.Context, after string) ([]worldChatMessage, string, error) {
	rows, overflow, err := a.recent(ctx)
	if err != nil {
		return nil, "", err
	}
	if after == "0-0" {
		if len(rows) > 24 {
			rows = rows[len(rows)-24:]
		}
		// Even a message with a reserved ID and a commit still in flight must be reachable.
		after = "1-0"
	} else {
		pos := parseChatPosition(after)
		if overflow && len(rows) > 0 && pos.less(rows[0].pos) {
			rows, err = a.read(ctx, pos, chatPosition{}, 32, false)
			if err != nil {
				return nil, "", err
			}
		} else {
			start := sort.Search(len(rows), func(i int) bool { return pos.less(rows[i].pos) })
			rows = rows[start:]
			if len(rows) > 32 {
				rows = rows[:32]
			}
		}
	}
	if len(rows) > 0 {
		after = rows[len(rows)-1].ID
	} else {
		rows = []worldChatMessage{}
	}
	return rows, after, nil
}

func (a *worldChatArchive) appendLive(ctx context.Context, result, after string) (string, error) {
	if after == "" {
		return result, nil
	}
	messages, cursor, err := a.live(ctx, after)
	if err != nil {
		return "", err
	}
	prefix := strings.TrimSuffix(result, "}")
	if len(messages) == 0 {
		return prefix + `,"messages":[],"cursor":"` + cursor + `"}`, nil
	}
	jsonMessages, err := json.Marshal(messages)
	if err != nil {
		return "", err
	}
	return prefix + `,"messages":` + string(jsonMessages) + `,"cursor":"` + cursor + `"}`, nil
}
