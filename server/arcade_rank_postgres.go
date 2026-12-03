package main

import (
	"context"
	"database/sql"
)

func prepareArcadeRanks(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `
		SELECT pg_advisory_xact_lock(1869970503, 0);
		CREATE TABLE IF NOT EXISTS arcade_rank_profiles (
			player text PRIMARY KEY, nickname text NOT NULL
		);
		CREATE TABLE IF NOT EXISTS arcade_rank_matches (
			game text NOT NULL, match_key text NOT NULL, PRIMARY KEY (game, match_key)
		);
		CREATE TABLE IF NOT EXISTS arcade_rank_scores (
			game text NOT NULL, player text NOT NULL, score bigint NOT NULL,
			ordinal bigserial NOT NULL, message text NOT NULL DEFAULT '',
			PRIMARY KEY (game,player)
		);
		CREATE INDEX IF NOT EXISTS arcade_rank_scores_high ON arcade_rank_scores(game,score DESC,ordinal);
		CREATE INDEX IF NOT EXISTS arcade_rank_scores_low ON arcade_rank_scores(game,score,ordinal);
	`)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Per-game serialization makes top-three authorization and match settlement
// linearizable across API processes. Other games can settle concurrently.
func lockRankGame(ctx context.Context, tx *sql.Tx, game string) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1869970504,hashtext($1))`, game)
	return err
}
func (s *arcadeRanks) recordSQL(ctx context.Context, game, match string, results []rankResult, mode rankMode) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = lockRankGame(ctx, tx, game); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO arcade_rank_matches(game,match_key) VALUES ($1,$2) ON CONFLICT DO NOTHING`, game, match)
	if err != nil {
		return err
	}
	inserted, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if inserted == 0 {
		return tx.Commit()
	}
	expr := "arcade_rank_scores.score + EXCLUDED.score"
	switch mode {
	case rankMaximum:
		expr = "GREATEST(arcade_rank_scores.score,EXCLUDED.score)"
	case rankMinimum:
		expr = "LEAST(arcade_rank_scores.score,EXCLUDED.score)"
	}
	for _, r := range results {
		if _, err = tx.ExecContext(ctx, `INSERT INTO arcade_rank_scores(game,player,score) VALUES ($1,$2,$3)
			ON CONFLICT (game,player) DO UPDATE SET score = `+expr, game, r.Player, r.Value); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func rankPersonalSQL(ctx context.Context, tx *sql.Tx, game, player string, mode rankMode) (rankEntry, error) {
	comparison := ">"
	if mode == rankMinimum {
		comparison = "<"
	}
	query := `
		SELECT COALESCE(p.nickname,''),COALESCE(s.message,''),COALESCE(s.score,0),
			CASE WHEN s.player IS NULL THEN 0 ELSE 1 + (
				SELECT count(*) FROM arcade_rank_scores t WHERE t.game=s.game AND
					(t.score ` + comparison + ` s.score OR (t.score=s.score AND t.ordinal<s.ordinal))
			) END
		FROM (SELECT $2::text AS player) who
		LEFT JOIN arcade_rank_profiles p ON p.player=who.player
		LEFT JOIN arcade_rank_scores s ON s.game=$1 AND s.player=who.player`
	var me rankEntry
	err := tx.QueryRowContext(ctx, query, game, player).Scan(&me.Nickname, &me.Message, &me.Score, &me.Rank)
	me.Nickname = rankDisplayName(player, me.Nickname)
	return me, err
}
func (s *arcadeRanks) boardSQL(ctx context.Context, game, player string, mode rankMode, metric string, edit *rankEdit) (rankBoard, error) {
	var opts *sql.TxOptions
	if edit == nil {
		opts = &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	}
	tx, err := s.db.BeginTx(ctx, opts)
	if err != nil {
		return rankBoard{}, err
	}
	defer tx.Rollback()
	if edit != nil {
		if err = lockRankGame(ctx, tx, game); err != nil {
			return rankBoard{}, err
		}
	}
	me, err := rankPersonalSQL(ctx, tx, game, player, mode)
	if err != nil {
		return rankBoard{}, err
	}
	if edit != nil && edit.Message != nil {
		if me.Rank == 0 || me.Rank > 3 {
			return rankBoard{}, errRankMessage
		}
		if _, err = tx.ExecContext(ctx, `UPDATE arcade_rank_scores SET message=$3 WHERE game=$1 AND player=$2`, game, player, *edit.Message); err != nil {
			return rankBoard{}, err
		}
		me.Message = *edit.Message
	}
	if edit != nil && edit.Nickname != nil {
		if _, err = tx.ExecContext(ctx, `INSERT INTO arcade_rank_profiles(player,nickname) VALUES ($1,$2)
			ON CONFLICT(player) DO UPDATE SET nickname=EXCLUDED.nickname`, player, *edit.Nickname); err != nil {
			return rankBoard{}, err
		}
		me.Nickname = *edit.Nickname
	}
	b := rankBoard{Entries: []rankEntry{}, Me: me, Metric: metric}
	direction := "DESC"
	if mode == rankMinimum {
		direction = "ASC"
	}
	rows, err := tx.QueryContext(ctx, `SELECT s.player, COALESCE(p.nickname,''),s.score,s.message
		FROM arcade_rank_scores s LEFT JOIN arcade_rank_profiles p ON s.player=p.player
		WHERE s.game=$1 ORDER BY s.score `+direction+`,s.ordinal LIMIT 10`, game)
	if err != nil {
		return rankBoard{}, err
	}
	for rows.Next() {
		var e rankEntry
		var id string
		if err := rows.Scan(&id, &e.Nickname, &e.Score, &e.Message); err != nil {
			rows.Close()
			return rankBoard{}, err
		}
		e.Nickname = rankDisplayName(id, e.Nickname)
		e.Rank = len(b.Entries) + 1
		b.Entries = append(b.Entries, e.public())
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return rankBoard{}, err
	}
	if err := rows.Close(); err != nil {
		return rankBoard{}, err
	}
	return b, tx.Commit()
}
