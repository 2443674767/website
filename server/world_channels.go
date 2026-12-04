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
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	publicChannelID   = "public"
	publicChannelName = "公共频道"
	maxCachedChannels = 32
)

var worldChannelID = regexp.MustCompile(`^[0-9a-f]{32}$`)

type worldChannel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type cachedWorldChannel struct {
	handler worldHandler
	used    time.Time
}

type worldChannels struct {
	db   *sql.DB
	room string
	mu   sync.Mutex
	byID map[string]cachedWorldChannel
}

func (channels *worldChannels) list(ctx context.Context, w http.ResponseWriter) {
	rows, err := channels.db.QueryContext(ctx, `SELECT id,name FROM personal_hub_map_channels WHERE world=$1 ORDER BY created_at,id`, channels.room)
	if err != nil {
		http.Error(w, "暂时无法读取频道列表", http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	result := []worldChannel{{publicChannelID, publicChannelName}}
	for rows.Next() {
		var channel worldChannel
		if err := rows.Scan(&channel.ID, &channel.Name); err != nil {
			http.Error(w, "暂时无法读取频道列表", http.StatusServiceUnavailable)
			return
		}
		result = append(result, channel)
	}
	if rows.Err() != nil {
		http.Error(w, "暂时无法读取频道列表", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(result)
}

func (channels *worldChannels) create(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name string `json:"name"`
	}
	if !readWorldJSON(w, r, 1024, &input) {
		http.Error(w, "请输入频道名称", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 32 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		http.Error(w, "频道名称须为 1 至 32 个字符，且不能含控制字符", http.StatusBadRequest)
		return
	}
	if name == publicChannelName {
		http.Error(w, "频道名称已存在", http.StatusConflict)
		return
	}
	var raw [16]byte
	rand.Read(raw[:])
	channel := worldChannel{hex.EncodeToString(raw[:]), name}
	err := channels.db.QueryRowContext(ctx, `INSERT INTO personal_hub_map_channels(world,id,name)
		VALUES($1,$2,$3) ON CONFLICT (world,lower(name)) DO NOTHING RETURNING id`, channels.room, channel.ID, name).Scan(&channel.ID)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "频道名称已存在", http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, "暂时无法创建频道", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(channel)
}

// Channel IDs are permanent. Cache only confirmed directory entries so movement
// normally needs no database lookup. Eviction drops snapshots and the chat tail
// together; in-flight requests may safely finish using the old immutable scope.
func (channels *worldChannels) lookup(ctx context.Context, base worldHandler, id string) (worldHandler, error) {
	key := channels.room + ":channel:" + id
	channels.mu.Lock()
	entry, ok := channels.byID[key]
	if ok {
		entry.used = time.Now()
		channels.byID[key] = entry
	}
	channels.mu.Unlock()
	if ok {
		return entry.handler, nil
	}
	var exists bool
	if err := channels.db.QueryRowContext(ctx, `SELECT true FROM personal_hub_map_channels WHERE world=$1 AND id=$2`, channels.room, id).Scan(&exists); err != nil {
		return worldHandler{}, err
	}

	return channels.cachedRoom(base, key), nil
}

func (channels *worldChannels) cachedRoom(base worldHandler, room string) worldHandler {
	channels.mu.Lock()
	defer channels.mu.Unlock()
	if entry, ok := channels.byID[room]; ok {
		entry.used = time.Now()
		channels.byID[room] = entry
		return entry.handler
	}
	if len(channels.byID) >= maxCachedChannels {
		var oldestID string
		var oldest time.Time
		for key, item := range channels.byID {
			if oldestID == "" || item.used.Before(oldest) {
				oldestID, oldest = key, item.used
			}
		}
		delete(channels.byID, oldestID)
	}
	base.key = room
	base.snapshots = &worldSnapshots{}
	base.chat = &worldChatArchive{db: channels.db, room: base.key}
	channels.byID[room] = cachedWorldChannel{base, time.Now()}
	return base
}
