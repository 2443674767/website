package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
)

var activeChatPlayer = redis.NewScript(`
local entry = redis.call('HGET', KEYS[1], ARGV[1])
if not entry then return false end
local clock = redis.call('TIME')
local now = clock[1] * 1000 + math.floor(clock[2] / 1000)
local player = cjson.decode(entry)
if now - player.last >= 12000 then return false end
return player.name
`)
var chatNonce = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type worldMessageInput struct {
	Nonce   string  `json:"nonce"`
	Text    *string `json:"text,omitempty"`
	Sticker *string `json:"sticker,omitempty"`
}

func (input *worldMessageInput) valid() bool {
	if !chatNonce.MatchString(input.Nonce) || (input.Text == nil) == (input.Sticker == nil) {
		return false
	}
	if input.Text != nil {
		text := strings.TrimSpace(*input.Text)
		input.Text = &text
		// Older map pages may still submit private commands through the public endpoint.
		if words := strings.Fields(text); len(words) > 0 && strings.EqualFold(words[0], "/chat") {
			return false
		}
		return text != "" && utf8.RuneCountInString(text) <= 160 && strings.IndexFunc(text, unicode.IsControl) == -1
	}
	switch *input.Sticker {
	case "wave", "boost", "bonk", "pitstop", "heart":
		return true
	}
	return false
}

func (world worldHandler) postMessage(ctx context.Context, w http.ResponseWriter, r *http.Request, id string) {
	isAssistant := r.URL.Path == "/api/world/assistant"
	var input *worldMessageInput
	if !readWorldJSON(w, r, 3072, &input) || input == nil || !input.valid() || (isAssistant && input.Text == nil) {
		http.Error(w, "invalid world message", http.StatusBadRequest)
		return
	}
	name, ok := world.chatPlayer(ctx, w, id)
	if !ok {
		return
	}
	var question string
	if isAssistant {
		question = *input.Text
		publicText := "/chat " + question
		input.Text = &publicText
		input.Nonce = "assistant:" + input.Nonce
	}
	message, created, err := world.chat.publish(ctx, id, name, input)
	if errors.Is(err, errChatLimited) {
		w.Header().Set("Retry-After", "1")
		http.Error(w, "sending too quickly", http.StatusTooManyRequests)
		return
	}
	if err != nil {
		http.Error(w, "map chat unavailable", http.StatusServiceUnavailable)
		return
	}
	if isAssistant && created {
		channel := r.URL.Query().Get("channel_id")
		if channel == "" {
			channel = publicChannelID
		}
		world.assistant.start(world.chat, message, r.Header.Get("Authorization"), channel, question)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(message)
}

func (world worldHandler) chatPlayer(ctx context.Context, w http.ResponseWriter, id string) (string, bool) {
	if world.chat == nil {
		http.Error(w, "map chat unavailable", http.StatusServiceUnavailable)
		return "", false
	}
	name, err := activeChatPlayer.Run(ctx, world.redis, []string{world.key}, id).Text()
	if errors.Is(err, redis.Nil) {
		http.Error(w, "join the shared map first", http.StatusConflict)
		return "", false
	}
	if err != nil {
		http.Error(w, "shared map unavailable", http.StatusServiceUnavailable)
		return "", false
	}
	return name, true
}

func (world worldHandler) getMessages(ctx context.Context, w http.ResponseWriter, r *http.Request, id string) {
	before := r.URL.Query().Get("before")
	if before != "" && (!streamID.MatchString(before) || parseChatPosition(before) == (chatPosition{})) {
		http.Error(w, "invalid history cursor", http.StatusBadRequest)
		return
	}
	if _, ok := world.chatPlayer(ctx, w, id); !ok {
		return
	}
	rows, err := world.chat.read(ctx, chatPosition{}, parseChatPosition(before), chatHistoryPageSize+1, true)
	if err != nil {
		http.Error(w, "map chat unavailable", http.StatusServiceUnavailable)
		return
	}
	hasMore := len(rows) > chatHistoryPageSize
	if hasMore {
		rows = rows[1:]
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(struct {
		Messages   []worldChatMessage `json:"messages"`
		HasMore    bool               `json:"hasMore"`
		ServerTime int64              `json:"serverTime"`
	}{rows, hasMore, time.Now().UnixMilli()})
}
