package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"os"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type migrationReport struct {
	Entries         int64 `json:"entries"`
	Activity        int64 `json:"activity"`
	Sessions        int64 `json:"sessions"`
	AlreadyImported bool  `json:"alreadyImported"`
}

type migrationReceipt struct {
	migrationReport
	Fingerprint string `json:"fingerprint"`
}

func (s *blogStore) importMongo(ctx context.Context, source *mongo.Database) (migrationReport, error) {
	var report migrationReport
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return report, err
	}
	defer tx.Rollback()

	// Serialize imports and prevent writes from the content service during the copy.
	if _, err := tx.ExecContext(ctx, `LOCK TABLE content_imports, content_entries, content_activity, content_sessions IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return report, err
	}
	sourceID := "mongo:" + source.Name()
	var saved []byte
	err = tx.QueryRowContext(ctx, `SELECT report FROM content_imports WHERE source = $1`, sourceID).Scan(&saved)
	if err == nil {
		var receipt migrationReceipt
		if err := json.Unmarshal(saved, &receipt); err != nil {
			return report, err
		}
		current := sha256.New()
		for _, name := range []string{"entries", "activity"} {
			if _, err := copyCollection[bson.Raw](ctx, source.Collection(name), bson.D{}, current, nil); err != nil {
				return report, fmt.Errorf("verify previously imported %s: %w", name, err)
			}
		}
		if receipt.Fingerprint != hex.EncodeToString(current.Sum(nil)) {
			return report, errors.New("MongoDB content changed since the previous import; destination was not modified")
		}
		report = receipt.migrationReport
		report.AlreadyImported = true
		return report, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return report, err
	}
	var present bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM content_entries)
		OR EXISTS (SELECT 1 FROM content_activity) OR EXISTS (SELECT 1 FROM content_sessions)
		OR EXISTS (SELECT 1 FROM content_imports)`).Scan(&present)
	if err != nil {
		return report, err
	}
	if present {
		return report, errors.New("content database already contains data; use an empty destination")
	}

	fingerprint := sha256.New()
	report.Entries, err = copyCollection(ctx, source.Collection("entries"), bson.D{}, fingerprint, func(entry blogEntry) error {
		if entry.ID.IsZero() {
			return errors.New("entry has no ID")
		}
		return s.insertEntry(ctx, tx, entry)
	})
	if err != nil {
		return report, fmt.Errorf("copy entries: %w", err)
	}
	report.Activity, err = copyCollection(ctx, source.Collection("activity"), bson.D{}, fingerprint, func(record struct {
		ID    bson.RawValue `bson:"_id"`
		Entry bson.ObjectID `bson:"entry"`
		Kind  string        `bson:"type"`
		Reply blogReply     `bson:",inline"`
	}) error {
		id, ok := record.ID.StringValueOK()
		if !ok {
			objectID, ok := record.ID.ObjectIDOK()
			if !ok {
				return errors.New("activity has unsupported ID")
			}
			id = objectID.Hex()
		}
		inserted, err := s.insertActivity(ctx, tx, id, record.Entry, record.Kind, record.Reply)
		if err != nil {
			return err
		}
		if !inserted {
			return errors.New("duplicate activity ID")
		}
		return nil
	})
	if err != nil {
		return report, fmt.Errorf("copy activity: %w", err)
	}
	// MongoDB removes expired sessions even while application writes are paused.
	activeSessions := bson.M{"expiresAt": bson.M{"$gt": time.Now()}}
	report.Sessions, err = copyCollection(ctx, source.Collection("admin_sessions"), activeSessions, nil, func(session struct {
		ID      string    `bson:"_id"`
		Expires time.Time `bson:"expiresAt"`
	}) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO content_sessions (id, expires_at) VALUES ($1,$2)`, session.ID, session.Expires)
		return err
	})
	if err != nil {
		return report, fmt.Errorf("copy admin sessions: %w", err)
	}
	encoded, err := json.Marshal(migrationReceipt{report, hex.EncodeToString(fingerprint.Sum(nil))})
	if err != nil {
		return report, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO content_imports (source, report) VALUES ($1,$2)`, sourceID, string(encoded)); err != nil {
		return report, err
	}
	return report, tx.Commit()
}

func copyCollection[T any](ctx context.Context, source *mongo.Collection, filter any, fingerprint hash.Hash, insert func(T) error) (int64, error) {
	find := options.Find().SetBatchSize(500)
	if fingerprint != nil {
		find.SetSort(bson.D{{Key: "_id", Value: 1}})
		_, _ = fingerprint.Write([]byte(source.Name() + "\x00"))
	}
	cursor, err := source.Find(ctx, filter, find)
	if err != nil {
		return 0, err
	}
	defer cursor.Close(ctx)
	var copied int64
	for cursor.Next(ctx) {
		if fingerprint != nil {
			_, _ = fingerprint.Write(cursor.Current)
		}
		if insert != nil {
			var record T
			if err := cursor.Decode(&record); err != nil {
				return copied, err
			}
			if err := insert(record); err != nil {
				return copied, err
			}
		}
		copied++
	}
	if err := cursor.Err(); err != nil {
		return copied, err
	}
	expected, err := source.CountDocuments(ctx, filter)
	if err != nil {
		return copied, err
	}
	if copied != expected {
		return copied, fmt.Errorf("source count changed: read %d, now contains %d", copied, expected)
	}
	return copied, nil
}

func (s *blogStore) migrateMongoFromEnv(ctx context.Context) error {
	uri := os.Getenv("BLOG_MONGO_URI")
	if uri == "" {
		return errors.New("BLOG_MONGO_URI is required for migrate-mongo")
	}
	database := setting("BLOG_MONGO_DATABASE", "personal_hub_blog")
	opts := options.Client().ApplyURI(uri)
	if user := os.Getenv("BLOG_MONGO_USER"); user != "" {
		opts.SetAuth(options.Credential{Username: user, Password: os.Getenv("BLOG_MONGO_PASSWORD"), AuthSource: database})
	}
	client, err := mongo.Connect(opts)
	if err != nil {
		return errors.New("invalid blog MongoDB settings")
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = client.Disconnect(closeCtx)
	}()

	report, err := s.importMongo(ctx, client.Database(database))
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(report)
}
