package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
)

func TestTrailTwoSlotsLeaveFullBoxForNextCar(t *testing.T) {
	a, b := &trailCar{}, &trailCar{}
	a.ID = "a"
	b.ID = "b"
	room := trailRoom{Cars: []*trailCar{a, b}, Boxes: []trailBox{{S: 1}, {S: 2}, {S: 3}, {S: 4}}}
	for s := 1; s <= 2; s++ {
		a.S = float64(s) + .1
		room.pickups([]float64{a.S - 1, 0}, int64(s*100))
	}
	if a.emptySlot() != -1 {
		t.Fatal("expected two occupied slots")
	}
	a.S = 3.1
	room.pickups([]float64{2.1, 0}, 300)
	if room.Boxes[2].Ready != 0 {
		t.Fatal("full car consumed the box")
	}
	b.S = 3.2
	room.pickups([]float64{3.1, 2.8}, 340)
	if b.Slots[0].ID == 0 || room.Boxes[2].Ready <= 340 {
		t.Fatal("following car missed the available box")
	}
	spent, kept := a.Slots[0], a.Slots[1]
	if msg := room.useItem(a, 0, spent.ID, 350); msg != "" {
		t.Fatal(msg)
	}
	a.S = 4.2
	room.pickups([]float64{3.1, 3.2}, 400)
	if a.Slots[1] != kept || a.Slots[0].ID <= spent.ID {
		t.Fatal("did not refill only the freed slot")
	}
	if room.useItem(a, 0, spent.ID, 450) == "" {
		t.Fatal("duplicate command spent the replacement item")
	}
}

func TestTrailContactsAndOil(t *testing.T) {
	lead, chaser := &trailCar{S: 20, Speed: 10}, &trailCar{S: 18.8, Speed: 24}
	lead.ID = "lead"
	chaser.ID = "chaser"
	room := trailRoom{Cars: []*trailCar{lead, chaser}}
	room.interact([]float64{20, 18}, 1000)
	if lead.Speed <= 10 || chaser.Speed >= 24 || lead.BumpAt != 1000 {
		t.Fatal("missing rear impact")
	}
	lead.Slots = [2]trailItem{{"oil", 3}, {"nitro", 4}}
	if room.useItem(lead, 0, 3, 1010) != "" || len(room.Oil) != 1 {
		t.Fatal("missing oil")
	}
	chaser.S = room.Oil[0].S
	chaser.H = room.Oil[0].H
	room.interact([]float64{20, chaser.S}, 1030)
	if chaser.SlipUntil <= 1030 || lead.SlipUntil != 0 || len(room.Oil) != 0 {
		t.Fatal("oil did not affect the following car")
	}
	room.useItem(lead, 1, 4, 1040)
	if lead.NitroUntil <= 1040 {
		t.Fatal("missing timed boost")
	}
	lead.S = chaser.S
	lead.D = 1
	chaser.D = .1
	lead.H = chaser.H
	room.interact([]float64{lead.S, chaser.S}, 2000)
	if lead.D <= 1 || chaser.D >= .1 {
		t.Fatal("missing side separation")
	}
}

func TestTrailSocketPublishesToIdlePeer(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	defer client.Close()
	now := time.Now().UnixMilli()
	key := "test:trailws:" + raceKey()
	defer client.Del(context.Background(), key)
	room := &trailRoom{ID: raceKey(), channel: key, Start: now - 100, End: now + 20000, last: now, expires: now + 30000}
	world := worldHandler{key: key, redis: client, trails: &trailService{rooms: map[string]*trailRoom{room.ID: room}}}
	srv := httptest.NewServer(world)
	defer srv.Close()
	var sockets []*websocket.Conn
	for _, digit := range []string{"1", "2"} {
		token := strings.Repeat(digit, 64)
		raw, _ := hex.DecodeString(token)
		sum := sha256.Sum256(raw)
		p := trailProfile{ID: hex.EncodeToString(sum[:16]), Last: now}
		data, _ := json.Marshal(p)
		client.HSet(context.Background(), key, p.ID, data)
		world.trails.Lock()
		room.add(p)
		world.trails.Unlock()
		d := websocket.Dialer{Subprotocols: []string{worldSocketProtocol, token}}
		ws, _, err := d.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/api/world/ws?trail_room="+room.ID, http.Header{"Origin": {srv.URL}})
		if err != nil {
			t.Fatal(err)
		}
		defer ws.Close()
		sockets = append(sockets, ws)
	}
	if err := sockets[0].WriteJSON(trailCommand{Action: "sticker", Sticker: "heart"}); err != nil {
		t.Fatal(err)
	}
	sockets[1].SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		var msg struct{ Room trailRoom }
		if err := sockets[1].ReadJSON(&msg); err != nil {
			t.Fatal(err)
		}
		if msg.Room.Cars[0].Sticker == "heart" {
			break
		}
	}
}

func TestTrailContestedPickup(t *testing.T) {
	first, second := &trailCar{S: 50.3}, &trailCar{S: 50.7}
	room := trailRoom{Cars: []*trailCar{first, second}, Boxes: []trailBox{{S: 50}}}
	// The second driver crosses halfway through this step, before the first (70%).
	room.pickups([]float64{49.3, 49.3}, 12000)
	if first.Slots[0].ID != 0 || second.Slots[0].ID == 0 {
		t.Fatal("one box must go only to the first eligible crossing")
	}
}
