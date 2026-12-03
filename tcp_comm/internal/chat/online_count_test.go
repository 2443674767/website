package chat

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestPublicOnlineCountDeduplicatesActiveSessions(t *testing.T) {
	ts, _ := testServer(t)
	count := func() int {
		t.Helper()
		res := request(t, ts, "GET", "/api/online", "", nil)
		defer res.Body.Close()
		var body map[string]int
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil || res.StatusCode != 200 ||
			len(body) != 1 || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("invalid online response: status=%d body=%v err=%v", res.StatusCode, body, err)
		}
		n, ok := body["count"]
		if !ok {
			t.Fatal("online response missing count")
		}
		return n
	}
	connect := func(cookie *http.Cookie) *websocket.Conn {
		t.Helper()
		headers := http.Header{"Cookie": {cookie.Name + "=" + cookie.Value}, "Origin": {ts.URL}}
		ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/ws", headers)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.Close() })
		ws.SetReadDeadline(time.Now().Add(time.Second))
		if _, _, err := ws.ReadMessage(); err != nil {
			t.Fatal(err)
		}
		return ws
	}

	first := login(t, ts, "访客甲")
	second := login(t, ts, "访客乙")
	if got := count(); got != 0 {
		t.Fatalf("unused sessions counted: %d", got)
	}
	connect(first)
	connect(first)
	other := connect(second)
	if got := count(); got != 2 {
		t.Fatalf("duplicate tabs counted: got %d, want 2", got)
	}
	other.Close()
	for deadline := time.Now().Add(time.Second); ; {
		if got := count(); got == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("closed connection remained online")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
