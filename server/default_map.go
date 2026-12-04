package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"strings"
)

// Built-in scenery exists in all maps. Only overrides need persistent rows.
const defaultMapDDL = `
ALTER TABLE personal_world_maps ADD COLUMN IF NOT EXISTS native_transforms jsonb NOT NULL DEFAULT '[]'
    CHECK(jsonb_typeof(native_transforms)='array');
CREATE TABLE IF NOT EXISTS world_default_map (
    singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
    revision bigint NOT NULL DEFAULT 0,
    generation bigint NOT NULL DEFAULT 0,
    items jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(items)='array'),
    native_transforms jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(native_transforms)='array')
);
INSERT INTO world_default_map(singleton) VALUES(true) ON CONFLICT DO NOTHING;
`

// Both visitors and the administrator copying a public map see precisely this subset.
const visibleMapItems = `COALESCE((
    SELECT jsonb_agg(i.item ORDER BY i.n) FROM jsonb_array_elements(m.items) WITH ORDINALITY AS i(item,n)
    JOIN world_build_models b ON b.id=i.item->>'modelId'
    WHERE m.site_source IS NOT NULL OR b.public OR b.owner_hash=COALESCE(m.secondary_owner,m.owner_hash)
),'[]'::jsonb)`

type nativeTransform struct {
	ID       string     `json:"id"`
	Position []*float64 `json:"position"`
	Rotation []*float64 `json:"rotation"`
	Scale    []*float64 `json:"scale"`
}

func validTransformVectors(position, rotation, scale []*float64) bool {
	for _, vec := range [][]*float64{position, rotation, scale} {
		if len(vec) != 3 {
			return false
		}
		for _, n := range vec {
			if n == nil || math.Abs(*n) > 1e7 {
				return false
			}
		}
	}
	return *scale[0] > 0 && *scale[1] > 0 && *scale[2] > 0
}

type mapLayoutEdit struct {
	Revision         *int64            `json:"revision"`
	Items            []personalMapItem `json:"items"`
	NativeTransforms []nativeTransform `json:"nativeTransforms"`
	itemJSON         string
	nativeJSON       *string
}

func readMapLayout(w http.ResponseWriter, r *http.Request, requireNative bool) (mapLayoutEdit, bool) {
	var edit mapLayoutEdit
	if !readWorldJSON(w, r, 4<<20, &edit) || edit.Revision == nil || *edit.Revision < 0 || !validMapItems(edit.Items) || requireNative && edit.NativeTransforms == nil {
		catalogError(w, 400, "请提供有效的布局版本和模型摆放数据（每类最多 4096 件）")
		return edit, false
	}
	if !validNativeTransforms(edit.NativeTransforms) {
		catalogError(w, 400, "原有模型的编号或摆放数据无效")
		return edit, false
	}
	items, _ := json.Marshal(edit.Items)
	edit.itemJSON = string(items)
	if edit.NativeTransforms != nil {
		native, _ := json.Marshal(edit.NativeTransforms)
		encoded := string(native)
		edit.nativeJSON = &encoded
	}
	return edit, true
}

type defaultMapDetail struct {
	personalMapSummary
	Generation       int64           `json:"generation"`
	Items            json.RawMessage `json:"items"`
	NativeTransforms nativeMapLayout `json:"nativeTransforms"`
	ChangedNativeIDs []string        `json:"changedNativeIds"`
}

type defaultMap struct{ db *sql.DB }

func registerDefaultMap(mux *http.ServeMux, db *sql.DB) {
	d := defaultMap{db: db}
	mux.Handle("GET /api/world/maps/default", d)
	mux.Handle("POST /internal/ai/default-map/copy", d)
	mux.Handle("POST /internal/ai/default-map/publish", d)
	mux.Handle("PUT /internal/ai/default-map/layout", d)
}

func (d defaultMap) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	result := defaultMapDetail{personalMapSummary: personalMapSummary{ID: "default", Name: "默认地图", Public: true}}
	fields := []any{&result.Revision, &result.Generation, &result.Items, &result.NativeTransforms}
	const columns = "revision,generation,items,native_transforms"
	ctx := r.Context()
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		if err := d.db.QueryRowContext(ctx, `SELECT `+columns+` FROM world_default_map WHERE singleton`).Scan(fields...); err != nil {
			mapDBError(w, err)
			return
		}
		result.ChangedNativeIDs = result.NativeTransforms.changedIDs()
		json.NewEncoder(w).Encode(result)
		return
	}
	token := os.Getenv("AI_CONTROL_TOKEN")
	if token == "" || strings.TrimSpace(r.Header.Get("X-Site-Admin")) == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
		catalogError(w, 403, "请先登录站长后台")
		return
	}
	if r.URL.Path == "/internal/ai/default-map/publish" {
		d.publish(w, r)
		return
	}
	var revision int64
	var sourceID string
	var edit mapLayoutEdit
	var owner []byte
	if r.Method == http.MethodPost {
		var input struct {
			MapID    string `json:"mapId"`
			Revision *int64 `json:"revision"`
		}
		if !readWorldJSON(w, r, 2048, &input) || !worldChannelID.MatchString(input.MapID) || input.Revision == nil || *input.Revision < 0 {
			catalogError(w, 400, "请指定公开地图及当前默认地图版本")
			return
		}
		sourceID, revision = input.MapID, *input.Revision
	} else {
		var ok bool
		edit, ok = readMapLayout(w, r, true)
		if !ok {
			return
		}
		revision = *edit.Revision
		account, err := resolveMapAccount(r)
		if err != nil {
			mapDBError(w, err)
			return
		}
		owner = account.owner()
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		mapDBError(w, err)
		return
	}
	defer tx.Rollback()
	var current int64
	if err := tx.QueryRowContext(ctx, `SELECT revision FROM world_default_map WHERE singleton FOR UPDATE`).Scan(&current); err != nil {
		mapDBError(w, err)
		return
	}
	if revision != current {
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]any{"error": "默认地图已更新，请重新载入", "revision": current})
		return
	}
	if sourceID != "" {
		// The source layout and its current publication grants come from the same
		// statement snapshot. Once copied, neither participates in default reads.
		err = tx.QueryRowContext(ctx, `UPDATE world_default_map d SET items=`+visibleMapItems+`,
            native_transforms=m.native_transforms,revision=d.revision+1,generation=d.generation+1
            FROM personal_world_maps m WHERE d.singleton AND m.id=$1 AND m.public AND m.scene_kind='drive'
            RETURNING d.revision,d.generation,d.items,d.native_transforms`, sourceID).Scan(fields...)
	} else {
		// Only existing default grants, public models, and the current account's
		// own models may become placements. Never grant private models by ID alone.
		var denied bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(
            SELECT 1 FROM jsonb_array_elements($1::jsonb) AS incoming(item)
            WHERE NOT EXISTS (
                SELECT 1 FROM world_build_models b, world_default_map d WHERE b.id=incoming.item->>'modelId'
                AND (b.public OR b.owner_hash=$2 OR d.items @> jsonb_build_array(jsonb_build_object('modelId',b.id)))
            )
        )`, edit.itemJSON, owner).Scan(&denied)
		if err == nil && denied {
			catalogError(w, 403, "布局含有无法使用的模型")
			return
		}
		if err == nil {
			err = tx.QueryRowContext(ctx, `UPDATE world_default_map SET items=$1::jsonb,native_transforms=$2::jsonb,
                revision=revision+1 WHERE singleton RETURNING `+columns, edit.itemJSON, edit.nativeJSON).Scan(fields...)
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		mapDBError(w, err)
		return
	}
	result.ChangedNativeIDs = result.NativeTransforms.changedIDs()
	json.NewEncoder(w).Encode(result)
}
