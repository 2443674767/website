package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"
)

type adminMapMessage struct {
	worldChatMessage
	ChannelID   string `json:"channel_id"`
	ChannelName string `json:"channel_name"`
}

func (world worldHandler) adminMessages(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token := os.Getenv("AI_CONTROL_TOKEN")
	if token == "" || strings.TrimSpace(r.Header.Get("X-Site-Admin")) == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
		http.Error(w, "仅站长可查看地图记录", http.StatusForbidden)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	var pos chatPosition
	var channel string
	if before := r.URL.Query().Get("before"); before != "" {
		raw, err := base64.RawURLEncoding.DecodeString(before)
		id, ch, ok := strings.Cut(string(raw), "/")
		if err != nil || !ok || !streamID.MatchString(id) || (ch != publicChannelID && !worldChannelID.MatchString(ch)) {
			http.Error(w, "无效的记录游标", http.StatusBadRequest)
			return
		}
		pos, channel = parseChatPosition(id), ch
	}
	rows, err := world.chat.db.QueryContext(ctx, `WITH channels AS (
        SELECT $1::text AS room, $2::text AS id, $3::text AS name
        UNION ALL SELECT world||':channel:'||id,id,name FROM personal_hub_map_channels WHERE world=$1
    )
    SELECT m.ms,m.seq,m.player,m.name,m.body,m.sticker,c.id,c.name
    FROM channels c JOIN personal_hub_map_chat_archive m ON m.room=c.room
    WHERE ($6='' OR (m.ms,m.seq,c.id)<($4,$5,$6))
    ORDER BY m.ms DESC,m.seq DESC,c.id DESC LIMIT $7`, world.key, publicChannelID, publicChannelName, pos.ms, pos.seq, channel, chatHistoryPageSize+1)
	if err != nil {
		http.Error(w, "暂时无法读取地图记录", http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	items := make([]adminMapMessage, 0, chatHistoryPageSize)
	for rows.Next() {
		var item adminMapMessage
		if err := rows.Scan(&item.Time, &item.pos.seq, &item.PlayerID, &item.Name, &item.Text, &item.Sticker, &item.ChannelID, &item.ChannelName); err != nil {
			http.Error(w, "暂时无法读取地图记录", http.StatusServiceUnavailable)
			return
		}
		item.pos.ms = item.Time
		item.ID = item.pos.String()
		items = append(items, item)
	}
	if rows.Err() != nil {
		http.Error(w, "暂时无法读取地图记录", http.StatusServiceUnavailable)
		return
	}
	var next string
	if len(items) > chatHistoryPageSize {
		items = items[:chatHistoryPageSize]
		last := items[len(items)-1]
		next = base64.RawURLEncoding.EncodeToString([]byte(last.ID + "/" + last.ChannelID))
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(struct {
		Items []adminMapMessage `json:"items"`
		Next  string            `json:"next"`
	}{items, next})
}
