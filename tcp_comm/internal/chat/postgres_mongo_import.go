package chat

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type MongoMigrationCounts struct {
	MigrationCounts
	Accounts       int `json:"accounts"`
	Friendships    int `json:"friendships"`
	DirectMessages int `json:"direct_messages"`
}

// MigrateMongo imports the stopped source's metadata. MinIO objects keep their
// original keys and should already be available in the destination bucket.
func (s *Store) MigrateMongo(ctx context.Context, uri, database string) (MongoMigrationCounts, error) {
	var counts MongoMigrationCounts
	pg, ok := s.metadata.(*postgresStore)
	if !ok || uri == "" || database == "" {
		return counts, errors.New("MongoDB source URI and database and PostgreSQL destination are required")
	}
	client, err := mongo.Connect(options.Client().ApplyURI(uri).SetTimeout(30 * time.Second))
	if err != nil {
		return counts, errors.New("invalid MongoDB source configuration")
	}
	defer client.Disconnect(context.Background())
	if err := client.Ping(ctx, readpref.Primary()); err != nil {
		return counts, errors.New("unable to connect to MongoDB source")
	}
	db := client.Database(database)
	names, err := db.ListCollectionNames(ctx, bson.D{})
	if err != nil {
		return counts, err
	}
	if !slices.Contains(names, "channels") || !slices.Contains(names, "entries") || !slices.Contains(names, "sessions") {
		return counts, errors.New("source is missing required chat collections")
	}
	dest, err := pg.beginImport(ctx, "mongo")
	if err != nil {
		return counts, err
	}
	defer dest.tx.Rollback()
	if err := importMongoData(ctx, db, dest, &counts); err != nil {
		return counts, err
	}
	return counts, dest.tx.Commit()
}

func eachMongoRecord[T any](ctx context.Context, db *mongo.Database, collection string, visit func(T) error) error {
	cursor, err := db.Collection(collection).Find(ctx, bson.D{})
	if err != nil {
		return fmt.Errorf("read %s: %w", collection, err)
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var record T
		if err := cursor.Decode(&record); err != nil {
			return fmt.Errorf("decode %s: %w", collection, err)
		}
		if err := visit(record); err != nil {
			return err
		}
	}
	return cursor.Err()
}

func importMongoData(ctx context.Context, db *mongo.Database, dest postgresImport, counts *MongoMigrationCounts) error {
	var maxChannel, maxMessage int64
	if err := eachMongoRecord(ctx, db, "channels", func(d mongoChannel) error {
		counts.Channels++
		maxChannel = max(maxChannel, d.Order)
		return dest.importLegacy(ctx, "channels", d.ID, d)
	}); err != nil {
		return err
	}
	if err := eachMongoRecord(ctx, db, "accounts", func(d accountRecord) error {
		counts.Accounts++
		return dest.importLegacy(ctx, "accounts", d.ID, d)
	}); err != nil {
		return err
	}
	if err := eachMongoRecord(ctx, db, "sessions", func(d mongoSession) error {
		counts.Sessions++
		return dest.importLegacy(ctx, "sessions", d.ID, d)
	}); err != nil {
		return err
	}
	if err := eachMongoRecord(ctx, db, "entries", func(d entry) error {
		if d.Message != nil {
			counts.Messages++
			maxMessage = max(maxMessage, d.Message.ID)
		}
		if d.File != nil {
			counts.Files++
		}
		return dest.importLegacy(ctx, "entries", d.ID, d)
	}); err != nil {
		return err
	}
	// Import both the archive and each relationship's live latest. MongoDB
	// may contain the same latest in both places after an interrupted write.
	// The shared identity and fingerprint coalesce identical records.
	latest := map[string]directMessage{}
	if err := eachMongoRecord(ctx, db, "friendships", func(d relationship) error {
		counts.Friendships++
		if d.Latest != nil {
			latest[d.ID] = *d.Latest
		}
		return dest.importLegacy(ctx, "friendships", d.ID, d)
	}); err != nil {
		return err
	}
	importDM := func(d archiveMessage) error {
		id := d.Pair + ":" + strconv.FormatInt(d.Message.ID, 10)
		return dest.importLegacy(ctx, "direct_messages", id, d)
	}
	if err := eachMongoRecord(ctx, db, "direct_messages", func(d archiveMessage) error {
		if err := importDM(d); err != nil {
			return err
		}
		if msg, ok := latest[d.Pair]; ok && msg.ID == d.Message.ID {
			if msg != d.Message {
				return errors.New("archived and latest direct messages disagree")
			}
			delete(latest, d.Pair)
		}
		counts.DirectMessages++
		return nil
	}); err != nil {
		return err
	}
	for pair, message := range latest {
		if err := importDM(archiveMessage{Pair: pair, Message: message}); err != nil {
			return err
		}
		counts.DirectMessages++
	}
	if err := eachMongoRecord(ctx, db, "counters", func(d struct {
		ID    string `bson:"_id"`
		Value int64  `bson:"value"`
	}) error {
		switch d.ID {
		case "messages":
			maxMessage = max(maxMessage, d.Value)
		case "channels":
			maxChannel = max(maxChannel, d.Value)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := dest.reserveCounter(ctx, "messages", maxMessage); err != nil {
		return err
	}
	return dest.reserveCounter(ctx, "channels", maxChannel)
}
