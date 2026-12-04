package chat

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/webrtc/v4"
	"lanchat/internal/voice"
)

func mapVoiceTestServer(t *testing.T, identity http.HandlerFunc) (*httptest.Server, *Server) {
	t.Helper()
	auth := httptest.NewServer(identity)
	t.Cleanup(auth.Close)
	t.Setenv("MAP_IDENTITY_URL", auth.URL+"/identity?site=map&channel_id=old")
	store, err := OpenStore(filepath.Join(t.TempDir(), "chat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	room, err := voice.NewRoom(voice.Config{HostIP: "127.0.0.1", UDPAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(room.Close)
	app := NewServer(store, t.TempDir(), room, nil)
	app.mapVoice.refresh = 100 * time.Millisecond
	ts := httptest.NewServer(app)
	t.Cleanup(func() { app.Close(); ts.Close() })
	return ts, app
}

func mapRequest(t *testing.T, ts *httptest.Server, method, path, token, body string, status int) []byte {
	t.Helper()
	req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != status {
		t.Fatalf("%s %s: %d %s, want %d", method, path, res.StatusCode, data, status)
	}
	if len(res.Cookies()) != 0 {
		t.Fatal("map issued a chat cookie")
	}
	return data
}

func mapSocket(t *testing.T, ts *httptest.Server, token, channel string) *websocket.Conn {
	t.Helper()
	d := websocket.Dialer{Subprotocols: []string{"map-voice", token}}
	socket, _, err := d.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/api/map/ws?channel_id="+channel, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { socket.Close() })
	if socket.Subprotocol() != "map-voice" {
		t.Fatalf("wrong negotiated subprotocol")
	}
	return socket
}

func mapEvent(t *testing.T, socket *websocket.Conn, kind string) map[string]any {
	t.Helper()
	socket.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		var event map[string]any
		if err := socket.ReadJSON(&event); err != nil {
			t.Fatal(err)
		}
		if event["type"] == kind {
			return event
		}
	}
}

func joinMapTestCall(t *testing.T, ts *httptest.Server, token, query string) {
	t.Helper()
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	for i := 0; i < 5; i++ {
		_, err = pc.AddTransceiverFromKind(webrtc.RTPCodecTypeAudio)
		if err != nil {
			t.Fatal(err)
		}
	}
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err = pc.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}
	select {
	case <-gathered:
	case <-time.After(5 * time.Second):
		t.Fatal("client ICE gathering timed out")
	}
	body, err := json.Marshal(map[string]any{"call_id": "call", "offer": pc.LocalDescription()})
	if err != nil {
		t.Fatal(err)
	}
	answer := mapRequest(t, ts, "POST", "/api/map/voice?"+query, token, string(body), 200)
	var desc webrtc.SessionDescription
	if err = json.Unmarshal(answer, &desc); err != nil || desc.Type != webrtc.SDPTypeAnswer {
		t.Fatalf("bad answer: %v", err)
	}
	if err = pc.SetRemoteDescription(desc); err != nil {
		t.Fatal(err)
	}
}

func TestMapVoiceRoomIsolationAndInvitation(t *testing.T) {
	a, b, c := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	ts, _ := mapVoiceTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		q := r.URL.Query()
		ch := q.Get("channel_id")
		if r.Method != "GET" || q.Get("site") != "map" || len(q["channel_id"]) != 1 || r.Header.Get("Cookie") != "" {
			w.WriteHeader(403)
			return
		}
		if !((ch == "public" && (token == a || token == b)) || (ch == "island" && (token == c || token == b))) {
			w.WriteHeader(403)
			return
		}
		writeJSON(w, 200, map[string]string{"id": token[:1], "nickname": "driver-" + token[:1]})
	})
	outsider := mapSocket(t, ts, c, "island")
	mapEvent(t, outsider, "ready")
	driver := mapSocket(t, ts, a, "")
	mapEvent(t, driver, "ready")
	passenger := mapSocket(t, ts, b, "public")
	if users := mapEvent(t, passenger, "presence")["users"].([]any); len(users) != 2 {
		t.Fatalf("channel presence leaked: %v", users)
	}
	users := mapEvent(t, passenger, "online")["users"].([]any)
	if len(users) != 3 {
		t.Fatalf("map-wide online users: %v", users)
	}
	count := mapRequest(t, ts, "GET", "/api/online", a, "", 200)
	if !strings.Contains(string(count), `"count":0`) {
		t.Fatalf("map leaked to chat: %s", count)
	}
	mapRequest(t, ts, "GET", "/api/me", a, "", 401)
	mapRequest(t, ts, "POST", "/api/map/voice?channel_id=island", a, "{}", 403)

	joinMapTestCall(t, ts, a, "channel_id=public")
	if event := mapEvent(t, driver, "voice_event"); event["action"] != "join" {
		t.Fatalf("missing connected membership: %v", event)
	}
	out := mapRequest(t, ts, "POST", "/api/map/voice-invite", a, `{"invite_id":"first","targets":["b","c"]}`, 200)
	if strings.Contains(string(out), `"reason":"offline"`) {
		t.Fatalf("cross-room invite: %s", out)
	}
	if ev := mapEvent(t, passenger, "voice_invite"); ev["invite_id"] != "first" || ev["channel_id"] != "public" {
		t.Fatalf("invitation: %v", ev)
	}
	if ev := mapEvent(t, outsider, "voice_invite"); ev["channel_id"] != "public" {
		t.Fatalf("cross-channel invite destination: %v", ev)
	}
	mapRequest(t, ts, "POST", "/api/map/voice-invite/reply?channel_id=island", c, `{"invite_id":"first","action":"decline"}`, 200)
	// A target can close its socket while switching channels and still reply.
	passenger.Close()
	passenger = mapSocket(t, ts, b, "island")
	mapEvent(t, passenger, "ready")
	mapRequest(t, ts, "POST", "/api/map/voice-invite/reply?channel_id=island", b, `{"invite_id":"first","action":"decline"}`, 200)
	if ev := mapEvent(t, driver, "voice_invite_reply"); ev["action"] != "decline" {
		t.Fatalf("reply: %v", ev)
	}
	mapRequest(t, ts, "DELETE", "/api/map/voice?call_id=call", a, "", 200)
	mapRequest(t, ts, "POST", "/api/map/voice-invite", a, `{"invite_id":"second","targets":["b"]}`, 409)
}

func TestMapVoiceRejectsChatCookiesAndQueryCredentials(t *testing.T) {
	var requests atomic.Int32
	ts, _ := mapVoiceTestServer(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(401) })
	cookie := login(t, ts, "ordinary")
	token := strings.Repeat("e", 64)
	for _, route := range []struct{ method, path string }{{"GET", "/api/map/ws"}, {"DELETE", "/api/map/voice"}, {"POST", "/api/map/voice"}, {"POST", "/api/map/voice-invite"}, {"POST", "/api/map/voice-invite/reply"}} {
		res := request(t, ts, route.method, route.path+"?token="+token, "{}", cookie)
		res.Body.Close()
		if res.StatusCode != 401 {
			t.Fatalf("%s %s returned %d", route.method, route.path, res.StatusCode)
		}
	}
	if requests.Load() != 0 {
		t.Fatal("missing credentials forwarded")
	}
}

func TestMapVoiceRevalidatesAndReleasesMedia(t *testing.T) {
	token := strings.Repeat("d", 64)
	var expired atomic.Bool
	var renamed atomic.Bool
	ts, app := mapVoiceTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if expired.Load() {
			w.WriteHeader(409)
			return
		}
		name := "Driver"
		if renamed.Load() {
			name = "新车名"
		}
		writeJSON(w, 200, map[string]string{"id": "driver", "nickname": name})
	})
	conn := mapSocket(t, ts, token, "public")
	mapEvent(t, conn, "ready")
	joinMapTestCall(t, ts, token, "channel_id=public")
	app.mapVoice.mu.Lock()
	old := app.mapVoice.channels["public"]
	app.mapVoice.mu.Unlock()
	if len(old.room.Members()) != 1 {
		t.Fatal("missing voice peer before expiry")
	}
	renamed.Store(true)
	for {
		users := mapEvent(t, conn, "presence")["users"].([]any)
		if len(users) == 1 && users[0].(map[string]any)["nickname"] == "新车名" {
			break
		}
	}
	for {
		members := mapEvent(t, conn, "voice")["members"].([]any)
		if len(members) == 1 && members[0].(map[string]any)["nickname"] == "新车名" {
			break
		}
	}
	expired.Store(true)
	mapRequest(t, ts, "POST", "/api/map/voice", token, "{}", 409)
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			if timeout, ok := err.(interface{ Timeout() bool }); ok && timeout.Timeout() {
				t.Fatal("expired socket remained open")
			}
			break
		}
	}
	deadline := time.Now().Add(time.Second)
	for {
		app.mapVoice.mu.Lock()
		rooms := len(app.mapVoice.channels)
		app.mapVoice.mu.Unlock()
		if rooms == 0 && len(old.room.Members()) == 0 && app.mapVoice.hub.onlineCount() == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("expiry retained a socket, room or media peer")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPersonalMapVoicePresenceAccessAndRemoval(t *testing.T) {
	openMap, privateMap := strings.Repeat("1", 32), strings.Repeat("2", 32)
	owner := strings.Repeat("c", 48)
	var closed atomic.Bool
	ts, _ := mapVoiceTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		switch r.URL.Query().Get("map_id") {
		case privateMap:
			cookie, err := r.Cookie("hub_map_session")
			if err != nil || cookie.Value != owner || closed.Load() {
				w.WriteHeader(404)
				return
			}
		case openMap, "":
		default:
			w.WriteHeader(404)
			return
		}
		writeJSON(w, 200, map[string]string{"id": token[:1], "nickname": "visitor-" + token[:1]})
	})
	connect := func(id, query string, cookie string, want int) *websocket.Conn {
		t.Helper()
		dial := websocket.Dialer{Subprotocols: []string{"map-voice", strings.Repeat(id, 64)}}
		headers := http.Header{}
		if cookie != "" {
			headers.Set("Cookie", cookieName+"="+cookie)
		}
		conn, res, err := dial.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/api/map/ws?"+query, headers)
		if res == nil || res.StatusCode != want {
			if conn != nil {
				conn.Close()
			}
			t.Fatalf("map %s: response %v, err %v, want %d", query, res, err, want)
		}
		if conn != nil {
			t.Cleanup(func() { conn.Close() })
		}
		return conn
	}
	connect("b", "map_id="+privateMap, "", 404)
	driver := connect("a", "channel_id=public", "", 101)
	mapEvent(t, driver, "online")
	guest := connect("b", "map_id="+openMap, "", 101)
	if users := mapEvent(t, guest, "online")["users"].([]any); len(users) != 1 {
		t.Fatalf("default map presence leaked: %v", users)
	}
	friend := connect("d", "map_id="+openMap, "", 101)
	if users := mapEvent(t, friend, "online")["users"].([]any); len(users) != 2 {
		t.Fatalf("missing same-map peer: %v", users)
	}
	private := connect("c", "map_id="+privateMap, owner, 101)
	if users := mapEvent(t, private, "online")["users"].([]any); len(users) != 1 {
		t.Fatalf("other maps leaked: %v", users)
	}
	joinMapTestCall(t, ts, strings.Repeat("b", 64), "map_id="+openMap)
	out := mapRequest(t, ts, "POST", "/api/map/voice-invite?map_id="+openMap, strings.Repeat("b", 64), `{"invite_id":"ring","targets":["a","c","d"]}`, 200)
	if strings.Count(string(out), `"reason":"offline"`) != 2 {
		t.Fatalf("cross-map invitation: %s", out)
	}
	mapEvent(t, friend, "voice_invite")
	closed.Store(true)
	private.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		if _, _, err := private.ReadMessage(); err != nil {
			if e, ok := err.(interface{ Timeout() bool }); ok && e.Timeout() {
				t.Fatal("private socket remained open")
			}
			break
		}
	}
}
