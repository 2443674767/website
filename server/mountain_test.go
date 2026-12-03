package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/redis/go-redis/v9"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMountainJumpsAndDeadline(t *testing.T) {
	car := &trailCar{S: 335, Speed: 28, H: 43}
	fly, land := false, false
	for i := int64(1); i < 110; i++ {
		car.control.Gas = 1
		car.lastInput = i * 40
		car.step(.04, i*40)
		fly = fly || car.Air
		land = land || fly && !car.Air
	}
	if !fly || !land || car.Low || car.S < 385 {
		t.Fatalf("fast bridge crossing: %+v", car)
	}
	slow := &trailCar{S: 343.9, Speed: 2, H: 46}
	for i := int64(1); i < 55; i++ {
		slow.step(.04, i*40)
	}
	if !slow.Low || slow.Air {
		t.Fatalf("slow approach should land in the ravine: %+v", slow)
	}
	car.S = 929.7
	car.Speed = 22
	car.Yaw = 0
	car.step(.04, 9000)
	if car.Finish <= 8960 || car.Finish > 9000 {
		t.Fatal("missing finish")
	}
	room := trailRoom{Start: 1000, End: 1000 + mountainLimit, last: 1000, Cars: []*trailCar{car, slow}}
	room.advance(room.End + 12000)
	if !room.Done || room.last != room.End || room.End-room.Start+3000 >= 300000 {
		t.Fatal("invalid deadline")
	}
}

func TestMountainRoomAccess(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	defer client.Close()
	base := fmt.Sprintf("trail-test-%d", time.Now().UnixNano())
	world := worldHandler{key: base, redis: client, trails: &trailService{rooms: make(map[string]*trailRoom)}}
	other := world
	other.key += ":other"
	ctx := context.Background()
	defer client.Del(ctx, base, other.key)
	for i := 0; i < 10; i++ {
		id := fmt.Sprint(i)
		p, _ := json.Marshal(trailProfile{ID: id, Name: "车手" + id, Body: "green", Last: time.Now().UnixMilli()})
		client.HSet(ctx, base, id, p)
		client.HSet(ctx, other.key, id, p)
	}
	call := func(service worldHandler, id, action, room, target string, want int) map[string]any {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"action": action, "room": room, "target": target})
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/world/mountain", strings.NewReader(string(body)))
		service.mountainAction(ctx, w, r, id)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", id, action, w.Code, w.Body.String())
		}
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	out := call(world, "0", "open", "", "", 200)
	id := out["room"].(map[string]any)["ID"].(string)
	call(world, "0", "start", id, "", 409)
	call(world, "1", "join", id, "", 409)
	call(world, "0", "invite", id, "1", 200)
	call(other, "1", "join", id, "", 409)
	for i := 1; i <= 7; i++ {
		driver := fmt.Sprint(i)
		call(world, "0", "invite", id, driver, 200)
		call(world, driver, "join", id, "", 200)
	}
	call(world, "0", "invite", id, "8", 409)
	call(world, "1", "start", id, "", 409)
	call(world, "0", "start", id, "", 200)
	call(world, "9", "drive", id, "", 404)
}

func TestMountainFullCourse(t *testing.T) {
	car := trailCar{}
	seen := [2]bool{}
	for i := int64(1); i*40 < mountainLimit; i++ {
		_, _, curve := segment(car.S)
		car.control = trailInput{Gas: 1, Steer: bound((curve*car.Speed-car.Yaw*1.8-car.D*.08)/1.55, -1, 1)}
		car.lastInput = i * 40
		car.step(.04, i*40)
		for j, g := range bridgeGaps {
			if car.S >= g[0] && car.S < g[1] && car.Air {
				seen[j] = true
			}
		}
		if car.Finish > 0 {
			break
		}
	}
	if car.Finish == 0 || !seen[0] || !seen[1] || car.H < 129 {
		t.Fatalf("failed summit run: %+v, jumps %v", car, seen)
	}
}
