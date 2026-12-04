package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const personalMapDDL = `
CREATE TABLE IF NOT EXISTS personal_world_maps (
	id text PRIMARY KEY,
	owner_hash bytea UNIQUE,
	name text NOT NULL DEFAULT '我的地图',
	public boolean NOT NULL DEFAULT false,
	revision bigint NOT NULL DEFAULT 0,
	items jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(items)='array'),
	created_at timestamptz NOT NULL DEFAULT now()
);
-- Keep the original unique key for primary maps so older releases can still
-- create maps during a rolling deployment. Additional claimed maps have a
-- separate owner in the same account namespace.
ALTER TABLE personal_world_maps ALTER COLUMN owner_hash DROP NOT NULL;
ALTER TABLE personal_world_maps ADD COLUMN IF NOT EXISTS secondary_owner bytea;
ALTER TABLE personal_world_maps ADD COLUMN IF NOT EXISTS scene_kind text NOT NULL DEFAULT 'drive';
ALTER TABLE personal_world_maps ADD COLUMN IF NOT EXISTS site_source text;
CREATE UNIQUE INDEX IF NOT EXISTS world_site_map_names ON personal_world_maps(name) WHERE site_source IS NOT NULL AND public;
INSERT INTO personal_world_maps(id,name,public,site_source,scene_kind)
    VALUES('00000000000000000000000000009701','群岛飞行场',true,'builtin','flight') ON CONFLICT(id) DO NOTHING;
CREATE TABLE IF NOT EXISTS personal_map_claims (
 legacy_owner bytea PRIMARY KEY, account_owner bytea NOT NULL, map_id text NOT NULL
);
CREATE INDEX IF NOT EXISTS personal_world_maps_directory ON personal_world_maps(created_at DESC, id) WHERE public;
`

const personalMapColumns = "id,name,public,COALESCE(COALESCE(secondary_owner,owner_hash)=$1,false),revision,scene_kind,(site_source IS NOT NULL)"

type personalMapSummary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Public    bool   `json:"public"`
	Owned     bool   `json:"owned"`
	Revision  int64  `json:"revision"`
	SceneKind string `json:"sceneKind"`
	SiteMap   bool   `json:"siteMap"`
}

func (m *personalMapSummary) scan(row interface{ Scan(...any) error }, extra ...any) error {
	return row.Scan(append([]any{&m.ID, &m.Name, &m.Public, &m.Owned, &m.Revision, &m.SceneKind, &m.SiteMap}, extra...)...)
}

func mapDBError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		catalogError(w, http.StatusNotFound, "找不到这张地图")
		return
	}
	catalogError(w, http.StatusServiceUnavailable, "地图暂时无法访问，请稍后重试")
}

type personalMaps struct{ db *sql.DB }

func (p personalMaps) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	read := r.Method == http.MethodGet || r.Method == http.MethodHead
	if !read && (r.Header.Get("Sec-Fetch-Site") == "cross-site" || (r.Header.Get("Origin") != "" && !worldSocketOrigin(r))) {
		catalogError(w, http.StatusForbidden, "请在本站操作地图")
		return
	}
	id := r.PathValue("id")
	account, ok := requestMapAccount(w, r, !read)
	if !ok {
		return
	}
	owner := account.owner()
	if r.Pattern == "POST /api/world/maps/claim" {
		p.claim(w, r, owner)
		return
	}
	switch {
	case r.Method == http.MethodPost:
		var key [16]byte
		if _, err := rand.Read(key[:]); err != nil {
			mapDBError(w, err)
			return
		}
		var m personalMapSummary
		// The unique owner constraint serializes simultaneous first visits.
		err := m.scan(p.db.QueryRowContext(r.Context(), `INSERT INTO personal_world_maps(id,owner_hash) VALUES ($2,$1)
			ON CONFLICT(owner_hash) DO UPDATE SET owner_hash=EXCLUDED.owner_hash RETURNING `+personalMapColumns, owner, hex.EncodeToString(key[:])))
		if err != nil {
			mapDBError(w, err)
			return
		}
		json.NewEncoder(w).Encode(m)
	case r.Method == http.MethodPut:
		p.saveLayout(w, r, owner, id)
	case r.Method == http.MethodPatch:
		var change struct {
			Name   *string `json:"name"`
			Public *bool   `json:"public"`
		}
		if !readWorldJSON(w, r, 2048, &change) || (change.Name == nil && change.Public == nil) {
			catalogError(w, 400, "请指定地图名称或是否公开")
			return
		}
		if change.Name != nil {
			name := strings.TrimSpace(*change.Name)
			if name == "" || utf8.RuneCountInString(name) > 48 || strings.ContainsFunc(name, unicode.IsControl) {
				catalogError(w, 400, "地图名称须为 1 至 48 个可显示字符")
				return
			}
			change.Name = &name
		}
		var m personalMapSummary
		err := m.scan(p.db.QueryRowContext(r.Context(), `UPDATE personal_world_maps SET name=COALESCE($3,name),public=COALESCE($4,public)
			WHERE id=$2 AND COALESCE(secondary_owner,owner_hash)=$1 RETURNING `+personalMapColumns, owner, id, change.Name, change.Public))
		if err != nil {
			mapDBError(w, err)
			return
		}
		json.NewEncoder(w).Encode(m)
	case id == "":
		p.directory(w, r.Context(), account, legacyMapOwner(r))
	default:
		var detail struct {
			personalMapSummary
			Items            json.RawMessage `json:"items"`
			NativeTransforms nativeMapLayout `json:"nativeTransforms"`
			ChangedNativeIDs []string        `json:"changedNativeIds"`
		}
		// Keep the original layout for its owner. Visitors see only placements whose
		// model still grants access through this map or the public catalog.
		err := detail.scan(p.db.QueryRowContext(r.Context(), `SELECT `+personalMapColumns+`,
			CASE WHEN COALESCE(m.secondary_owner,m.owner_hash)=$1 THEN items ELSE `+visibleMapItems+` END, native_transforms FROM personal_world_maps m WHERE id=$2 AND (public OR COALESCE(secondary_owner,owner_hash)=$1)`, owner, id), &detail.Items, &detail.NativeTransforms)
		if err != nil {
			mapDBError(w, err)
			return
		}
		detail.ChangedNativeIDs = detail.NativeTransforms.changedIDs()
		json.NewEncoder(w).Encode(detail)
	}
}

func (p personalMaps) directory(w http.ResponseWriter, ctx context.Context, account *mapAccount, legacy []byte) {
	owner := account.owner()
	rows, err := p.db.QueryContext(ctx, `SELECT `+personalMapColumns+`,secondary_owner IS NULL FROM personal_world_maps WHERE public OR COALESCE(secondary_owner,owner_hash)=$1 ORDER BY created_at DESC,id`, owner)
	if err != nil {
		mapDBError(w, err)
		return
	}
	defer rows.Close()
	var mine *personalMapSummary
	public := []personalMapSummary{}
	sites := []personalMapSummary{}
	owned := []personalMapSummary{}
	for rows.Next() {
		var m personalMapSummary
		var primary bool
		if err := m.scan(rows, &primary); err != nil {
			mapDBError(w, err)
			return
		}
		if m.Owned {
			owned = append(owned, m)
			if primary {
				mine = &m
			}
		}
		if m.SiteMap && m.Public {
			sites = append(sites, m)
		} else if m.Public {
			public = append(public, m)
		}
	}
	if err := rows.Err(); err != nil {
		mapDBError(w, err)
		return
	}
	visit, err := readMapVisit(ctx, p.db, owner)
	if err != nil {
		mapDBError(w, err)
		return
	}
	pending, err := legacyMapAssets(ctx, p.db, legacy)
	if err != nil {
		mapDBError(w, err)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"maps": public, "siteMaps": sites, "ownedMaps": owned, "account": account, "legacy": pending, "mine": mine, "visit": visit})
}

// A pointer per coordinate distinguishes an actual zero from JSON null.
type personalMapItem struct {
	ID       string     `json:"id"`
	ModelID  string     `json:"modelId"`
	Name     string     `json:"name,omitempty"`
	Position []*float64 `json:"position"`
	Rotation []*float64 `json:"rotation"`
	Scale    []*float64 `json:"scale"`
	Fixed    *bool      `json:"fixed"`
}

var mapItemID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func validMapItems(items []personalMapItem) bool {
	if items == nil || len(items) > 4096 {
		return false
	}
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if !mapItemID.MatchString(item.ID) || !mapItemID.MatchString(item.ModelID) || seen[item.ID] || item.Fixed == nil ||
			utf8.RuneCountInString(item.Name) > 48 || strings.ContainsFunc(item.Name, unicode.IsControl) {
			return false
		}
		seen[item.ID] = true
		if !validTransformVectors(item.Position, item.Rotation, item.Scale) {
			return false
		}
	}
	return true
}

func (p personalMaps) saveLayout(w http.ResponseWriter, r *http.Request, owner []byte, id string) {
	edit, ok := readMapLayout(w, r, false)
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		mapDBError(w, err)
		return
	}
	defer tx.Rollback()
	var m personalMapSummary
	err = m.scan(tx.QueryRowContext(ctx, `SELECT `+personalMapColumns+` FROM personal_world_maps WHERE id=$2 AND COALESCE(secondary_owner,owner_hash)=$1 FOR UPDATE`, owner, id))
	if err != nil {
		mapDBError(w, err)
		return
	}
	if m.Revision != *edit.Revision {
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]any{"error": "地图已在其他页面更新，请重新载入", "revision": m.Revision})
		return
	}
	// A revoked model may survive an unrelated edit only as the exact saved
	// placement. It can never be introduced into another map via a scoped URL.
	var denied bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM jsonb_array_elements($3::jsonb) AS incoming(item)
		WHERE NOT EXISTS (SELECT 1 FROM world_build_models b WHERE b.id=incoming.item->>'modelId' AND (b.public OR b.owner_hash=$1))
		AND NOT EXISTS (SELECT 1 FROM personal_world_maps m, jsonb_array_elements(m.items) AS prior(item)
			WHERE m.id=$2 AND prior.item=incoming.item)
	)`, owner, id, edit.itemJSON).Scan(&denied)
	if err != nil {
		mapDBError(w, err)
		return
	}
	if denied {
		catalogError(w, 403, "布局含有无法使用的模型")
		return
	}
	err = m.scan(tx.QueryRowContext(ctx, `UPDATE personal_world_maps SET items=$3::jsonb,native_transforms=COALESCE($4::jsonb,native_transforms),revision=revision+1
		WHERE id=$2 AND COALESCE(secondary_owner,owner_hash)=$1 RETURNING `+personalMapColumns, owner, id, edit.itemJSON, edit.nativeJSON))
	if err != nil {
		mapDBError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		mapDBError(w, err)
		return
	}
	json.NewEncoder(w).Encode(m)
}
