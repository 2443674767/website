package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const personalMapDDL = `
CREATE TABLE IF NOT EXISTS personal_world_maps (
	id text PRIMARY KEY,
	owner_hash bytea NOT NULL UNIQUE,
	name text NOT NULL DEFAULT '我的地图',
	public boolean NOT NULL DEFAULT false,
	revision bigint NOT NULL DEFAULT 0,
	items jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(items)='array'),
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS personal_world_maps_directory ON personal_world_maps(created_at DESC, id) WHERE public;
`

const personalMapColumns = "id,name,public,COALESCE(owner_hash=$1,false),revision"

type personalMapSummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Public   bool   `json:"public"`
	Owned    bool   `json:"owned"`
	Revision int64  `json:"revision"`
}

func (m *personalMapSummary) scan(row interface{ Scan(...any) error }, extra ...any) error {
	return row.Scan(append([]any{&m.ID, &m.Name, &m.Public, &m.Owned, &m.Revision}, extra...)...)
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
	owner := buildModelOwner(w, r, read && id == "")
	if !read && owner == nil {
		catalogError(w, http.StatusPreconditionRequired, "请允许本站 Cookie 并刷新地图列表")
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
			WHERE id=$2 AND owner_hash=$1 RETURNING `+personalMapColumns, owner, id, change.Name, change.Public))
		if err != nil {
			mapDBError(w, err)
			return
		}
		json.NewEncoder(w).Encode(m)
	case id == "":
		p.directory(w, r.Context(), owner)
	default:
		var detail struct {
			personalMapSummary
			Items json.RawMessage `json:"items"`
		}
		// Keep the original layout for its owner. Visitors see only placements whose
		// model still grants access through this map or the public catalog.
		err := detail.scan(p.db.QueryRowContext(r.Context(), `SELECT `+personalMapColumns+`,
			CASE WHEN m.owner_hash=$1 THEN items ELSE COALESCE((
				SELECT jsonb_agg(i.item ORDER BY i.n) FROM jsonb_array_elements(m.items) WITH ORDINALITY AS i(item,n)
				JOIN world_build_models b ON b.id=i.item->>'modelId'
				WHERE b.public OR b.owner_hash=m.owner_hash
			),'[]'::jsonb) END FROM personal_world_maps m WHERE id=$2 AND (public OR owner_hash=$1)`, owner, id), &detail.Items)
		if err != nil {
			mapDBError(w, err)
			return
		}
		json.NewEncoder(w).Encode(detail)
	}
}

func (p personalMaps) directory(w http.ResponseWriter, ctx context.Context, owner []byte) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+personalMapColumns+` FROM personal_world_maps WHERE public OR owner_hash=$1 ORDER BY created_at DESC,id`, owner)
	if err != nil {
		mapDBError(w, err)
		return
	}
	defer rows.Close()
	var mine *personalMapSummary
	public := []personalMapSummary{}
	for rows.Next() {
		var m personalMapSummary
		if err := m.scan(rows); err != nil {
			mapDBError(w, err)
			return
		}
		if m.Owned {
			mine = &m
		}
		if m.Public {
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
	json.NewEncoder(w).Encode(map[string]any{"maps": public, "mine": mine, "visit": visit})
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
		for _, vec := range [][]*float64{item.Position, item.Rotation, item.Scale} {
			if len(vec) != 3 {
				return false
			}
			for _, n := range vec {
				if n == nil || math.Abs(*n) > 1e7 {
					return false
				}
			}
		}
		for _, n := range item.Scale {
			if *n <= 0 {
				return false
			}
		}
	}
	return true
}

func (p personalMaps) saveLayout(w http.ResponseWriter, r *http.Request, owner []byte, id string) {
	var edit struct {
		Revision *int64            `json:"revision"`
		Items    []personalMapItem `json:"items"`
	}
	if !readWorldJSON(w, r, 4<<20, &edit) || edit.Revision == nil || *edit.Revision < 0 || !validMapItems(edit.Items) {
		catalogError(w, 400, "请提供有效的布局版本和模型摆放数据（最多 4096 件）")
		return
	}
	payload, err := json.Marshal(edit.Items)
	if err != nil {
		catalogError(w, 400, "模型摆放数据无效")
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
	err = m.scan(tx.QueryRowContext(ctx, `SELECT `+personalMapColumns+` FROM personal_world_maps WHERE id=$2 AND owner_hash=$1 FOR UPDATE`, owner, id))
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
	)`, owner, id, string(payload)).Scan(&denied)
	if err != nil {
		mapDBError(w, err)
		return
	}
	if denied {
		catalogError(w, 403, "布局含有无法使用的模型")
		return
	}
	err = m.scan(tx.QueryRowContext(ctx, `UPDATE personal_world_maps SET items=$3::jsonb,revision=revision+1
		WHERE id=$2 AND owner_hash=$1 RETURNING `+personalMapColumns, owner, id, string(payload)))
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
