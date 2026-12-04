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
ALTER TABLE personal_hub_map_messages ADD COLUMN IF NOT EXISTS assistant_success boolean;
CREATE TABLE IF NOT EXISTS personal_hub_map_chat_archive (
    room text NOT NULL, ms bigint NOT NULL, seq integer NOT NULL,
    player text NOT NULL, name text NOT NULL, body text NOT NULL, sticker text NOT NULL,
    nonce text, assistant_success boolean, PRIMARY KEY (room,ms,seq)
);
CREATE INDEX IF NOT EXISTS personal_hub_map_memory_questions ON personal_hub_map_chat_archive(room,ms,seq) WHERE nonce LIKE 'assistant:%';
CREATE INDEX IF NOT EXISTS personal_hub_map_memory_replies ON personal_hub_map_chat_archive(room,player,nonce) WHERE player='map-assistant';
CREATE OR REPLACE FUNCTION personal_hub_archive_map_chat() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO personal_hub_map_chat_archive(room,ms,seq,player,name,body,sticker,nonce,assistant_success)
    VALUES (NEW.room,NEW.ms,NEW.seq,NEW.player,NEW.name,NEW.body,NEW.sticker,NEW.nonce,NEW.assistant_success)
    ON CONFLICT DO NOTHING;
    RETURN NULL;
END $$;
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid='personal_hub_map_messages'::regclass
                   AND tgname='personal_hub_chat_archive_insert') THEN
        CREATE TRIGGER personal_hub_chat_archive_insert AFTER INSERT ON personal_hub_map_messages
        FOR EACH ROW EXECUTE FUNCTION personal_hub_archive_map_chat();
        INSERT INTO personal_hub_map_chat_archive(room,ms,seq,player,name,body,sticker,nonce,assistant_success)
        SELECT room,ms,seq,player,name,body,sticker,nonce,assistant_success FROM personal_hub_map_messages ON CONFLICT DO NOTHING;
    END IF;
END $$;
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
			AND (room=$1 OR starts_with(room,$1||':map:') OR room IN (SELECT world || ':channel:' || id FROM personal_hub_map_channels WHERE world=$1))`, room, time.Now().Add(-chatLifetime).UnixMilli()); err != nil && ctx.Err() == nil {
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

var errChatConflict = errors.New("message nonce already used")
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
	body, sticker := "", ""
	if input.Text != nil {
		body = *input.Text
	} else {
		sticker = *input.Sticker
	}
	m, err = scanChatMessage(tx.QueryRowContext(ctx, "SELECT "+chatColumns+" FROM personal_hub_map_messages WHERE room=$1 AND player=$2 AND nonce=$3", a.room, id, input.Nonce))
	if err == nil {
		if m.Time > time.Now().Add(-chatLifetime).UnixMilli() {
			if m.Text != body || m.Sticker != sticker {
				return worldChatMessage{}, false, errChatConflict
			}
			return m, false, nil
		}
		// A tab can reuse a nonce after the message expires but before the next sweep.
		if _, err = tx.ExecContext(ctx, `DELETE FROM personal_hub_map_messages WHERE room=$1 AND ms=$2 AND seq=$3`, a.room, m.pos.ms, m.pos.seq); err != nil {
			return m, false, err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return m, false, err
	}
	// Reserve the upper sequence range for the new writer. A still-running old
	// container can emit Redis IDs in the same millisecond during a rolling upgrade.
	m, err = scanChatMessage(tx.QueryRowContext(ctx, `WITH clock AS (
		SELECT floor(extract(epoch FROM clock_timestamp()) * 1000)::bigint AS now
	), last_message AS (
		SELECT ms,seq FROM personal_hub_map_messages WHERE room=$1 ORDER BY ms DESC,seq DESC LIMIT 1
	)
	INSERT INTO personal_hub_map_messages(room,ms,seq,player,name,body,sticker,nonce,assistant_success)
	SELECT $1,greatest(clock.now,last_message.ms),CASE WHEN last_message.ms >= clock.now THEN greatest(1000000,last_message.seq+1) ELSE 1000000 END,$2,$3,$4,$5,$6,CASE WHEN $7 THEN $8::boolean END
	FROM clock LEFT JOIN last_message ON true
	WHERE $7 OR NOT EXISTS (SELECT 1 FROM personal_hub_map_messages WHERE room=$1 AND player=$2 AND ms>clock.now-1000)
	RETURNING `+chatColumns, a.room, id, name, body, sticker, input.Nonce, id == mapAssistantID, input.rememberReply))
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

func (a *worldChatArchive) recent(ctx context.Context) ([]worldChatMessage, error) {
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
				}
				a.tail = rows
			}
		}
	}
	defer a.mu.Unlock()
	if !a.loaded {
		return nil, errChatRefreshing
	}
	cutoff := now.Add(-chatLifetime).UnixMilli()
	if len(a.tail) > 0 && a.tail[0].Time <= cutoff {
		start := sort.Search(len(a.tail), func(i int) bool { return a.tail[i].Time > cutoff })
		a.tail = a.tail[start:]
	}
	return a.tail, nil
}

// Advance only the server-held cursor for this active player. Clients can opt
// into the live feed but cannot select an earlier point in the archive.
var advanceMapChat = redis.NewScript(`
local raw = redis.call('HGET', KEYS[1], ARGV[1])
if not raw then return 0 end
local player = cjson.decode(raw)
if player.chatCursor ~= ARGV[2] then return 0 end
player.chatCursor = ARGV[3]
redis.call('HSET', KEYS[1], ARGV[1], cjson.encode(player))
return 1`)

func (world worldHandler) appendLive(ctx context.Context, result, id, after string) (string, error) {
	var messages []worldChatMessage
	cursor := after
	if strings.HasPrefix(after, "join:") {
		// Take the committed high-water mark and DB clock together so a new
		// message in this same millisecond can still reach the subscriber.
		var pos chatPosition
		err := world.chat.db.QueryRowContext(ctx, `WITH clock AS (
            SELECT floor(extract(epoch FROM clock_timestamp())*1000)::bigint AS ms
        ), last_message AS (SELECT ms,seq FROM personal_hub_map_messages WHERE room=$1 ORDER BY ms DESC,seq DESC LIMIT 1)
        SELECT greatest(clock.ms,last_message.ms), CASE WHEN last_message.ms >= clock.ms THEN last_message.seq ELSE 0 END
        FROM clock LEFT JOIN last_message ON true`, world.key).Scan(&pos.ms, &pos.seq)
		if err != nil {
			return "", err
		}
		cursor = pos.String()
	} else {
		rows, err := world.chat.recent(ctx)
		if err != nil {
			return "", err
		}
		pos := parseChatPosition(after)
		start := sort.Search(len(rows), func(i int) bool { return pos.less(rows[i].pos) })
		messages = rows[start:min(start+32, len(rows))]
		if len(messages) > 0 {
			cursor = messages[len(messages)-1].ID
		}
	}
	if cursor != after {
		advanced, err := advanceMapChat.Run(ctx, world.redis, []string{world.key}, id, after, cursor).Int()
		if err != nil || advanced != 1 {
			return result, err
		}
	}
	prefix := strings.TrimSuffix(result, "}")
	if len(messages) == 0 {
		return prefix + `,"messages":[],"cursor":"` + cursor + `"}`, nil
	}
	payload, err := json.Marshal(messages)
	if err != nil {
		return "", err
	}
	return prefix + `,"messages":` + string(payload) + `,"cursor":"` + cursor + `"}`, nil
}
