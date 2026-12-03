package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	mapAssistantID      = "map-assistant"
	mapAssistantFailure = "小助理暂时没能回答，请稍后再试。"
	mapAssistantTimeout = 130 * time.Second
)

type mapAssistant struct {
	endpoint string
	slots    chan struct{}
}

var mapAssistantHTTP = &http.Client{
	Timeout:       mapAssistantTimeout,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (assistant *mapAssistant) start(archive *worldChatArchive, message worldChatMessage, authorization, channel, question string) {
	select {
	case assistant.slots <- struct{}{}:
		go func() {
			defer func() { <-assistant.slots }()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			history, err := archive.assistantMemory(ctx, question, parseChatPosition(message.ID))
			cancel()
			var answer string
			if err == nil {
				answer, err = assistant.answer(authorization, channel, question, history)
			}
			if err != nil {
				answer = mapAssistantFailure
			}
			archive.assistantReply(context.Background(), message, answer, err == nil)
		}()
	default:
		archive.assistantReply(context.Background(), message, mapAssistantBusy, false)
	}
}

func (assistant *mapAssistant) answer(authorization, channel, question string, history []mapMemoryPair) (string, error) {
	endpoint, err := url.Parse(assistant.endpoint)
	if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.Host == "" {
		return "", errors.New("map assistant unavailable")
	}
	query := endpoint.Query()
	query.Set("channel_id", channel)
	endpoint.RawQuery = query.Encode()
	// Only the authenticated room archive supplies model history.
	body, err := json.Marshal(struct {
		Question string          `json:"question"`
		History  []mapMemoryPair `json:"history,omitempty"`
	}{question, history})
	if err != nil {
		return "", err
	}
	r, err := http.NewRequest(http.MethodPost, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	r.Header.Set("Authorization", authorization)
	r.Header.Set("X-AI-Control-Token", os.Getenv("AI_CONTROL_TOKEN"))
	r.Header.Set("Content-Type", "application/json")
	res, err := mapAssistantHTTP.Do(r)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", errors.New("map assistant request failed")
	}
	// Bound the JSON envelope as well as the decoded model response.
	const maxWireBytes = 160 * 1024
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxWireBytes+1))
	if err != nil || len(raw) > maxWireBytes {
		return "", errors.New("invalid map assistant response")
	}
	var output struct {
		Answer string `json:"answer"`
	}
	if json.Unmarshal(raw, &output) != nil || len(output.Answer) > 24*1024 || strings.ContainsRune(output.Answer, 0) {
		return "", errors.New("invalid map assistant answer")
	}
	answer := strings.TrimSpace(output.Answer)
	if answer == "" {
		return "", errors.New("empty map assistant answer")
	}
	return answer, nil
}

func (a *worldChatArchive) assistantReply(ctx context.Context, question worldChatMessage, answer string, remember bool) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	text := "@" + question.Name + " " + answer
	_, _, err := a.publish(ctx, mapAssistantID, "源大侠的小助理", &worldMessageInput{Nonce: question.ID, Text: &text, rememberReply: remember})
	if err != nil {
		log.Printf("publish map assistant reply for %s: %v", question.ID, err)
	}
	return err
}

// Bearer tokens exist only in memory. If the worker was stopped after accepting
// a question, publish feedback once the longest permissible request has expired.
func recoverMapAssistantReplies(ctx context.Context, db *sql.DB, room string) error {
	now := time.Now()
	rows, err := db.QueryContext(ctx, `SELECT q.room,q.ms::text || '-' || q.seq::text,q.name FROM personal_hub_map_messages q
        WHERE q.nonce LIKE 'assistant:%' AND q.ms>$2 AND q.ms<$3
        AND (q.room=$1 OR q.room IN (SELECT world || ':channel:' || id FROM personal_hub_map_channels WHERE world=$1))
        AND NOT EXISTS (SELECT 1 FROM personal_hub_map_messages r WHERE r.room=q.room AND r.player=$4
            AND r.nonce=q.ms::text || '-' || q.seq::text)
        ORDER BY q.ms,q.seq LIMIT 32`, room, now.Add(-chatLifetime).UnixMilli(), now.Add(-mapAssistantTimeout-time.Minute).UnixMilli(), mapAssistantID)
	if err != nil {
		return err
	}
	defer rows.Close()
	type pendingQuestion struct {
		room     string
		question worldChatMessage
	}
	var pending []pendingQuestion
	for rows.Next() {
		var item pendingQuestion
		if err := rows.Scan(&item.room, &item.question.ID, &item.question.Name); err != nil {
			return err
		}
		pending = append(pending, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range pending {
		archive := &worldChatArchive{db: db, room: item.room}
		if err := archive.assistantReply(ctx, item.question, mapAssistantFailure, false); err != nil {
			return err
		}
	}
	return nil
}
