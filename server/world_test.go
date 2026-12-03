package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

type worldTestPlayer struct {
	ID   string
	Name string
	Body string
	Tire string
	Pose [7]float64
}

type worldTestFrame struct {
	Self    worldTestPlayer
	Peers   []worldTestPlayer
	Spawned bool
	Blocked bool
}

func TestWorldConcurrentVisitors(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run against Redis")
	}
	first := redis.NewClient(&redis.Options{Addr: addr})
	second := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { first.Close(); second.Close() })
	key := fmt.Sprintf("test:world:%d", time.Now().UnixNano())
	t.Cleanup(func() { first.Del(context.Background(), key, key+":leases", key+":x", key+":y") })
	handlers := []http.Handler{worldHandler{redis: first, key: key, snapshots: &worldSnapshots{}}, worldHandler{redis: second, key: key, snapshots: &worldSnapshots{}}}
	request := func(index int, method string, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/world/player", bytes.NewBufferString(body))
		r.Header.Set("Authorization", fmt.Sprintf("Bearer %064x", index+1))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handlers[index%2].ServeHTTP(w, r)
		return w
	}
	exchange := func(index int, body string) (frame worldTestFrame) {
		w := request(index, http.MethodPut, body)
		if w.Code != 200 {
			t.Errorf("player %d: HTTP %d %s", index, w.Code, w.Body)
		} else if err := json.Unmarshal(w.Body.Bytes(), &frame); err != nil {
			t.Errorf("decode player %d: %v", index, err)
		}
		return
	}

	const visitors = 256
	var frames [visitors]worldTestFrame
	var group sync.WaitGroup
	for i := range frames {
		group.Add(1)
		go func() { defer group.Done(); frames[i] = exchange(i, `{"nearby":true}`) }()
	}
	group.Wait()
	names := make(map[string]bool)
	for i, f := range frames {
		if !f.Spawned || !strings.HasPrefix(f.Self.Name, "游客") || names[f.Self.Name] || f.Self.Body == "" || f.Self.Tire == "" {
			t.Fatalf("invalid guest profile: %+v", f)
		}
		names[f.Self.Name] = true
		for _, other := range frames[:i] {
			if math.Hypot(f.Self.Pose[0]-other.Self.Pose[0], f.Self.Pose[1]-other.Self.Pose[1]) < 2.7 {
				t.Fatal("overlapping spawn positions")
			}
		}
	}
	if w := request(visitors, http.MethodPut, "{}"); w.Code != http.StatusTooManyRequests {
		t.Fatalf("room at capacity: HTTP %d", w.Code)
	}
	move := func(index int, x, y, z float64, teleport bool) worldTestFrame {
		return exchange(index, fmt.Sprintf(`{"pose":[%g,%g,%g,0,0,0,1],"teleport":%t}`, x, y, z, teleport))
	}
	if frame := move(0, -4, -10, 1, true); frame.Blocked || frame.Spawned || len(frame.Peers) != visitors-1 || frame.Self.Name != frames[0].Self.Name {
		t.Fatalf("two API instances did not share the same room: %+v", frame)
	}
	move(1, 0, -10, 1, true)
	if frame := move(0, 4, -10, 1, false); !frame.Blocked || frame.Self.Pose[0] > -2.08 || frame.Self.Pose[0] < -2.2 {
		t.Fatalf("car tunneled through another car: %+v", frame)
	}
	if frame := move(0, 0, -10, 1, true); !frame.Blocked {
		t.Fatal("teleport into an occupied spot was accepted")
	}
	move(0, -4, -8.8, 1, true)
	if frame := move(0, 4, -8.8, 1, false); frame.Blocked {
		t.Fatal("car could not pass in the next lane")
	}
	move(0, 0, -8.9, 1, true)
	if frame := exchange(0, `{"pose":[0,-8.9,1,0,0,0.08716,0.99619]}`); !frame.Blocked {
		t.Fatal("car rotated into the vehicle beside it")
	}
	if frame := exchange(0, `{"pose":[0,-8.7,1,0,0,0.08716,0.99619]}`); frame.Blocked {
		t.Fatal("car could not turn while moving clear of the vehicle beside it")
	}
	move(0, -4, -10, 5, true)
	if frame := move(0, 4, -10, 5, false); frame.Blocked {
		t.Fatal("high jump was blocked by a car far below")
	}

	move(0, -4, -14, 1, true)
	move(1, 4, -14, 1, true)
	var contest [2]worldTestFrame
	for i := range contest {
		group.Add(1)
		go func() { defer group.Done(); contest[i] = move(i, 0, -14, 1, false) }()
	}
	group.Wait()
	if contest[0].Blocked == contest[1].Blocked {
		t.Fatal("exactly one player can enter the requested position")
	}
	if w := request(1, http.MethodDelete, ""); w.Code != http.StatusNoContent {
		t.Fatalf("leave: HTTP %d", w.Code)
	}
	if frame := exchange(0, "{}"); len(frame.Peers) != visitors-2 {
		t.Fatalf("departed vehicle still present: %d peers", len(frame.Peers))
	}
	if w := request(0, http.MethodPut, `{"pose":[0,0,0,0,0,0,0]}`); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid quaternion: HTTP %d", w.Code)
	}
	// Simulate a tab that lost connectivity without sending DELETE.
	ctx := context.Background()
	staleID := frames[2].Self.ID
	state, err := first.HGet(ctx, key, staleID).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	var stale map[string]any
	if err := json.Unmarshal(state, &stale); err != nil {
		t.Fatal(err)
	}
	stale["last"] = 1
	expired, err := json.Marshal(stale)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.HSet(ctx, key, staleID, expired).Err(); err != nil {
		t.Fatal(err)
	}
	if err := first.ZAdd(ctx, key+":leases", redis.Z{Score: 1, Member: staleID}).Err(); err != nil {
		t.Fatal(err)
	}
	if frame := exchange(visitors, "{}"); !frame.Spawned || len(frame.Peers) != visitors-2 {
		t.Fatalf("expired vehicle did not free a slot: %d peers", len(frame.Peers))
	}
	if first.HExists(ctx, key, staleID).Val() {
		t.Fatal("expired vehicle was not removed from Redis")
	}

}

func TestWorldPeerDeltasAndOverview(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run against Redis")
	}
	ctx := context.Background()
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { client.Close() })
	key := fmt.Sprintf("test:directions:%d", time.Now().UnixNano())
	t.Cleanup(func() { client.Del(ctx, key, key+":leases", key+":x", key+":y") })
	first := worldHandler{redis: client, key: key, snapshots: &worldSnapshots{}}
	second := worldHandler{redis: client, key: key, snapshots: &worldSnapshots{}}
	type result struct {
		Self       worldVehicle
		Peers      []worldVehicle
		PeerCursor string
		PeerDelta  bool
		Poses      [][]json.RawMessage
		Departed   []string
		Overview   []worldMarker
	}
	call := func(h worldHandler, id int, body string) result {
		t.Helper()
		r := httptest.NewRequest(http.MethodPut, "/api/world/player", strings.NewReader(body))
		r.Header.Set("Authorization", fmt.Sprintf("Bearer %064x", id))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("HTTP %d: %s", w.Code, w.Body)
		}
		var frame result
		if err := json.Unmarshal(w.Body.Bytes(), &frame); err != nil {
			t.Fatal(err)
		}
		return frame
	}
	// Populate through a second API instance and simulate upgrading a live legacy room.
	for i := 1; i <= 48; i++ {
		call(second, i, `{"nearby":true}`)
	}
	keyParts := []string{key + ":leases", key + ":x", key + ":y"}
	if err := client.Del(ctx, keyParts...).Err(); err != nil {
		t.Fatal(err)
	}
	current := call(first, 1, `{"nearby":true,"overview":true,"peerCursor":"0"}`)
	if len(current.Peers) != 32 || len(current.Overview) != 48 || current.PeerDelta || current.PeerCursor == "" {
		t.Fatalf("invalid initial view: peers=%d overview=%d", len(current.Peers), len(current.Overview))
	}
	for _, part := range keyParts {
		if client.ZCard(ctx, part).Val() != 48 {
			t.Fatal("index rebuild incomplete")
		}
	}
	update := func(handler worldHandler, f result) result {
		return call(handler, 1, fmt.Sprintf(`{"nearby":true,"peerCursor":%q}`, f.PeerCursor))
	}
	empty := update(first, current)
	if !empty.PeerDelta || len(empty.Peers)+len(empty.Poses)+len(empty.Departed) != 0 || empty.Self.UpdatedAt != current.Self.UpdatedAt {
		t.Fatal("heartbeat changed visible car poses")
	}
	member := call(second, 2, `{"nearby":true}`).Self
	call(second, 2, fmt.Sprintf(`{"nearby":true,"pose":[%g,%g,12,0,0,0,1]}`, member.Pose[0]+0.05, member.Pose[1]))
	clearSnapshot := func() { first.snapshots.mu.Lock(); first.snapshots.until = time.Time{}; first.snapshots.mu.Unlock() }
	clearSnapshot()
	moved := update(first, empty)
	if !moved.PeerDelta || len(moved.Poses) != 1 || len(moved.Poses[0]) != 11 || string(moved.Poses[0][0]) != fmt.Sprintf("%q", member.ID) {
		t.Fatalf("invalid pose delta: %v", moved.Poses)
	}
	call(second, 2, `{"nearby":true,"teleport":true,"pose":[100,100,12,0,0,0,1]}`)
	clearSnapshot()
	gone := update(first, moved)
	if len(gone.Departed) != 1 || gone.Departed[0] != member.ID || len(gone.Peers) != 1 {
		t.Fatal("neighbor change failed to remove and replace one vehicle")
	}
	second.snapshots.until = time.Time{}
	for _, f := range []result{update(first, empty), update(second, gone)} {
		if f.PeerDelta || len(f.Peers) != 32 || f.PeerCursor == "" {
			t.Fatal("lost response or API instance change did not restore a full view")
		}
	}
}

func TestCompactPosePreservesOrderAndPrecision(t *testing.T) {
	prior := worldVehicle{Pose: [7]float64{2, 3, 1, 0, 0, 0, 1}, MotionEpoch: 1000, UpdatedAt: 1060}
	current := prior
	current.Pose[1] = 3.25
	current.Pose[5] = 0.00012
	current.Steering = -0.31
	current.MotionEpoch = 1100
	current.UpdatedAt = 1120
	row := compactPose(13, 1111, prior, current)
	var values []float64
	if err := json.Unmarshal(row, &values); err != nil {
		t.Fatal(err)
	}
	want := []float64{13, -9, 2 + 32 + 128 + 256, 3.25, 0.00012, -0.31, 1100}
	if !slices.Equal(values, want) {
		t.Fatalf("got %s, want %v", row, want)
	}
	if row := string(compactPose(0, 1060, prior, prior)); row != "[0,0,0]" {
		t.Fatal(row)
	}
}

func TestWorldOverviewGuestDirectory(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run against Redis")
	}
	ctx := context.Background()
	client := redis.NewClient(&redis.Options{Addr: addr})
	key := fmt.Sprintf("test:overview-directory:%d", time.Now().UnixNano())
	t.Cleanup(func() { client.Del(ctx, key); client.Close() })
	save := func(id, name, body string, x float64) {
		t.Helper()
		data, err := json.Marshal(struct {
			worldVehicle
			Last int64 `json:"last"`
		}{worldVehicle{ID: id, Name: name, Body: body, Pose: [7]float64{x, 0, 0, 0, 0, 0, 1}}, 1000})
		if err != nil {
			t.Fatal(err)
		}
		if err := client.HSet(ctx, key, id, data).Err(); err != nil {
			t.Fatal(err)
		}
	}
	type overviewFrame struct {
		Overview        []float64
		OverviewVersion string
		OverviewGuests  [][3]string
		OwnMarker       int
		Online          int
		Peers           []worldVehicle
	}
	read := func(overview bool, version string) overviewFrame {
		t.Helper()
		// Use a fresh API cache each time, as can happen across instances.
		handler := worldHandler{key: key, redis: client, snapshots: &worldSnapshots{}}
		result, err := handler.addPeers(ctx, `{"self":{"id":"b"},"serverTime":1000,"online":2}`,
			worldInput{Nearby: true, Compact: true, Overview: overview, OverviewVersion: version})
		if err != nil {
			t.Fatal(err)
		}
		var frame overviewFrame
		if err := json.Unmarshal([]byte(result), &frame); err != nil {
			t.Fatal(err)
		}
		return frame
	}
	save("b", "游客02", "orange", 0)
	save("a", "游客01", "blue", 100)
	initial := read(true, "0")
	if initial.OverviewVersion == "" || initial.Online != 2 || len(initial.Peers) != 0 || initial.OwnMarker != 1 ||
		!slices.Equal(initial.Overview, []float64{100, 0, 0, 0}) ||
		!slices.Equal(initial.OverviewGuests, [][3]string{{"a", "游客01", "blue"}, {"b", "游客02", "orange"}}) {
		t.Fatalf("misaligned initial map frame: %+v", initial)
	}
	save("a", "游客01", "blue", 101)
	moved := read(true, initial.OverviewVersion)
	if moved.OverviewVersion != initial.OverviewVersion || moved.OverviewGuests != nil || moved.Overview[0] != 101 {
		t.Fatalf("movement invalidated or desynchronized guest identities: %+v", moved)
	}
	if err := client.HDel(ctx, key, "a").Err(); err != nil {
		t.Fatal(err)
	}
	save("c", "游客03", "red", 150)
	replaced := read(true, moved.OverviewVersion)
	if replaced.OverviewVersion == moved.OverviewVersion || replaced.OwnMarker != 0 ||
		!slices.Equal(replaced.Overview, []float64{0, 0, 150, 0}) ||
		!slices.Equal(replaced.OverviewGuests, [][3]string{{"b", "游客02", "orange"}, {"c", "游客03", "red"}}) {
		t.Fatalf("same-size guest replacement reused directory: %+v", replaced)
	}
	save("c", "游客03-2", "green", 150)
	changed := read(true, replaced.OverviewVersion)
	if changed.OverviewVersion == replaced.OverviewVersion || len(changed.OverviewGuests) != 2 ||
		changed.OverviewGuests[1] != [3]string{"c", "游客03-2", "green"} {
		t.Fatalf("profile edit reused directory: %+v", changed)
	}
	for _, frame := range []overviewFrame{read(false, "0"), read(true, "")} {
		if frame.OverviewVersion != "" || frame.OverviewGuests != nil {
			t.Fatal("unrequested map directory in vehicle update")
		}
	}
	if (&worldInput{OverviewVersion: strings.Repeat("a", 65)}).valid() {
		t.Fatal("accepted an overlong overview version")
	}
}
