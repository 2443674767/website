package chat

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sort"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func (s *postgresStore) lookupAccount(ctx context.Context, username string) (AccountIdentity, error) {
	_, key, ok := accountName(username)
	if !ok {
		return AccountIdentity{}, sql.ErrNoRows
	}
	var account AccountIdentity
	err := s.db.QueryRowContext(ctx, `SELECT id,username FROM accounts WHERE username_key=$1`, key).
		Scan(&account.ID, &account.Username)
	return account, err
}

func (s *postgresStore) registerAccount(ctx context.Context, name, key, password string) (AccountIdentity, error) {
	hash, err := bcrypt.GenerateFromPassword(passwordDigest(password), passwordCost)
	if err != nil {
		return AccountIdentity{}, err
	}
	account := AccountIdentity{ID: randomID(), Username: name}
	var inserted string
	err = s.db.QueryRowContext(ctx, `INSERT INTO accounts(id,username,username_key,password_hash,password_set)
 VALUES($1,$2,$3,$4,$5) ON CONFLICT(username_key) DO NOTHING RETURNING id`,
		account.ID, name, key, append([]byte(passwordHashPrefix), hash...), password != "").Scan(&inserted)
	if errors.Is(err, sql.ErrNoRows) {
		return AccountIdentity{}, errAccountExists
	}
	return account, err
}

func (s *postgresStore) authenticateAccount(ctx context.Context, key, password string) (AccountIdentity, error) {
	var account accountRecord
	err := s.db.QueryRowContext(ctx, `SELECT id,username,password_hash FROM accounts WHERE username_key=$1`, key).
		Scan(&account.ID, &account.Username, &account.PasswordHash)
	missing := errors.Is(err, sql.ErrNoRows)
	if err != nil && !missing {
		return AccountIdentity{}, err
	}
	if missing {
		account.PasswordHash = []byte(dummyPasswordHash)
	}
	if !passwordMatches(account.PasswordHash, password) || missing {
		return AccountIdentity{}, errCredentials
	}
	return account.AccountIdentity, nil
}

const relationshipColumns = "id,account_a,account_b,name_a,name_b,requester,generation,state,seq"

func scanRelationship(row scanner) (relationship, error) {
	r := relationship{Members: make([]AccountIdentity, 2)}
	err := row.Scan(&r.ID, &r.Members[0].ID, &r.Members[1].ID, &r.Members[0].Username, &r.Members[1].Username,
		&r.Requester, &r.Generation, &r.State, &r.Seq)
	return r, err
}

func (s *postgresStore) listFriends(ctx context.Context, account string) (friendList, error) {
	out := friendList{Friends: []friendView{}, Incoming: []friendView{}, Outgoing: []friendView{}}
	rows, err := s.db.QueryContext(ctx, `SELECT `+relationshipColumns+` FROM friendships
 WHERE (account_a=$1 OR account_b=$1) AND state IN ('accepted','pending')`, account)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		rel, err := scanRelationship(rows)
		if err != nil {
			return out, err
		}
		peer := rel.Members[0]
		if peer.ID == account {
			peer = rel.Members[1]
		}
		entry := friendView{peer, rel.Generation}
		switch {
		case rel.State == "accepted":
			out.Friends = append(out.Friends, entry)
		case rel.Requester == account:
			out.Outgoing = append(out.Outgoing, entry)
		default:
			out.Incoming = append(out.Incoming, entry)
		}
	}
	for _, list := range [][]friendView{out.Friends, out.Incoming, out.Outgoing} {
		sort.Slice(list, func(i, j int) bool { return list[i].Username < list[j].Username })
	}
	return out, rows.Err()
}

func (s *postgresStore) requestFriend(ctx context.Context, me, peer AccountIdentity) error {
	if me.ID == peer.ID {
		return &socialProblem{400, "无法添加自己为好友"}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id, generation := friendPair(me.ID, peer.ID), randomID()
	_, err = tx.ExecContext(ctx, `INSERT INTO friendships(id,account_a,account_b,name_a,name_b,requester,generation,state)
 VALUES($1,$2,$3,$4,$5,$2,$6,'pending')
 ON CONFLICT(id) DO UPDATE SET generation=EXCLUDED.generation, requester=EXCLUDED.requester, state='pending'
 WHERE friendships.state='removed'`, id, me.ID, peer.ID, me.Username, peer.Username, generation)
	if err != nil {
		return err
	}
	var requester, state string
	err = tx.QueryRowContext(ctx, `SELECT requester,state FROM friendships WHERE id=$1`, id).Scan(&requester, &state)
	if err != nil {
		return err
	}
	if state == "pending" && requester != me.ID {
		return &socialProblem{409, "对方已发来申请，请在收到的申请中接受"}
	}
	return tx.Commit()
}

func (s *postgresStore) lockedRelation(ctx context.Context, tx *sql.Tx, account, peer, generation, lock string) (relationship, error) {
	r, err := scanRelationship(tx.QueryRowContext(ctx, `SELECT `+relationshipColumns+` FROM friendships
 WHERE id=$1 AND (account_a=$2 OR account_b=$2) `+lock, friendPair(account, peer), account))
	if errors.Is(err, sql.ErrNoRows) {
		return r, friendMissing
	}
	if err != nil {
		return r, err
	}
	if generation != "" && generation != r.Generation {
		return r, friendStale
	}
	return r, nil
}

func (s *postgresStore) acceptFriend(ctx context.Context, account, peer, generation string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := s.lockedRelation(ctx, tx, account, peer, generation, "FOR UPDATE")
	if err != nil {
		return err
	}
	if r.State == "accepted" {
		return nil
	}
	if r.State != "pending" {
		return friendMissing
	}
	if r.Requester == account {
		return &socialProblem{403, "只有收到好友申请的人可以接受"}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE friendships SET state='accepted',generation=$1 WHERE id=$2`, randomID(), r.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *postgresStore) removeFriend(ctx context.Context, account, peer, generation string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := s.lockedRelation(ctx, tx, account, peer, generation, "FOR UPDATE")
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE friendships SET state='removed' WHERE id=$1`, r.ID); err != nil {
		return err
	}
	return tx.Commit()
}

const directMessageColumns = "id,sender_id,client_id,text,created_at"

func scanDirectMessage(row scanner) (directMessage, error) {
	var m directMessage
	err := row.Scan(&m.ID, &m.Sender, &m.Client, &m.Text, &m.CreatedAt)
	return m, err
}

func (s *postgresStore) messagePage(ctx context.Context, account, peer, generation string, before int64) ([]directMessage, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	r, err := s.lockedRelation(ctx, tx, account, peer, generation, "FOR SHARE")
	if err != nil {
		return nil, err
	}
	if r.State != "accepted" {
		return nil, friendPending
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+directMessageColumns+` FROM direct_messages
 WHERE pair=$1 AND ($2::bigint=0 OR id<$2) ORDER BY id DESC LIMIT 50`, r.ID, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := []directMessage{}
	for rows.Next() {
		m, err := scanDirectMessage(rows)
		if err != nil {
			return nil, err
		}
		page = append(page, m)
	}
	slices.Reverse(page)
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return page, tx.Commit()
}

func (s *postgresStore) sendDirect(ctx context.Context, account, peer, generation, client, text string) (directMessage, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return directMessage{}, false, err
	}
	defer tx.Rollback()
	r, err := s.lockedRelation(ctx, tx, account, peer, generation, "FOR UPDATE")
	if err != nil {
		return directMessage{}, false, err
	}
	if r.State != "accepted" {
		return directMessage{}, false, friendPending
	}
	prior, err := scanDirectMessage(tx.QueryRowContext(ctx, `SELECT `+directMessageColumns+` FROM direct_messages
 WHERE pair=$1 AND sender_id=$2 AND client_id=$3`, r.ID, account, client))
	if err == nil {
		return repeatDM(prior, text)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return directMessage{}, false, err
	}
	msg := directMessage{ID: r.Seq + 1, Sender: account, Client: client, Text: text, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	_, err = tx.ExecContext(ctx, `INSERT INTO direct_messages(pair,id,sender_id,client_id,text,created_at) VALUES($1,$2,$3,$4,$5,$6)`,
		r.ID, msg.ID, account, client, text, msg.CreatedAt)
	if err != nil {
		return directMessage{}, false, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE friendships SET seq=$1 WHERE id=$2`, msg.ID, r.ID); err != nil {
		return directMessage{}, false, err
	}
	return msg, true, tx.Commit()
}
