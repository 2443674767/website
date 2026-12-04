package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"time"
)

const mapSessionCookie = "hub_map_session"
const modelOwnerCookie = "__Host-hub_model_owner"

type mapAccount struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

func (a *mapAccount) owner() []byte {
	if a == nil {
		return nil
	}
	sum := sha256.Sum256([]byte("personal-hub:map-account:" + a.ID))
	return sum[:]
}

var mapAccountClient = &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func mapSessionToken(r *http.Request) string {
	c, err := r.Cookie(mapSessionCookie)
	if err != nil || len(c.Value) != 48 {
		return ""
	}
	if _, err := hex.DecodeString(c.Value); err != nil {
		return ""
	}
	return c.Value
}

func resolveMapAccount(r *http.Request) (*mapAccount, error) {
	return lookupMapAccount(r.Context(), mapSessionToken(r))
}

func lookupMapAccount(ctx context.Context, token string) (*mapAccount, error) {
	if token == "" {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, os.Getenv("MAP_ACCOUNT_URL"), nil)
	if err != nil {
		return nil, err
	}
	req.AddCookie(&http.Cookie{Name: "lan_chat_session", Value: token})
	resp, err := mapAccountClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 {
		return nil, nil
	}
	if resp.StatusCode != 200 {
		return nil, errors.New("map account service unavailable")
	}
	var session struct {
		ID       string `json:"account_id"`
		Username string `json:"username"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&session); err != nil {
		return nil, err
	}
	if session.ID == "" {
		return nil, nil
	}
	return &mapAccount{ID: session.ID, Username: session.Username}, nil
}

func requestMapAccount(w http.ResponseWriter, r *http.Request, required bool) (*mapAccount, bool) {
	account, err := resolveMapAccount(r)
	if err != nil {
		catalogError(w, 503, "暂时无法核对账号，请稍后重试")
		return nil, false
	}
	if required && account == nil {
		catalogError(w, 401, "请先登录小站账号")
		return nil, false
	}
	return account, true
}

// Legacy cookies prove possession solely during an explicit migration.
func legacyMapOwner(r *http.Request) []byte {
	c, err := r.Cookie(modelOwnerCookie)
	if err != nil || len(c.Value) != 64 {
		return nil
	}
	key, err := hex.DecodeString(c.Value)
	if err != nil {
		return nil
	}
	sum := sha256.Sum256(key)
	return sum[:]
}

type mapLegacySummary struct {
	Map    bool `json:"map"`
	Models int  `json:"models"`
	Visit  bool `json:"visit"`
}

func legacyMapAssets(ctx context.Context, db *sql.DB, legacy []byte) (*mapLegacySummary, error) {
	if len(legacy) == 0 {
		return nil, nil
	}
	var s mapLegacySummary
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM personal_world_maps WHERE owner_hash=$1),
		(SELECT count(*) FROM world_build_models WHERE owner_hash=$1),
		EXISTS(SELECT 1 FROM personal_map_visits WHERE owner_hash=$1)
		WHERE NOT EXISTS(SELECT 1 FROM personal_map_claims WHERE legacy_owner=$1)`, legacy).Scan(&s.Map, &s.Models, &s.Visit)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !s.Map && s.Models == 0 && !s.Visit) {
		return nil, nil
	}
	return &s, err
}

func (p personalMaps) claim(w http.ResponseWriter, r *http.Request, owner []byte) {
	legacy := legacyMapOwner(r)
	if legacy == nil {
		catalogError(w, 400, "请从保存旧地图或模型的浏览器认领")
		return
	}
	ctx := r.Context()
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		mapDBError(w, err)
		return
	}
	defer tx.Rollback()
	// Claims are rare. Serialize them with map creation and parking writes so
	// that a concurrently created account primary/checkpoint always survives.
	_, err = tx.ExecContext(ctx, `LOCK TABLE personal_world_maps,personal_map_visits IN SHARE ROW EXCLUSIVE MODE`)
	if err != nil {
		mapDBError(w, err)
		return
	}
	var mapID string
	var same bool
	err = tx.QueryRowContext(ctx, `SELECT account_owner=$2,map_id FROM personal_map_claims WHERE legacy_owner=$1`, legacy, owner).Scan(&same, &mapID)
	if err == nil {
		if !same {
			catalogError(w, 409, "这些旧资料已被认领")
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"mapId": mapID})
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		mapDBError(w, err)
		return
	}
	err = tx.QueryRowContext(ctx, `UPDATE personal_world_maps SET
        owner_hash=CASE WHEN dest.has_primary THEN NULL ELSE $2::bytea END,
        secondary_owner=CASE WHEN dest.has_primary THEN $2::bytea END
        FROM (SELECT EXISTS(SELECT 1 FROM personal_world_maps WHERE owner_hash=$2) AS has_primary) dest
        WHERE owner_hash=$1 RETURNING id`, legacy, owner).Scan(&mapID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		mapDBError(w, err)
		return
	}
	models, err := tx.ExecContext(ctx, `UPDATE world_build_models SET owner_hash=$2 WHERE owner_hash=$1`, legacy, owner)
	if err != nil {
		mapDBError(w, err)
		return
	}
	var visit bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM personal_map_visits WHERE owner_hash=$1)`, legacy).Scan(&visit)
	if err != nil {
		mapDBError(w, err)
		return
	}
	count, err := models.RowsAffected()
	if err != nil {
		mapDBError(w, err)
		return
	}
	if count == 0 && !visit && mapID == "" {
		catalogError(w, 404, "此浏览器没有待认领资料")
		return
	}
	if visit {
		_, err = tx.ExecContext(ctx, `UPDATE personal_map_visits SET owner_hash=$2,lease=gen_random_uuid(),seq=0
			WHERE owner_hash=$1 AND NOT EXISTS(SELECT 1 FROM personal_map_visits WHERE owner_hash=$2)`, legacy, owner)
		if err != nil {
			mapDBError(w, err)
			return
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO personal_map_claims(legacy_owner,account_owner,map_id) VALUES($1,$2,$3)`, legacy, owner, mapID)
	if err != nil {
		mapDBError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		mapDBError(w, err)
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"mapId": mapID})
}
