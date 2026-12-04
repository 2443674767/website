package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
)

// One checkpoint per visitor. A newer page takes over the lease so a pending
// pagehide request from the old map cannot move the visitor back there.
const personalMapVisitDDL = `
CREATE TABLE IF NOT EXISTS personal_map_visits (
    owner_hash bytea PRIMARY KEY,
    map_id text NOT NULL,
    position jsonb NOT NULL,
    quaternion jsonb NOT NULL,
    lease uuid NOT NULL,
    seq bigint NOT NULL
);`

type mapVisit struct {
	MapID      string    `json:"mapId"`
	Position   []float64 `json:"position"`
	Quaternion []float64 `json:"quaternion"`
}

func readMapVisit(ctx context.Context, db *sql.DB, owner []byte) (*mapVisit, error) {
	var v mapVisit
	var pos, rot []byte
	err := db.QueryRowContext(ctx, `SELECT v.map_id,v.position,v.quaternion
        FROM personal_map_visits v WHERE v.owner_hash=$1 AND (v.map_id='default' OR EXISTS
        (SELECT 1 FROM personal_world_maps m WHERE m.id=v.map_id AND (m.public OR COALESCE(m.secondary_owner,m.owner_hash)=$1)))`, owner).Scan(&v.MapID, &pos, &rot)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(pos, &v.Position); err != nil {
		return nil, err
	}
	if err = json.Unmarshal(rot, &v.Quaternion); err != nil {
		return nil, err
	}
	return &v, nil
}

var visitLeaseID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func personalMapVisitHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Vary", "Cookie")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" || (r.Header.Get("Origin") != "" && !worldSocketOrigin(r)) {
			catalogError(w, 403, "请在本站保存停车位置")
			return
		}
		account, ok := requestMapAccount(w, r, true)
		if !ok {
			return
		}
		if expected := r.Header.Get("X-Map-Account"); expected != "" && expected != account.ID {
			catalogError(w, 409, "登录账号已切换，请重新选择地图")
			return
		}
		owner := account.owner()
		var input struct {
			mapVisit
			Lease string `json:"lease"`
			Seq   int64  `json:"seq"`
		}
		if !readWorldJSON(w, r, 2048, &input) || (input.MapID != "default" && !worldChannelID.MatchString(input.MapID)) ||
			len(input.Position) != 3 || len(input.Quaternion) != 4 || input.Seq < 0 ||
			(input.Lease == "" && input.Seq != 0) || (input.Lease != "" && (!visitLeaseID.MatchString(input.Lease) || input.Seq == 0)) {
			catalogError(w, 400, "停车记录无效")
			return
		}
		frame := worldInput{Pose: append(append([]float64{}, input.Position...), input.Quaternion...)}
		if !frame.valid() {
			catalogError(w, 400, "停车位置或朝向无效")
			return
		}
		ctx := r.Context()
		if input.MapID != "default" {
			var allowed bool
			err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM personal_world_maps WHERE id=$1 AND (public OR COALESCE(secondary_owner,owner_hash)=$2))`, input.MapID, owner).Scan(&allowed)
			if err != nil {
				catalogError(w, 503, "暂时无法读取地图")
				return
			}
			if !allowed {
				catalogError(w, 404, "地图已关闭或不存在")
				return
			}
		}
		pos, _ := json.Marshal(frame.Pose[:3])
		rot, _ := json.Marshal(frame.Pose[3:])
		var lease string
		var err error
		if input.Lease == "" {
			err = db.QueryRowContext(ctx, `INSERT INTO personal_map_visits(owner_hash,map_id,position,quaternion,lease,seq)
                VALUES($1,$2,$3,$4,gen_random_uuid(),0) ON CONFLICT(owner_hash) DO UPDATE SET
                map_id=EXCLUDED.map_id,position=EXCLUDED.position,quaternion=EXCLUDED.quaternion,lease=EXCLUDED.lease,seq=0
                RETURNING lease::text`, owner, input.MapID, string(pos), string(rot)).Scan(&lease)
		} else {
			err = db.QueryRowContext(ctx, `UPDATE personal_map_visits SET position=$3,quaternion=$4,seq=$5
                WHERE owner_hash=$1 AND map_id=$2 AND seq<$5 AND lease=$6::uuid RETURNING lease::text`, owner, input.MapID, string(pos), string(rot), input.Seq, input.Lease).Scan(&lease)
		}
		if errors.Is(err, sql.ErrNoRows) {
			catalogError(w, 409, "已有较新的停车记录")
			return
		}
		if err != nil {
			catalogError(w, 503, "暂时无法保存停车位置")
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"lease": lease})
	}
}
