package chat

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"math"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"lanchat/internal/invite"
	"lanchat/internal/voice"
)

const MaxAudioBytes = 10 * 1024 * 1024
const cookieName = "lan_chat_session"

// A voice invitation rings for this long before it counts as unanswered.
const inviteTTL = 30 * time.Second
const maxInviteTargets = 20

// Switching channel or reconnecting briefly leaves a session with no
// connection; only a longer absence counts as offline for invitations.
const inviteOfflineGrace = 5 * time.Second

type Server struct {
	accountGate *accountGate
	files       *fileService
	publishMu   sync.Mutex
	roomsMu     sync.Mutex
	rooms       map[string]*voiceChannel
	mapVoice    *mapVoiceService
	store       *Store
	objects     objectStore
	room        *voice.Room
	hub         *hub
	invites     *invite.Manager
	mux         *http.ServeMux
}

func NewServer(store *Store, mediaDir string, room *voice.Room, webFS fs.FS) *Server {
	mediaDir = filepath.Clean(mediaDir)
	dir := filepath.Join(mediaDir, "files")
	if filepath.Base(mediaDir) == "audio" {
		dir = filepath.Join(filepath.Dir(mediaDir), "files")
	}
	files := &fileService{dir: dir, initErr: os.MkdirAll(dir, 0700)}
	return newServer(store, localObjects{media: mediaDir, dir: dir}, room, webFS, files)
}

// NewObjectServer exposes the API and media routes for the separate web frontend.
func NewObjectServer(store *Store, objects *MinIOObjects, room *voice.Room) *Server {
	return newServer(store, objects, room, nil, &fileService{})
}
func newServer(store *Store, objects objectStore, room *voice.Room, webFS fs.FS, files *fileService) *Server {
	s := &Server{accountGate: newAccountGate(), store: store, objects: objects, files: files, room: room, rooms: make(map[string]*voiceChannel), hub: newHub(), mux: http.NewServeMux()}
	s.invites = invite.New(inviteTTL, func(userID string, event map[string]any) { s.hub.sendUser(userID, event) })
	if room != nil {
		s.rooms[PublicChannel] = newVoiceChannel(PublicChannel, room, s.hub, s.invites)
	}
	s.hub.onOffline = func(channel, id string) {
		if room := s.voiceChannel(channel).room; room != nil {
			room.Leave(id)
		}
		time.AfterFunc(inviteOfflineGrace, func() {
			if _, online := s.hub.user(id); !online {
				s.invites.Offline(id)
			}
		})
	}
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := store.Ping(ctx); err != nil {
			fail(w, 503, "数据库不可用")
			return
		}
		if objects, ok := s.objects.(*MinIOObjects); ok {
			exists, err := objects.client.BucketExists(ctx, objects.bucket)
			if err != nil || !exists {
				fail(w, 503, "文件存储不可用")
				return
			}
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("GET /api/online", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]int{"count": s.hub.onlineCount()})
	})
	s.mux.HandleFunc("POST /api/login", s.login)
	s.mux.HandleFunc("POST /api/accounts/register", s.accountAuth(true))
	s.mux.HandleFunc("POST /api/accounts/login", s.accountAuth(false))
	s.registerSocial()
	s.registerWebmasterInbox()
	s.registerMessageArchive()
	s.registerAIConversations()
	s.mux.HandleFunc("GET /internal/map/account", s.auth(func(w http.ResponseWriter, _ *http.Request, u Session) {
		writeJSON(w, 200, map[string]string{"account_id": u.AccountID, "username": u.Username})
	}))
	s.mux.HandleFunc("GET /api/me", s.auth(s.sessionInfo))
	s.mux.HandleFunc("POST /api/logout", s.auth(s.logout))
	s.mux.HandleFunc("GET /api/channels", s.auth(s.channels))
	s.mux.HandleFunc("POST /api/channels", s.auth(s.createChannel))
	s.mux.HandleFunc("GET /api/messages", s.channelAuth(historyRestricted))
	s.mux.HandleFunc("POST /api/messages", s.channelAuth(s.sendText))
	s.mux.HandleFunc("POST /api/audio", s.channelAuth(s.sendAudio))
	s.mux.HandleFunc("POST /api/photos", s.channelAuth(s.sendPhoto))
	s.mux.HandleFunc("GET /media/{name}", s.channelAuth(s.media))
	s.mux.HandleFunc("GET /ws", s.channelAuth(func(w http.ResponseWriter, r *http.Request, u Session) {
		channel := s.voiceChannel(requestChannel(r))
		channel.websocket(w, r, u, nil, 20*time.Second, func() bool {
			_, err := s.store.Session(u.Token)
			return err == nil
		})
	}))
	chatVoice := func(pattern string, handle voiceHandler) {
		s.mux.HandleFunc(pattern, s.channelAuth(func(w http.ResponseWriter, r *http.Request, u Session) {
			handle(s.voiceChannel(requestChannel(r)), w, r, u)
		}))
	}
	chatVoice("GET /api/voice", (*voiceChannel).list)
	chatVoice("POST /api/voice", (*voiceChannel).joinVoice)
	chatVoice("DELETE /api/voice", (*voiceChannel).leave)
	chatVoice("POST /api/voice-invite", (*voiceChannel).inviteVoice)
	chatVoice("POST /api/voice-invite/reply", (*voiceChannel).replyVoiceInvite)
	s.mux.HandleFunc("POST /api/voice-support", s.auth(s.voiceSupport))
	s.mapVoice = newMapVoiceService(os.Getenv("MAP_IDENTITY_URL"), room)
	s.mapVoice.register(s.mux)
	s.registerFiles(webFS)
	if webFS != nil {
		s.mux.Handle("/", http.FileServer(http.FS(webFS)))
	}
	return s
}
func (s *Server) Close() {
	s.mapVoice.close()
	s.files.close()
	s.invites.Close()
	s.hub.close()
	s.roomsMu.Lock()
	rooms := make([]*voice.Room, 0, len(s.rooms))
	for _, room := range s.rooms {
		if room.room != nil && room.room != s.room {
			rooms = append(rooms, room.room)
		}
	}
	s.roomsMu.Unlock()
	for _, room := range rooms {
		room.Close()
	}
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Permissions-Policy", "microphone=(self), camera=(self)")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; media-src 'self' blob:; img-src 'self' data: blob:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("Cache-Control", "no-store")
	if !sameOrigin(r) {
		fail(w, 403, "不允许跨站请求")
		return
	}
	s.mux.ServeHTTP(w, r)
}
func requestHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	return err == nil && trustedProxyIP(net.ParseIP(host)) && r.Header.Get("X-Forwarded-Proto") == "https"
}

func trustedProxyIP(ip net.IP) bool {
	if ip.IsLoopback() {
		return true
	}
	_, network, err := net.ParseCIDR(os.Getenv("TRUSTED_PROXY_CIDR"))
	return err == nil && network.Contains(ip)
}
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	scheme := "http"
	if requestHTTPS(r) {
		scheme = "https"
	}
	return err == nil && u.Scheme == scheme && u.Host == r.Host && u.User == nil
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/json" {
		fail(w, 415, "需要 JSON 请求")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		fail(w, 400, "请求内容无效或过长")
		return false
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		fail(w, 400, "请求包含多余数据")
		return false
	}
	return true
}
func (s *Server) auth(next func(http.ResponseWriter, *http.Request, Session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(cookieName)
		var u Session
		if err == nil {
			u, err = s.store.Session(cookie.Value)
		}
		if errors.Is(err, http.ErrNoCookie) || errors.Is(err, sql.ErrNoRows) {
			// Browser session refresh also clears a stale API cookie. Calls made
			// with a map player bearer never manage browser account cookies.
			if r.Header.Get("Authorization") == "" && (r.URL.Path == "/api/me" || r.URL.Path == "/api/logout") {
				writeMapSessionCookie(w, r, Session{})
			}
			message := "登录已过期，请重新登录"
			if errors.Is(err, http.ErrNoCookie) {
				message = "请先输入昵称登录"
			}
			fail(w, 401, message)
			return
		}
		if err != nil {
			log.Printf("session lookup failed: %v", err)
			fail(w, http.StatusServiceUnavailable, "暂时无法读取会话，请稍后重试")
			return
		}
		next(w, r, u)
	}
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Nickname string `json:"nickname"`
		FromMap  bool   `json:"from_map"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	name := strings.TrimSpace(input.Nickname)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 24 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		fail(w, 400, "昵称需为 1–24 个字符，不能包含控制字符")
		return
	}
	s.establishSession(w, r, "", name, input.FromMap, func() (Session, error) { return s.store.CreateSession(name) })
}
func (s *Server) sessionInfo(w http.ResponseWriter, r *http.Request, u Session) {
	// Establish one browser identity before concurrent list/create requests.
	fileOwner(w, r, u.Token)
	writeMapSessionCookie(w, r, u)
	writeJSON(w, 200, u)
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request, u Session) {
	if err := s.endSession(u.ID); err != nil {
		s.internalError(w, err)
		return
	}
	writeMapSessionCookie(w, r, Session{})
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", HttpOnly: true, Secure: requestHTTPS(r), SameSite: http.SameSiteStrictMode, MaxAge: -1})
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (s *Server) endSession(id string) error {
	if err := s.store.DeleteSession(id); err != nil {
		return err
	}
	s.hub.disconnect(id)
	s.roomsMu.Lock()
	rooms := make([]*voice.Room, 0, len(s.rooms))
	for _, room := range s.rooms {
		if room.room != nil {
			rooms = append(rooms, room.room)
		}
	}
	s.roomsMu.Unlock()
	for _, room := range rooms {
		room.Leave(id)
	}
	return nil
}
func (s *Server) internalError(w http.ResponseWriter, err error) {
	log.Printf("request failed: %v", err)
	fail(w, 500, "服务器处理失败，请重试")
}
func historyRestricted(w http.ResponseWriter, _ *http.Request, _ Session) {
	fail(w, http.StatusForbidden, "仅管理员可查看历史消息")
}
func validClientID(id string) bool {
	return len(id) > 0 && len(id) <= 80 && strings.IndexFunc(id, func(r rune) bool { return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_') }) < 0
}
func (s *Server) sendText(w http.ResponseWriter, r *http.Request, u Session) {
	var input struct {
		ClientID string `json:"client_id"`
		Text     string `json:"text"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	text := strings.TrimSpace(input.Text)
	if !validClientID(input.ClientID) || !utf8.ValidString(text) || text == "" || utf8.RuneCountInString(text) > 4000 {
		fail(w, 400, "消息不能为空，最多 4000 个字符；需提供有效消息 ID")
		return
	}
	m, err := s.persistMessage(Message{ChannelID: requestChannel(r), ClientID: input.ClientID, SessionID: u.ID, Nickname: u.Nickname, Kind: "text", Text: text})
	if err != nil {
		s.internalError(w, err)
		return
	}
	if m.Kind != "text" || m.Text != text {
		fail(w, http.StatusConflict, "消息 ID 已用于不同内容")
		return
	}
	writeJSON(w, 200, m)
}
func (s *Server) persistMessage(message Message) (Message, error) {
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	m, inserted, err := s.store.saveMessage(message)
	if err == nil && inserted {
		s.broadcastMessage(m)
	}
	return m, err
}
func (s *Server) broadcastMessage(m Message) {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	s.hub.broadcastLocked(m.ChannelID, map[string]any{"type": "message", "message": m}, m.Media)
}

func audioType(header []byte, contentType string) (string, string, bool) {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return "", "", false
	}
	switch {
	case mt == "audio/webm" && bytes.HasPrefix(header, []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return "audio/webm", ".webm", true
	case mt == "audio/ogg" && bytes.HasPrefix(header, []byte("OggS")):
		return "audio/ogg", ".ogg", true
	case (mt == "audio/mp4" || mt == "audio/x-m4a") && len(header) >= 12 && string(header[4:8]) == "ftyp":
		return "audio/mp4", ".m4a", true
	}
	return "", "", false
}
func (s *Server) sendAudio(w http.ResponseWriter, r *http.Request, u Session) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxAudioBytes+64*1024)
	if err := r.ParseMultipartForm(1024 * 1024); err != nil {
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
		fail(w, 400, "录音上传失败，文件最大 10 MiB")
		return
	}
	defer r.MultipartForm.RemoveAll()
	clientID := r.FormValue("client_id")
	duration, err := strconv.ParseFloat(r.FormValue("duration"), 64)
	if !validClientID(clientID) || err != nil || math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 || duration > 120 {
		fail(w, 400, "录音时长需为 0–120 秒，且需提供有效消息 ID")
		return
	}
	file, header, err := r.FormFile("audio")
	if err != nil {
		fail(w, 400, "缺少录音文件")
		return
	}
	defer file.Close()
	if header.Size < 1 || header.Size > MaxAudioBytes {
		fail(w, 400, "录音最大 10 MiB")
		return
	}
	prefix := make([]byte, 512)
	n, _ := file.Read(prefix)
	prefix = prefix[:n]
	mt, ext, ok := audioType(prefix, header.Header.Get("Content-Type"))
	if !ok {
		fail(w, 400, "不支持的录音格式，请使用 WebM、Ogg 或 MP4 音频")
		return
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		s.internalError(w, err)
		return
	}
	name := randomID() + ext
	s.saveMedia(w, r, Message{ChannelID: requestChannel(r), ClientID: clientID, SessionID: u.ID, Nickname: u.Nickname, Kind: "audio", Media: name, MIME: mt, Duration: duration}, file, header.Size)
}
func (s *Server) media(w http.ResponseWriter, r *http.Request, u Session) {
	name := r.PathValue("name")
	if !s.hub.canReadMedia(u.ID, requestChannel(r), r.URL.Query().Get("view"), name) {
		http.NotFound(w, r)
		return
	}
	m, err := s.store.MediaMessage(name)
	if err != nil || m.ChannelID != requestChannel(r) {
		http.NotFound(w, r)
		return
	}
	s.serveStoredMedia(w, r, name, m.MIME)
}
func (s *Server) serveStoredMedia(w http.ResponseWriter, r *http.Request, name, mimeType string) {
	if filepath.Base(name) != name || name == "." || name == ".." || name == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mimeType)
	fd, modified, err := s.objects.openMedia(r.Context(), name)
	if err != nil {
		s.internalError(w, err)
		return
	}
	defer fd.Close()
	http.ServeContent(w, r, name, modified, fd)
}
func (s *Server) voiceChannel(channel string) *voiceChannel {
	s.roomsMu.Lock()
	defer s.roomsMu.Unlock()
	if v := s.rooms[channel]; v != nil {
		return v
	}
	if s.room == nil {
		return newVoiceChannel(channel, nil, s.hub, s.invites)
	}
	room, err := s.room.NewSibling()
	if err != nil {
		return newVoiceChannel(channel, nil, s.hub, s.invites)
	}
	v := newVoiceChannel(channel, room, s.hub, s.invites)
	s.rooms[channel] = v
	return v
}

func requestChannel(r *http.Request) string {
	id := r.URL.Query().Get("channel_id")
	if id == "" {
		return PublicChannel
	}
	return id
}
func (s *Server) channelAuth(next func(http.ResponseWriter, *http.Request, Session)) http.HandlerFunc {
	return s.auth(func(w http.ResponseWriter, r *http.Request, u Session) {
		if !s.store.HasChannel(requestChannel(r)) {
			fail(w, 404, "频道不存在")
			return
		}
		next(w, r, u)
	})
}
func (s *Server) channels(w http.ResponseWriter, r *http.Request, u Session) {
	channels, err := s.store.Channels()
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, 200, channels)
}
func (s *Server) createChannel(w http.ResponseWriter, r *http.Request, u Session) {
	var input struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	name := strings.TrimSpace(input.Name)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 24 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		fail(w, 400, "频道名称需为 1–24 个字符，不能包含控制字符")
		return
	}
	channel, err := s.store.CreateChannel(name)
	if err != nil {
		list, listErr := s.store.Channels()
		if listErr == nil {
			for _, c := range list {
				if c.Name == name {
					fail(w, 409, "已有同名频道，请换一个名称")
					return
				}
			}
		}
		s.internalError(w, err)
		return
	}
	s.hub.broadcast(map[string]any{"type": "channels_changed"})
	writeJSON(w, 201, channel)
}

// Voice diagnostics contain capability flags only, never chat content or credentials.
func (s *Server) voiceSupport(w http.ResponseWriter, r *http.Request, u Session) {
	var input struct {
		Stage       string `json:"stage"`
		Build       string `json:"build"`
		Secure      bool   `json:"secure"`
		Global      string `json:"rtc_global"`
		Window      string `json:"rtc_window"`
		Webkit      string `json:"rtc_webkit"`
		Moz         string `json:"rtc_moz"`
		Transceiver bool   `json:"transceiver"`
		Microphone  bool   `json:"microphone"`
		AudioState  string `json:"audio_state"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if (input.Stage != "before-join" && input.Stage != "after-microphone" && input.Stage != "join-error") || len(input.Build) > 64 || len(input.AudioState) > 24 {
		fail(w, 400, "无效的语音诊断")
		return
	}
	for _, value := range []string{input.Global, input.Window, input.Webkit, input.Moz} {
		if value != "undefined" && value != "function" && value != "object" {
			fail(w, 400, "无效的语音诊断")
			return
		}
	}
	agent := r.UserAgent()
	if len(agent) > 512 {
		agent = agent[:512]
	}
	data, _ := json.Marshal(input)
	log.Printf("voice-support browser=%q capabilities=%s", agent, data)
	writeJSON(w, 200, map[string]bool{"ok": true})
}
