package main

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type blogStore struct{ db *sql.DB }

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

type rowScanner interface{ Scan(...any) error }

func openContent(ctx context.Context, dsn string) (*blogStore, error) {
	if dsn == "" {
		return nil, errors.New("CONTENT_DATABASE_URL is required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, errors.New("invalid CONTENT_DATABASE_URL")
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(2)
	if err := initializeContent(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return &blogStore{db}, nil
}

func initializeContent(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(380510171010)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS content_entries (
			id text COLLATE "C" PRIMARY KEY,
			kind text NOT NULL CHECK (kind IN ('posts','friends','guestbook')),
			approved boolean NOT NULL, pinned boolean NOT NULL,
			request_key text UNIQUE, revision bigint NOT NULL,
			created_at timestamptz NOT NULL,
			title text NOT NULL, category text NOT NULL, body text NOT NULL,
			url text NOT NULL, avatar text NOT NULL
		);
		CREATE INDEX IF NOT EXISTS content_entry_order ON content_entries (kind, pinned DESC, id DESC);
		CREATE INDEX IF NOT EXISTS content_entry_status ON content_entries (kind, approved, id DESC);
		CREATE TABLE IF NOT EXISTS content_activity (
			id text PRIMARY KEY,
			entry text COLLATE "C" NOT NULL REFERENCES content_entries(id) ON DELETE CASCADE,
			kind text NOT NULL CHECK (kind IN ('view','like','reply')),
			position text COLLATE "C" NOT NULL,
			title text NOT NULL, body text NOT NULL, created_at timestamptz NOT NULL,
			author boolean NOT NULL, reply_to_name text NOT NULL, pinned boolean NOT NULL,
			parent_id text COLLATE "C", root_id text COLLATE "C"
		);
		CREATE INDEX IF NOT EXISTS content_activity_thread ON content_activity (entry, kind, root_id, pinned DESC, position DESC);
		CREATE INDEX IF NOT EXISTS content_activity_position ON content_activity (entry, kind, position);
		CREATE INDEX IF NOT EXISTS content_activity_author ON content_activity (entry, parent_id) WHERE kind = 'reply' AND author;
		CREATE TABLE IF NOT EXISTS content_sessions (id text PRIMARY KEY, expires_at timestamptz NOT NULL);
		CREATE INDEX IF NOT EXISTS content_session_expiry ON content_sessions (expires_at);
		CREATE TABLE IF NOT EXISTS content_imports (source text PRIMARY KEY, report jsonb NOT NULL);
	`); err != nil {
		return err
	}
	return tx.Commit()
}

func validOptionalID(id bson.ObjectID) any {
	if id.IsZero() {
		return nil
	}
	return id.Hex()
}

func optionalObjectID(value sql.NullString) (bson.ObjectID, error) {
	if !value.Valid {
		return bson.NilObjectID, nil
	}
	return bson.ObjectIDFromHex(value.String)
}

func isDuplicate(err error) bool {
	var pgError *pq.Error
	return errors.As(err, &pgError) && pgError.Code == "23505"
}

func affected(result sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count != 0, err
}

const entryColumns = `id, kind, approved, pinned, request_key, revision, created_at, title, category, body, url, avatar`

func (s *blogStore) insertEntry(ctx context.Context, executor sqlExecutor, entry blogEntry) error {
	_, err := executor.ExecContext(ctx, `INSERT INTO content_entries (`+entryColumns+`)
		VALUES ($1,$2,$3,$4,NULLIF($5,''),$6,$7,$8,$9,$10,$11,$12)`,
		entry.ID.Hex(), entry.Kind, entry.Approved, entry.Pinned, entry.RequestKey, entry.Revision,
		entry.CreatedAt.UTC(), entry.Title, entry.Category, entry.Body, entry.URL, entry.Avatar)
	return err
}

func scanEntry(row rowScanner) (blogEntry, error) {
	var entry blogEntry
	var id string
	var requestKey sql.NullString
	if err := row.Scan(&id, &entry.Kind, &entry.Approved, &entry.Pinned, &requestKey, &entry.Revision,
		&entry.CreatedAt, &entry.Title, &entry.Category, &entry.Body, &entry.URL, &entry.Avatar); err != nil {
		return entry, err
	}
	entry.RequestKey = requestKey.String
	entry.CreatedAt = entry.CreatedAt.UTC()
	entry.ID, _ = bson.ObjectIDFromHex(id)
	return entry, nil
}

type pageCursor struct {
	id     string
	pinned bool
}

func (s *blogStore) listEntries(ctx context.Context, kind string, pending, pinnable bool, cursor pageCursor) ([]blogEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+entryColumns+`,
		EXISTS (SELECT 1 FROM content_activity a WHERE a.entry = e.id AND a.kind = 'reply' AND a.author)
		FROM content_entries e WHERE e.kind = $1 AND ($1 = 'guestbook' OR e.approved = NOT $2::boolean)
			AND ($3 = '' OR ($4 AND $5 AND NOT e.pinned) OR
				((NOT $4 OR e.pinned = $5) AND e.id < $3))
		ORDER BY CASE WHEN $4 THEN e.pinned ELSE false END DESC, e.id DESC LIMIT $6`,
		kind, pending, cursor.id, pinnable, cursor.pinned, blogPageSize+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]blogEntry, 0, blogPageSize+1)
	for rows.Next() {
		var entry blogEntry
		var id string
		var requestKey sql.NullString
		if err := rows.Scan(&id, &entry.Kind, &entry.Approved, &entry.Pinned, &requestKey, &entry.Revision,
			&entry.CreatedAt, &entry.Title, &entry.Category, &entry.Body, &entry.URL, &entry.Avatar, &entry.AuthorReplied); err != nil {
			return nil, err
		}
		entry.RequestKey = requestKey.String
		entry.CreatedAt = entry.CreatedAt.UTC()
		entry.ID, _ = bson.ObjectIDFromHex(id)
		entry.AuthorReplied = entry.AuthorReplied && !pending
		items = append(items, entry)
	}
	return items, rows.Err()
}

func (s *blogStore) rotateSession(ctx context.Context, previous, current string, expires time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM content_sessions WHERE id = $1 OR expires_at <= now()`, previous); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO content_sessions (id, expires_at) VALUES ($1,$2)`, current, expires); err != nil {
		return err
	}
	return tx.Commit()
}

const replyColumns = `position, title, body, created_at, author, reply_to_name, pinned, parent_id, root_id`

func (s *blogStore) insertActivity(ctx context.Context, executor sqlExecutor, id string, entry bson.ObjectID, kind string, reply blogReply) (bool, error) {
	return affected(executor.ExecContext(ctx, `INSERT INTO content_activity (id, entry, kind, `+replyColumns+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT (id) DO NOTHING`,
		id, entry.Hex(), kind, reply.Position.Hex(), reply.Title, reply.Body, reply.CreatedAt.UTC(), reply.Author,
		reply.ReplyToName, reply.Pinned, validOptionalID(reply.ParentID), validOptionalID(reply.RootID)))
}

func scanReply(row rowScanner) (blogReply, error) {
	var reply blogReply
	err := scanReplyWithSummary(row, &reply, false)
	return reply, err
}

func scanReplyWithSummary(row rowScanner, reply *blogReply, summary bool) error {
	var position string
	var parent, root sql.NullString
	fields := []any{&position, &reply.Title, &reply.Body, &reply.CreatedAt, &reply.Author, &reply.ReplyToName, &reply.Pinned, &parent, &root}
	if summary {
		fields = append(fields, &reply.ChildCount, &reply.AuthorReplied)
	}
	if err := row.Scan(fields...); err != nil {
		return err
	}
	var err error
	reply.Position, err = bson.ObjectIDFromHex(position)
	if err != nil {
		return err
	}
	reply.ParentID, err = optionalObjectID(parent)
	if err != nil {
		return err
	}
	reply.RootID, err = optionalObjectID(root)
	reply.CreatedAt = reply.CreatedAt.UTC()
	return err
}

func (s *blogStore) listReplies(ctx context.Context, entry bson.ObjectID, root *bson.ObjectID, cursor pageCursor) ([]blogReply, error) {
	var rootID any
	if root != nil {
		rootID = root.Hex()
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+replyColumns+`,
		CASE WHEN $2::text IS NULL THEN (SELECT count(*) FROM content_activity c
			WHERE c.entry = a.entry AND c.kind = 'reply' AND c.root_id = a.position) ELSE 0 END,
		CASE WHEN $2 IS NULL THEN a.author OR EXISTS (SELECT 1 FROM content_activity c
			WHERE c.entry = a.entry AND c.kind = 'reply' AND c.root_id = a.position AND c.author)
			ELSE EXISTS (SELECT 1 FROM content_activity c WHERE c.entry = a.entry
				AND c.kind = 'reply' AND c.root_id = $2 AND c.parent_id = a.position AND c.author) END
		FROM content_activity a WHERE a.entry = $1 AND a.kind = 'reply' AND a.root_id IS NOT DISTINCT FROM $2
		AND ($3 = '' OR ($2 IS NULL AND $4 AND NOT a.pinned) OR
			(($2 IS NOT NULL OR a.pinned = $4) AND a.position < $3))
		ORDER BY CASE WHEN $2 IS NULL THEN a.pinned ELSE false END DESC, a.position DESC LIMIT $5`,
		entry.Hex(), rootID, cursor.id, cursor.pinned, blogPageSize+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]blogReply, 0, blogPageSize+1)
	for rows.Next() {
		var reply blogReply
		if err := scanReplyWithSummary(rows, &reply, true); err != nil {
			return nil, err
		}
		if root == nil {
			reply.RootID = reply.Position
		}
		items = append(items, reply)
	}
	return items, rows.Err()
}
