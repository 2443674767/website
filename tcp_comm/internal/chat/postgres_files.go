package chat

import (
	"errors"
	"time"
)

const postgresFileColumns = `id,name,size,mode,channel_id,status,upload_offset,retention_days,created_at,updated_at,expires_at,owner,session_id,nickname,coalesce(share_token,''),coalesce(message_id,0)`

func (s *postgresStore) fileByID(id string) (fileRecord, error) {
	return scanFile(s.db.QueryRow("SELECT "+postgresFileColumns+" FROM files WHERE id=$1", id))
}

func (s *postgresStore) createFile(input fileInput, days int, owner string, u Session) (fileRecord, bool, error) {
	now := time.Now().Unix()
	var token any
	if input.Mode == "private" {
		token = randomID()
	}
	res, err := s.db.Exec(`INSERT INTO files(id,owner,client_id,session_id,nickname,name,size,mode,channel_id,retention_days,status,created_at,updated_at,share_token)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'uploading',$11,$12,$13) ON CONFLICT(owner,client_id) DO NOTHING`,
		randomID(), owner, input.ClientID, u.ID, u.Nickname, input.Name, *input.Size, input.Mode, input.ChannelID, days, now, now, token)
	if err != nil {
		return fileRecord{}, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fileRecord{}, false, err
	}
	f, err := scanFile(s.db.QueryRow("SELECT "+postgresFileColumns+" FROM files WHERE owner=$1 AND client_id=$2", owner, input.ClientID))
	return f, n == 1, err
}

func (s *postgresStore) ownedFiles(owner string) ([]FileInfo, error) {
	now := time.Now().Unix()
	rows, err := s.db.Query("SELECT "+postgresFileColumns+` FROM files WHERE owner=$1 AND ((status='ready' AND expires_at>$2) OR (status='uploading' AND updated_at>$3)) ORDER BY created_at DESC,sort_order DESC`, owner, now, now-86400)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []FileInfo{}
	for rows.Next() {
		f, err := scanFile(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, f.info(true))
	}
	return result, rows.Err()
}

func (s *postgresStore) completeFile(f fileRecord) (fileRecord, *Message, error) {
	now := time.Now().UTC()
	tx, err := s.db.Begin()
	if err != nil {
		return f, nil, err
	}
	defer tx.Rollback()
	var msg *Message
	var messageID any
	if f.Mode == "channel" {
		m := Message{ChannelID: f.ChannelID, ClientID: "file:" + f.ID, SessionID: f.session, Nickname: f.nickname, Kind: "file", CreatedAt: now.Format(time.RFC3339Nano)}
		err := tx.QueryRow(`INSERT INTO messages(channel_id,client_id,session_id,nickname,kind,created_at)
 VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, m.ChannelID, m.ClientID, m.SessionID, m.Nickname, m.Kind, m.CreatedAt).Scan(&m.ID)
		if err != nil {
			return f, nil, err
		}
		messageID = m.ID
		f.messageID = m.ID
		msg = &m
	}
	f.Status = "ready"
	f.expires = now.AddDate(0, 0, f.RetentionDays).Unix()
	res, err := tx.Exec(`UPDATE files SET status='ready',expires_at=$1,message_id=$2,updated_at=$3 WHERE id=$4 AND status='uploading' AND upload_offset=size`, f.expires, messageID, now.Unix(), f.ID)
	if err != nil {
		return f, nil, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return f, nil, err
	}
	if n != 1 {
		return f, nil, errors.New("upload changed before completion")
	}
	if msg != nil {
		info := f.info(false)
		msg.File = &info
	}
	return f, msg, tx.Commit()
}

func (s *postgresStore) fileMessage(f fileRecord) (*Message, error) {
	if f.messageID == 0 {
		return nil, nil
	}
	m, err := scanMessage(s.db.QueryRow("SELECT "+messageColumns+" FROM messages WHERE id=$1", f.messageID))
	info := f.info(false)
	m.File = &info
	return &m, err
}

func (s *postgresStore) attachFiles(messages []Message) error {
	for i := range messages {
		if messages[i].Kind != "file" {
			continue
		}
		f, err := scanFile(s.db.QueryRow("SELECT "+postgresFileColumns+" FROM files WHERE message_id=$1 AND mode='channel'", messages[i].ID))
		if err != nil {
			return err
		}
		info := f.info(false)
		messages[i].File = &info
	}
	return nil
}

func (s *postgresStore) cleanupCandidates() ([]string, error) {
	now := time.Now().Unix()
	rows, err := s.db.Query(`SELECT id FROM files WHERE NOT purged AND (status IN ('deleted','expired') OR (status='ready' AND expires_at<=$1) OR (status='uploading' AND updated_at<=$2))`, now, now-86400)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *postgresStore) fileByToken(token string) (fileRecord, error) {
	return scanFile(s.db.QueryRow("SELECT "+postgresFileColumns+" FROM files WHERE share_token=$1 AND mode='private'", token))
}

func (s *postgresStore) advanceFile(id string, oldOffset, newOffset int64) error {
	return expectUpdate(s.db.Exec("UPDATE files SET upload_offset=$1,updated_at=$2 WHERE id=$3 AND status='uploading' AND upload_offset=$4", newOffset, time.Now().Unix(), id, oldOffset))
}

func (s *postgresStore) markFileStatus(id, oldStatus, newStatus string) error {
	return expectUpdate(s.db.Exec("UPDATE files SET status=$1 WHERE id=$2 AND status=$3", newStatus, id, oldStatus))
}

func (s *postgresStore) markFilePurged(id string) error {
	return expectUpdate(s.db.Exec("UPDATE files SET purged=true WHERE id=$1 AND status IN ('expired','deleted')", id))
}
