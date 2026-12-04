package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
)

func TestMapSocketRejectsMalformedMapID(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	defer client.Close()
	server := httptest.NewServer(routes(nil, "test", modelResolver{}, client))
	defer server.Close()
	dial := websocket.Dialer{Subprotocols: []string{"map-world", strings.Repeat("a", 64)}}
	for _, query := range []string{"map_id=", "map_id=bad", "map_id=default&map_id=default"} {
		c, res, err := dial.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/api/world/ws?"+query, http.Header{"Origin": {server.URL}})
		if c != nil {
			c.Close()
		}
		if err == nil || res == nil || res.StatusCode != 400 {
			t.Fatalf("%s: got %v, want 400", query, res)
		}
	}
}

func TestPersonalWorldPresenceAndRevocation(t *testing.T) {
	db := chatTestDB(t)
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run against Redis")
	}
	ctx := context.Background()
	client := redis.NewClient(&redis.Options{Addr: addr})
	defer client.Close()
	if err := importRelease(ctx, db, profile{}, manifest{Version: "map-room-test", Assets: []asset{}}); err != nil {
		t.Fatal(err)
	}
	room := fmt.Sprintf("test:personal:room:%d", time.Now().UnixNano())
	t.Setenv("WORLD_ROOM", room)
	if err := prepareWorldChat(ctx, db, client, room); err != nil {
		t.Fatal(err)
	}
	var key [32]byte
	rand.Read(key[:])
	mapID := hex.EncodeToString(key[:16])
	otherMapID := hex.EncodeToString(key[16:])
	owner, _, _ := testMapAccounts(t)
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(owner)
	account, err := resolveMapAccount(r)
	if err != nil {
		t.Fatal(err)
	}
	ownerHash := account.owner()
	if _, err := db.Exec("INSERT INTO personal_world_maps(id,owner_hash,public) VALUES($1,$2,false),($3,$4,true)", mapID, ownerHash, otherMapID, key[:]); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM personal_world_maps WHERE id IN ($1,$2)", mapID, otherMapID)
		db.Exec("DELETE FROM personal_map_visits WHERE owner_hash=$1", ownerHash)
	})
	api := routes(db, "maps", modelResolver{}, client)
	call := func(method, path, body string, who int, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/api/world/"+path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		r.Header.Set("Authorization", fmt.Sprintf("Bearer %064x", who))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d %s want %d", method, path, w.Code, w.Body, want)
		}
		return w
	}
	flightQuery := "?map_id=" + skyFlightWorldID
	call("PUT", "player"+flightQuery, "{}", 5, nil, 200)
	flightLobby := call("POST", "mountain"+flightQuery, `{"action":"open"}`, 5, nil, 200)
	var flightRace struct{ Room struct{ ID string } }
	if err := json.Unmarshal(flightLobby.Body.Bytes(), &flightRace); err != nil || flightRace.Room.ID == "" {
		t.Fatalf("flight mountain lobby missing: %s", flightLobby.Body.String())
	}
	call("PUT", "player", "{}", 5, nil, 200)
	call("POST", "mountain", fmt.Sprintf(`{"action":"state","room":%q}`, flightRace.Room.ID), 5, nil, 404)
	call("DELETE", "player", "", 5, nil, 204)
	call("DELETE", "player"+flightQuery, "", 5, nil, 204)
	call("POST", "mountain?map_id="+otherMapID, `{"action":"open"}`, 4, nil, 403)
	query := "?map_id=" + mapID
	call("PUT", "player"+query, "{}", 1, nil, 404)
	call("PUT", "player", "{}", 2, nil, 200)
	call("PUT", "map-visit", fmt.Sprintf(`{"mapId":%q,"position":[42,4,1],"quaternion":[0,0,0,1],"lease":"","seq":0}`, mapID), 1, owner, 200)
	var joined worldTestFrame
	if err := json.Unmarshal(call("PUT", "player"+query, `{"restore":true}`, 1, owner, 200).Body.Bytes(), &joined); err != nil {
		t.Fatal(err)
	}
	if len(joined.Peers) != 0 || joined.Self.Pose != [7]float64{42, 4, 1, 0, 0, 0, 1} {
		t.Fatalf("unexpected private map baseline: %+v", joined)
	}
	var neighbor worldTestFrame
	if err := json.Unmarshal(call("PUT", "player?map_id="+otherMapID, "{}", 4, nil, 200).Body.Bytes(), &neighbor); err != nil || len(neighbor.Peers) != 0 {
		t.Fatalf("other personal map saw peers: %+v, %v", neighbor, err)
	}
	// Two tabs of the same visitor can restore the same checkpoint. The second
	// car must get a free spawn while the first is still parked there.
	var second worldTestFrame
	if err := json.Unmarshal(call("PUT", "player"+query, `{"restore":true}`, 5, owner, 200).Body.Bytes(), &second); err != nil || second.Self.Pose == joined.Self.Pose {
		t.Fatalf("overlapping checkpoint spawn: %+v, %v", second, err)
	}
	call("DELETE", "player"+query, "", 5, owner, 204)
	call("GET", "identity?map_id=default", "", 1, owner, 409)
	if _, err := db.Exec("UPDATE personal_world_maps SET public=true WHERE id=$1", mapID); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(api)
	defer server.Close()
	dial := websocket.Dialer{Subprotocols: []string{"map-world", fmt.Sprintf("%064x", 3)}}
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/world/ws" + query + "&channel_id=" + strings.Repeat("a", 32)
	conn, _, err := dial.Dial(url, http.Header{"Origin": {server.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = conn.WriteJSON(map[string]bool{"restore": true}); err != nil {
		t.Fatal(err)
	}
	var guest worldTestFrame
	if err = conn.ReadJSON(&guest); err != nil {
		t.Fatal(err)
	}
	if len(guest.Peers) != 1 || guest.Peers[0].ID != joined.Self.ID || guest.Self.Pose == joined.Self.Pose {
		t.Fatalf("unexpected guest baseline: %+v", guest)
	}
	call("DELETE", "player"+query, "", 2, nil, 204)
	call("GET", "identity", "", 2, nil, 200)
	if _, err = db.Exec("UPDATE personal_world_maps SET public=false WHERE id=$1", mapID); err != nil {
		t.Fatal(err)
	}
	call("PUT", "player"+query, "{}", 3, nil, 404)
	call("GET", "identity"+query, "", 3, nil, 404)
	call("POST", "message"+query, `{"text":"hi","nonce":"n"}`, 3, nil, 404)
	conn.SetReadDeadline(time.Now().Add(6 * time.Second))
	if _, _, err = conn.ReadMessage(); !websocket.IsCloseError(err, websocket.ClosePolicyViolation) {
		t.Fatalf("revoked visitor remained connected: %v", err)
	}
	call("GET", "identity"+query, "", 1, owner, 200)
}

func TestSkyWorldPreservesFlightPoseOnJoinAndCoLocation(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run against Redis")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	defer client.Close()
	world := worldHandler{redis: client, key: fmt.Sprintf("test:flight:%d", time.Now().UnixNano()), mapID: "00000000000000000000000000009701", snapshots: &worldSnapshots{}}
	defer client.Del(context.Background(), world.keys()...)
	for _, id := range []string{"pilot", "guest", "pilot"} {
		var frame worldTestFrame
		result, failure := world.exchange(context.Background(), strings.NewReader(`{"pose":[21,-4,8,0,0,0,1]}`), id, [32]byte{})
		if failure != nil {
			t.Fatal(failure)
		}
		if err := json.Unmarshal([]byte(result), &frame); err != nil {
			t.Fatal(err)
		}
		if frame.Blocked || frame.Self.Pose != [7]float64{21, -4, 8, 0, 0, 0, 1} {
			t.Fatalf("drone got car spawn or collision: %+v", frame)
		}
		if id == "guest" && (len(frame.Peers) != 1 || frame.Peers[0].ID != "pilot" || frame.Peers[0].Pose != frame.Self.Pose) {
			t.Fatalf("missing pilot: %+v", frame)
		}
	}
}
