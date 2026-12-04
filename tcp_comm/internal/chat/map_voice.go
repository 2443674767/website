package chat

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"lanchat/internal/invite"
	"lanchat/internal/voice"
)

const mapVoiceProtocol = "map-voice"

type mapVoiceService struct {
	identity      *url.URL
	client        *http.Client
	parent        *voice.Room
	refresh       time.Duration
	offlineGrace  time.Duration
	hub           *hub
	invites       *invite.Manager
	offlineTimers map[string]*time.Timer
	mu            sync.Mutex
	channels      map[string]*mapVoiceRoom
	closed        bool
}

type mapVoiceRoom struct {
	*voiceChannel
	// Each request, including the full life of an upgraded socket, owns a reference.
	refs     int
	key      string
	isolated bool
}

func newMapVoiceService(endpoint string, parent *voice.Room) *mapVoiceService {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		u = nil
	}
	s := &mapVoiceService{
		identity: u, parent: parent, channels: make(map[string]*mapVoiceRoom),
		refresh: 10 * time.Second, offlineGrace: inviteOfflineGrace,
		hub: newHub(), offlineTimers: make(map[string]*time.Timer),
		client: &http.Client{
			Timeout:       3 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	s.invites = invite.New(inviteTTL, func(id string, event map[string]any) { s.hub.sendUser(id, event) })
	s.hub.onOffline = s.offline
	return s
}

// The driving world's channels share an invitation directory. Each other map
// has a single channel and its own directory, including in-flight invitations.
type mapVoiceScope struct {
	mapID, channel, accountToken string
}

func voiceScope(r *http.Request) (mapVoiceScope, bool) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q["channel_id"]) > 1 {
		return mapVoiceScope{}, false
	}
	scope := mapVoiceScope{channel: requestChannel(r)}
	if strings.Contains(scope.channel, ":") {
		return mapVoiceScope{}, false
	}
	if ids, ok := q["map_id"]; ok {
		if len(ids) != 1 {
			return mapVoiceScope{}, false
		}
		if ids[0] != "default" {
			if len(ids[0]) != 32 || strings.ToLower(ids[0]) != ids[0] || scope.channel != PublicChannel {
				return mapVoiceScope{}, false
			}
			if _, err := hex.DecodeString(ids[0]); err != nil {
				return mapVoiceScope{}, false
			}
			scope.mapID = ids[0]
			// The browser's /chat/ credential and /api/ account cookie both
			// reference the same revocable session. Forward only this credential.
			if c, err := r.Cookie(cookieName); err == nil {
				scope.accountToken = c.Value
			}
		}
	}
	return scope, true
}

func (s *mapVoiceService) authenticate(ctx context.Context, token string, scope mapVoiceScope) (Session, int) {
	identity, status := s.playerIdentity(ctx, token, scope, false)
	return Session{ID: identity.ID, Nickname: identity.Nickname}, status
}

type mapIdentity struct {
	ID       string          `json:"id"`
	Nickname string          `json:"nickname"`
	Map      *mapObservation `json:"map"`
}

func (s *mapVoiceService) playerIdentity(ctx context.Context, token string, scope mapVoiceScope, snapshot bool) (mapIdentity, int) {
	if len(token) != 64 {
		return mapIdentity{}, http.StatusUnauthorized
	}
	if _, err := hex.DecodeString(token); err != nil {
		return mapIdentity{}, http.StatusUnauthorized
	}
	if s.identity == nil {
		return mapIdentity{}, http.StatusServiceUnavailable
	}
	u := *s.identity
	q := u.Query()
	q.Set("channel_id", scope.channel)
	if scope.mapID != "" {
		q.Set("map_id", scope.mapID)
	}
	if snapshot {
		q.Set("view", "snapshot")
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return mapIdentity{}, http.StatusServiceUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if scope.accountToken != "" {
		req.AddCookie(&http.Cookie{Name: "hub_map_session", Value: scope.accountToken})
	}
	res, err := s.client.Do(req)
	if err != nil {
		return mapIdentity{}, http.StatusServiceUnavailable
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict:
		return mapIdentity{}, res.StatusCode
	default:
		return mapIdentity{}, http.StatusServiceUnavailable
	}
	var identity mapIdentity
	if err := json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&identity); err != nil || identity.ID == "" || identity.Nickname == "" {
		return mapIdentity{}, http.StatusServiceUnavailable
	}
	return identity, http.StatusOK
}

func (s *mapVoiceService) acquire(scope mapVoiceScope) *mapVoiceRoom {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	key := scope.channel
	if scope.mapID != "" {
		key = "map:" + scope.mapID
	}
	v := s.channels[key]
	if v == nil {
		var room *voice.Room
		if s.parent != nil {
			var err error
			room, err = s.parent.NewSibling()
			if err != nil {
				return nil
			}
		}
		h, invites := s.hub, s.invites
		if scope.mapID != "" {
			h = newHub()
			invites = invite.New(inviteTTL, func(id string, event map[string]any) { h.sendUser(id, event) })
			h.onOffline = func(_ string, id string) {
				if room != nil {
					room.Leave(id)
				}
				invites.Offline(id)
			}
		}
		v = &mapVoiceRoom{voiceChannel: newVoiceChannel(scope.channel, room, h, invites), key: key, isolated: scope.mapID != ""}
		s.channels[key] = v
	}
	v.refs++
	return v
}

// Losing the last socket in a channel ends that channel's call. A player
// switching channels retains incoming invitations across the reconnect gap.
func (s *mapVoiceService) offline(channel, id string) {
	s.mu.Lock()
	v := s.channels[channel]
	s.mu.Unlock()
	if v != nil && v.room != nil {
		v.room.Leave(id)
	}
	if _, online := s.hub.user(id); online {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if old := s.offlineTimers[id]; old != nil {
		old.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(s.offlineGrace, func() {
		s.hub.lifecycle.Lock()
		defer s.hub.lifecycle.Unlock()
		s.mu.Lock()
		if s.offlineTimers[id] != timer {
			s.mu.Unlock()
			return
		}
		delete(s.offlineTimers, id)
		s.mu.Unlock()
		if _, online := s.hub.user(id); !online {
			s.invites.Offline(id)
		}
	})
	s.offlineTimers[id] = timer
}

func (v *mapVoiceRoom) close() {
	if v.isolated {
		v.hub.close()
		v.invites.Close()
	}
	if v.room != nil {
		v.room.Close()
	}
}

func (s *mapVoiceService) release(v *mapVoiceRoom) {
	s.mu.Lock()
	v.refs--
	if v.refs != 0 || s.channels[v.key] != v {
		s.mu.Unlock()
		return
	}
	v.retire()
	delete(s.channels, v.key)
	s.mu.Unlock()
	v.close()
}

func (s *mapVoiceService) close() {
	s.mu.Lock()
	s.closed = true
	channels := s.channels
	s.channels = nil
	for _, timer := range s.offlineTimers {
		timer.Stop()
	}
	s.offlineTimers = nil
	s.mu.Unlock()
	s.hub.close()
	s.invites.Close()
	for _, v := range channels {
		v.close()
	}
}

func (s *mapVoiceService) register(mux *http.ServeMux) {
	add := func(pattern string, ws bool, handle voiceHandler) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			scope, ok := voiceScope(r)
			if !ok {
				fail(w, 400, "地图或频道标识无效")
				return
			}
			var token string
			if ws {
				protocols := websocket.Subprotocols(r)
				if len(protocols) == 2 && protocols[0] == mapVoiceProtocol {
					token = protocols[1]
				}
			} else if bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
				token = bearer
			}
			u, status := s.authenticate(r.Context(), token, scope)
			if status != http.StatusOK {
				fail(w, status, "无法验证当前地图玩家")
				return
			}
			v := s.acquire(scope)
			if v == nil {
				fail(w, 503, "地图语音服务不可用")
				return
			}
			defer s.release(v)
			if ws {
				refresh := s.refresh
				if scope.mapID != "" {
					refresh = min(refresh, 2*time.Second)
				}
				v.websocket(w, r, u, []string{mapVoiceProtocol}, refresh, func() bool {
					current, status := s.authenticate(r.Context(), token, scope)
					if status != http.StatusOK || current.ID != u.ID {
						return false
					}
					if current.Nickname != u.Nickname {
						u.Nickname = current.Nickname
						v.hub.rename(scope.channel, current)
						if v.room != nil {
							v.room.Rename(current.ID, current.Nickname)
						}
					}
					return true
				})
				return
			}
			handle(v.voiceChannel, w, r, u)
		})
	}
	add("GET /api/map/ws", true, nil)
	add("POST /api/map/voice", false, (*voiceChannel).joinVoice)
	add("DELETE /api/map/voice", false, (*voiceChannel).leave)
	add("POST /api/map/voice-invite", false, (*voiceChannel).inviteVoice)
	add("POST /api/map/voice-invite/reply", false, (*voiceChannel).replyVoiceInvite)
}
