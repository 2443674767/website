package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

// The connection is bound to one map identity, channel and race at upgrade.
// Only the writer goroutine touches the wire after the reader passes a command.
func (world worldHandler) trailSocket(w http.ResponseWriter, r *http.Request, id, roomID string) {
	if _, err := world.trailPlayer(r.Context(), id); err != nil {
		http.Error(w, "请先进入地图频道", 403)
		return
	}
	svc := world.trails
	svc.Lock()
	room := svc.rooms[roomID]
	allowed := room != nil && room.channel == world.key && room.car(id) != nil && !room.car(id).Left && room.expires >= time.Now().UnixMilli()
	svc.Unlock()
	if !allowed {
		http.Error(w, "请先加入这场比赛", 403)
		return
	}
	select {
	case worldSocketSlots <- struct{}{}:
		defer func() { <-worldSocketSlots }()
	default:
		http.Error(w, "连接数已满", 503)
		return
	}
	upgrade := websocket.Upgrader{Subprotocols: []string{worldSocketProtocol}, CheckOrigin: worldSocketOrigin, HandshakeTimeout: 5 * time.Second}
	conn, err := upgrade.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(1024)
	conn.SetReadDeadline(time.Now().Add(worldSocketPongWait))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(worldSocketPongWait)) })
	commands := make(chan trailCommand, 16)
	done := make(chan struct{})
	defer close(done)
	go func() {
		defer close(commands)
		window := time.Now()
		count := 0
		for {
			kind, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if time.Since(window) >= time.Second {
				window = time.Now()
				count = 0
			}
			count++
			var cmd trailCommand
			if count > worldSocketFramesPerSecond || kind != websocket.TextMessage || !decodeWorldJSON(bytes.NewReader(raw), &cmd) || !validTrailInput(cmd.Input) {
				return
			}
			select {
			case commands <- cmd:
			case <-done:
				return
			}
		}
	}()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	ping := time.NewTicker(12 * time.Second)
	defer ping.Stop()
	var lastSend, checkPresence int64
	for {
		var cmd trailCommand
		select {
		case c, ok := <-commands:
			if !ok {
				return
			}
			cmd = c
		case <-ticker.C:
		case <-ping.C:
			if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second)) != nil {
				return
			}
			continue
		}
		now := time.Now().UnixMilli()
		if now >= checkPresence {
			ctx, cancel := context.WithTimeout(r.Context(), time.Second)
			_, err := world.trailPlayer(ctx, id)
			cancel()
			if err != nil {
				return
			}
			checkPresence = now + 4000
		}
		svc.Lock()
		p := room.car(id)
		if svc.rooms[roomID] != room || room.expires < now || p == nil || p.Left {
			svc.Unlock()
			return
		}
		room.advance(now)
		p.lastSeen = now
		if room.Start == 0 {
			room.expires = now + 120000
		}
		var problem string
		if cmd.Action != "" {
			problem = room.play(p, cmd, now)
		}
		interval := int64(100)
		if room.Start == 0 {
			interval = 650
		}
		if now-lastSend < interval && problem == "" && !room.Done {
			svc.Unlock()
			continue
		}
		reply := map[string]any{"room": room, "now": now, "me": id}
		if problem != "" {
			reply["notice"] = problem
		}
		payload, err := json.Marshal(reply)
		finished := room.Done
		svc.Unlock()
		if err != nil {
			return
		}
		conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if conn.WriteMessage(websocket.TextMessage, payload) != nil || finished {
			return
		}
		lastSend = now
	}
}
func validTrailInput(c trailInput) bool {
	return c.Gas >= 0 && c.Gas <= 1 && c.Brake >= 0 && c.Brake <= 1 && c.Steer >= -1 && c.Steer <= 1
}
