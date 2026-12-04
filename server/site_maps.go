package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lib/pq"
)

// Publish an independent driving layout. The submitted ID makes a retry safe;
// membership in the source map is checked in the same statement as the copy.
func (d defaultMap) publish(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID    string
		MapID string
		Name  string
	}
	if !readWorldJSON(w, r, 2048, &input) {
		catalogError(w, 400, "地图资料无效")
		return
	}
	name := strings.TrimSpace(input.Name)
	if !worldChannelID.MatchString(input.ID) || (input.MapID != "default" && !worldChannelID.MatchString(input.MapID)) || name == "" || utf8.RuneCountInString(name) > 48 || strings.ContainsFunc(name, unicode.IsControl) {
		catalogError(w, 400, "请提供有效的地图名称与来源")
		return
	}
	var id string
	err := d.db.QueryRowContext(r.Context(), `INSERT INTO personal_world_maps(id,name,site_source,public,items,native_transforms)
        SELECT $1,$2,$3,true,s.items,s.native_transforms FROM (
        SELECT items,native_transforms FROM world_default_map WHERE singleton AND $3='default'
        UNION ALL SELECT `+visibleMapItems+`,m.native_transforms FROM personal_world_maps m
        WHERE m.id=$3 AND m.public AND m.scene_kind='drive'
        ) s ON CONFLICT (id) DO UPDATE SET id=EXCLUDED.id
        WHERE personal_world_maps.site_source=EXCLUDED.site_source AND personal_world_maps.name=EXCLUDED.name
        RETURNING id`, input.ID, name, input.MapID).Scan(&id)
	if err != nil {
		var pg *pq.Error
		if errors.As(err, &pg) && pg.Code == "23505" {
			catalogError(w, 409, "地图选择页已有同名地图")
			return
		}
		if errors.Is(err, sql.ErrNoRows) {
			catalogError(w, 404, "来源地图未公开或不可复制")
			return
		}
		mapDBError(w, err)
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"id": id, "name": name})
}
