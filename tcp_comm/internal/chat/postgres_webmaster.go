package chat

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"
)

func (pg *postgresStore) accountHasPassword(ctx context.Context, account string) (bool, error) {
	var set sql.NullBool
	if err := pg.db.QueryRowContext(ctx, "SELECT password_set FROM accounts WHERE id=$1", account).Scan(&set); err != nil || set.Valid {
		return set.Bool, err
	}
	// Older and imported accounts only carry a hash. Classify each once,
	// serializing simultaneous first accesses while the hash is checked.
	tx, err := pg.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var hash []byte
	if err := tx.QueryRowContext(ctx, "SELECT password_set,password_hash FROM accounts WHERE id=$1 FOR UPDATE", account).Scan(&set, &hash); err != nil {
		return false, err
	}
	if !set.Valid {
		set.Bool = !passwordMatches(hash, "")
		if _, err := tx.ExecContext(ctx, "UPDATE accounts SET password_set=$2 WHERE id=$1", account, set.Bool); err != nil {
			return false, err
		}
	}
	return set.Bool, tx.Commit()
}

func (pg *postgresStore) submitWebmasterMessage(ctx context.Context, owner webmasterOwner, clientID, body string) (webmasterMessage, bool, error) {
	var msg webmasterMessage
	err := pg.db.QueryRowContext(ctx, `INSERT INTO webmaster_messages(account_id,scope_session,client_id,body)
		VALUES($1,$2,$3,$4) ON CONFLICT(account_id,scope_session,client_id) DO NOTHING
		RETURNING id,body,created_at`, owner.account, owner.session, clientID, []byte(body)).Scan(&msg.ID, &msg.Text, &msg.CreatedAt)
	if !errors.Is(err, sql.ErrNoRows) {
		return msg, err == nil, err
	}
	// A concurrent insert may have committed after the INSERT's snapshot.
	// A new statement can now see its receipt.
	err = pg.db.QueryRowContext(ctx, `SELECT id,body,created_at FROM webmaster_messages
		WHERE account_id=$1 AND scope_session=$2 AND client_id=$3`, owner.account, owner.session, clientID).Scan(&msg.ID, &msg.Text, &msg.CreatedAt)
	return msg, false, err
}

func (pg *postgresStore) webmasterHistory(ctx context.Context, owner webmasterOwner, before int64) ([]webmasterMessage, error) {
	rows, err := pg.db.QueryContext(ctx, `SELECT id,body,created_at FROM webmaster_messages
		WHERE account_id=$1 AND scope_session=$2 AND ($3::bigint=0 OR id<$3) ORDER BY id DESC LIMIT 50`, owner.account, owner.session, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []webmasterMessage{}
	for rows.Next() {
		var msg webmasterMessage
		if err := rows.Scan(&msg.ID, &msg.Text, &msg.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, msg)
	}
	return list, rows.Err()
}

func (pg *postgresStore) claimWebmasterMessages(ctx context.Context, lease string, limit int) ([]claimedWebmasterMessage, error) {
	rows, err := pg.db.QueryContext(ctx, `WITH available AS (
		SELECT id FROM webmaster_messages WHERE acknowledged_at IS NULL
		AND (lease_until IS NULL OR lease_until<=statement_timestamp())
		ORDER BY id LIMIT $2 FOR UPDATE SKIP LOCKED
	), claimed AS (
		UPDATE webmaster_messages m SET lease_token=$1,lease_until=statement_timestamp()+interval '15 minutes'
		FROM available a WHERE m.id=a.id RETURNING m.id,m.body,m.created_at,m.account_id
	)
	SELECT c.id,c.body,c.created_at,a.username FROM claimed c JOIN accounts a ON a.id=c.account_id ORDER BY c.id`, lease, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []claimedWebmasterMessage{}
	for rows.Next() {
		var msg claimedWebmasterMessage
		if err := rows.Scan(&msg.ID, &msg.Text, &msg.CreatedAt, &msg.Username); err != nil {
			return nil, err
		}
		list = append(list, msg)
	}
	return list, rows.Err()
}

func (pg *postgresStore) ackWebmasterMessages(ctx context.Context, lease string, ids []int64) error {
	tx, err := pg.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE webmaster_messages SET acknowledged_at=COALESCE(acknowledged_at,statement_timestamp())
	WHERE id=ANY($1) AND lease_token=$2 AND (acknowledged_at IS NOT NULL OR lease_until>clock_timestamp())`, pq.Array(ids), lease)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != int64(len(ids)) {
		return sql.ErrNoRows
	}
	return tx.Commit()
}
