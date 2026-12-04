package main

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
)

const worldSocketProtocol = "map-world"
const worldSocketPongWait = 45 * time.Second
const worldSocketFramesPerSecond = 32

// A single process may serve several map channels. Bound upgraded connections
// independently of the Redis limit on active vehicles in each channel.
var worldSocketSlots = make(chan struct{}, 1024)

func worldSocketToken(r *http.Request) (string, bool) {
	protocols := websocket.Subprotocols(r)
	if len(protocols) != 2 || protocols[0] != worldSocketProtocol {
		return "", false
	}
	return protocols[1], true
}

func worldSocketOrigin(r *http.Request) bool {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	origin, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && origin.Scheme == scheme && strings.EqualFold(origin.Host, r.Host) &&
		origin.User == nil && origin.Path == "" && origin.RawQuery == "" && origin.Fragment == ""
}

func (world worldHandler) serveSocket(w http.ResponseWriter, r *http.Request, id string, digest [32]byte) {
	select {
	case worldSocketSlots <- struct{}{}:
		defer func() { <-worldSocketSlots }()
	default:
		http.Error(w, "shared map connections full", http.StatusTooManyRequests)
		return
	}
	upgrader := websocket.Upgrader{
		Subprotocols:     []string{worldSocketProtocol},
		HandshakeTimeout: 5 * time.Second,
		CheckOrigin:      worldSocketOrigin,
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(1024)
	conn.SetReadDeadline(time.Now().Add(worldSocketPongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(worldSocketPongWait))
	})
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(worldSocketPongWait / 3)
		defer ticker.Stop()
		var recheck <-chan time.Time
		if world.mapID != "" && world.mapID != "default" {
			access := time.NewTicker(2 * time.Second)
			defer access.Stop()
			recheck = access.C
		}
		for {
			select {
			case <-done:
				return
			case <-recheck:
				ctx, cancel := context.WithTimeout(r.Context(), time.Second)
				failure := world.mapAccess(ctx, world.mapID, world.mapSession)
				cancel()
				if failure != nil {
					conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, failure.Message), time.Now().Add(time.Second))
					conn.Close()
					return
				}
			case <-ticker.C:
				if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(3*time.Second)); err != nil {
					conn.Close()
					return
				}
			}
		}
	}()
	// Process frames serially. Each accepted request receives a single reply
	// and consumes at most one Redis exchange, even if a client pipelines them.
	window := time.Now()
	requests := 0
	for {
		kind, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if time.Since(window) >= time.Second {
			window, requests = time.Now(), 0
		}
		requests++
		var result string
		var failure *worldFrameError
		switch {
		case requests > worldSocketFramesPerSecond:
			failure = &worldFrameError{"sending too quickly", http.StatusTooManyRequests}
		case kind != websocket.TextMessage || !utf8.Valid(data):
			failure = &worldFrameError{"expected JSON text", http.StatusBadRequest}
		default:
			ctx, cancel := context.WithTimeout(r.Context(), time.Second)
			result, failure = world.exchange(ctx, bytes.NewReader(data), id, digest)
			cancel()
		}
		conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if failure != nil {
			err = conn.WriteJSON(failure)
		} else {
			err = conn.WriteMessage(websocket.TextMessage, []byte(result))
		}
		if err != nil {
			return
		}
		if requests > worldSocketFramesPerSecond {
			conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "frame rate exceeded"), time.Now().Add(time.Second))
			return
		}
	}
}
