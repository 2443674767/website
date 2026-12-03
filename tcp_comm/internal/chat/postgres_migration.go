package chat

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type postgresImport struct {
	tx     *sql.Tx
	source string
}

func (s *postgresStore) beginImport(ctx context.Context, source string) (postgresImport, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return postgresImport{}, err
	}
	if _, err := tx.ExecContext(ctx, `LOCK TABLE sessions, accounts, channels, messages, files,
 friendships, direct_messages, migration_records IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		_ = tx.Rollback()
		return postgresImport{}, err
	}
	return postgresImport{tx: tx, source: source}, nil
}

func (s *postgresStore) migrateSQLite(ctx context.Context, path string) (MigrationCounts, error) {
	dest, err := s.beginImport(ctx, "sqlite")
	if err != nil {
		return MigrationCounts{}, err
	}
	defer dest.tx.Rollback()
	counts, err := importSQLite(ctx, path, dest)
	if err != nil {
		return counts, err
	}
	return counts, dest.tx.Commit()
}

func (s postgresImport) verifyPublicChannel(ctx context.Context, name string) error {
	var current string
	err := s.tx.QueryRowContext(ctx, `SELECT name FROM channels WHERE id=$1`, PublicChannel).Scan(&current)
	if err == nil && current != name {
		return errors.New("public channel name conflicts with the destination")
	}
	return err
}

func (s postgresImport) verifyFileMessage(ctx context.Context, msg Message) error {
	// A replay must not require a live session or a downloadable file. The
	// immutable message and its tombstone still preserve the original linkage.
	var id int64
	return s.tx.QueryRowContext(ctx, `SELECT messages.id FROM messages JOIN files ON files.message_id=messages.id
 WHERE messages.id=$1 AND files.mode='channel' AND messages.client_id=$2`, msg.ID, msg.ClientID).Scan(&id)
}

func (s postgresImport) reserveCounter(ctx context.Context, kind string, value int64) error {
	if value == 0 {
		return nil
	}
	var query string
	switch kind {
	case "messages":
		query = `SELECT setval(pg_get_serial_sequence('messages','id'),GREATEST($1,(SELECT last_value FROM messages_id_seq)))`
	case "channels":
		query = `SELECT setval(pg_get_serial_sequence('channels','sort_order'),GREATEST($1,(SELECT last_value FROM channels_sort_order_seq)))`
	case "files":
		query = `SELECT setval(pg_get_serial_sequence('files','sort_order'),GREATEST($1,(SELECT last_value FROM files_sort_order_seq)))`
	default:
		return fmt.Errorf("unknown sequence %q", kind)
	}
	_, err := s.tx.ExecContext(ctx, query, value)
	return err
}

func (s postgresImport) importLegacy(ctx context.Context, collection, id string, doc any) error {
	raw, err := bson.Marshal(doc)
	if err != nil {
		return err
	}
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(raw))
	var previous string
	err = s.tx.QueryRowContext(ctx, `SELECT fingerprint FROM migration_records WHERE source=$1 AND collection=$2 AND id=$3`,
		s.source, collection, id).Scan(&previous)
	switch {
	case err == nil && previous == fingerprint:
		return nil
	case err == nil:
		return fmt.Errorf("source %s record changed after it was imported", collection)
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	if err := s.insert(ctx, doc); err != nil {
		return fmt.Errorf("import %s: %w", collection, err)
	}
	_, err = s.tx.ExecContext(ctx, `INSERT INTO migration_records(source,collection,id,fingerprint) VALUES($1,$2,$3,$4)`,
		s.source, collection, id, fingerprint)
	return err
}

func (s postgresImport) insert(ctx context.Context, doc any) error {
	switch d := doc.(type) {
	case mongoChannel:
		if d.ID == PublicChannel {
			return s.verifyPublicChannel(ctx, d.Name)
		}
		_, err := s.tx.ExecContext(ctx, `INSERT INTO channels(id,name,sort_order) VALUES($1,$2,$3)`, d.ID, d.Name, d.Order)
		return err
	case mongoSession:
		_, err := s.tx.ExecContext(ctx, `INSERT INTO sessions(id,token,nickname,expires_at,account_id,username,revoked) VALUES($1,$2,$3,$4,$5,$6,$7)`,
			d.ID, d.Token, d.Nickname, d.Expires.Unix(), d.AccountID, d.Username, d.Revoked)
		return err
	case accountRecord:
		_, err := s.tx.ExecContext(ctx, `INSERT INTO accounts(id,username,username_key,password_hash) VALUES($1,$2,$3,$4)`,
			d.ID, d.Username, d.Key, d.PasswordHash)
		return err
	case entry:
		return s.insertEntry(ctx, d)
	case relationship:
		if len(d.Members) != 2 {
			return errors.New("invalid number of friendship members")
		}
		_, err := s.tx.ExecContext(ctx, `INSERT INTO friendships(id,account_a,account_b,name_a,name_b,requester,generation,state,seq)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, d.ID, d.Members[0].ID, d.Members[1].ID, d.Members[0].Username,
			d.Members[1].Username, d.Requester, d.Generation, d.State, d.Seq)
		return err
	case archiveMessage:
		m := d.Message
		_, err := s.tx.ExecContext(ctx, `INSERT INTO direct_messages(pair,id,sender_id,client_id,text,created_at) VALUES($1,$2,$3,$4,$5,$6)`,
			d.Pair, m.ID, m.Sender, m.Client, []byte(m.Text), m.CreatedAt)
		return err
	default:
		return fmt.Errorf("unsupported import document %T", d)
	}
}

func (s postgresImport) insertEntry(ctx context.Context, doc entry) error {
	var messageID any
	if m := doc.Message; m != nil {
		_, err := s.tx.ExecContext(ctx, `INSERT INTO messages(id,channel_id,client_id,session_id,nickname,kind,text,media,mime,duration,created_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, m.ID, m.ChannelID, m.ClientID, m.SessionID, m.Nickname, m.Kind, []byte(m.Text), m.Media, m.MIME, m.Duration, m.CreatedAt)
		if err != nil {
			return err
		}
		messageID = m.ID
	}
	if f := doc.File; f != nil {
		_, err := s.tx.ExecContext(ctx, `INSERT INTO files(id,owner,client_id,session_id,nickname,name,size,mode,channel_id,retention_days,
 status,upload_offset,created_at,updated_at,expires_at,share_token,message_id,purged,sort_order)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,nullif($16,''),$17,$18,$19)`,
			doc.ID, f.Owner, f.Client, f.Session, f.Nickname, f.Name, f.Size, f.Mode, f.Channel, f.Retention,
			f.Status, f.Offset, f.Created, f.Updated, f.Expires, f.Token, messageID, f.Purged, f.Order)
		if err != nil {
			return err
		}
		return s.reserveCounter(ctx, "files", f.Order)
	}
	if doc.Message == nil {
		return errors.New("history entry has neither message nor file")
	}
	return nil
}

func (s *postgresStore) needsLegacyFile(ctx context.Context, id, mode, status string, size, offset int64) (bool, error) {
	var f storedFile
	var imported bool
	err := s.db.QueryRowContext(ctx, `SELECT size,mode,status,upload_offset,purged,
 EXISTS(SELECT 1 FROM migration_records WHERE source='sqlite' AND collection='entries' AND migration_records.id=files.id)
 FROM files WHERE id=$1`, id).Scan(&f.Size, &f.Mode, &f.Status, &f.Offset, &f.Purged, &imported)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !imported || f.Size != size || f.Mode != mode {
		return false, fmt.Errorf("file %s conflicts with existing data", id)
	}
	return !f.Purged && f.Status == status && f.Offset == offset, nil
}
