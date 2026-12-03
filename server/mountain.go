package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Each station gives the chainage, surface elevation and signed curvature of the following segment.
var mountainRoute = [][3]float64{
	{0, 4, 0}, {75, 8, .027}, {140, 24, 0}, {195, 35, -.036}, {265, 47, 0},
	{318, 38, 0}, {344, 46, 0}, {360, 44, 0}, {425, 57, .032}, {508, 77, 0},
	{575, 67, -.022}, {639, 72, 0}, {665, 85, 0}, {685, 81, 0}, {745, 94, -.039},
	{814, 111, 0}, {870, 119, .017}, {930, 130, 0},
}
var bridgeGaps = [][2]float64{{344, 360}, {665, 685}}

const summit = 930
const mountainLimit = 285000

func bound(v, l, h float64) float64 { return math.Max(l, math.Min(h, v)) }
func segment(s float64) (height, grade, curve float64) {
	i := sort.Search(len(mountainRoute)-1, func(i int) bool { return mountainRoute[i+1][0] > s })
	if i >= len(mountainRoute)-1 {
		i = len(mountainRoute) - 2
	}
	a, b := mountainRoute[i], mountainRoute[i+1]
	grade = (b[1] - a[1]) / (b[0] - a[0])
	return a[1] + (s-a[0])*grade, grade, a[2]
}

type trailInput struct {
	Gas, Brake, Steer float64
	Boost, Park       bool
}
type trailProfile struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Body  string `json:"body"`
	Tire  string `json:"tire"`
	Cyber bool   `json:"cyberTruck"`
	Last  int64  `json:"last,omitempty"`
}
type trailCar struct {
	trailProfile
	S, D, H, Yaw, Pitch, Speed               float64
	Air, Low                                 bool
	Finish                                   int64
	HornAt                                   int64
	nextOil                                  bool
	Slots                                    [2]trailItem
	NitroUntil, SlipUntil, BumpAt, StickerAt int64
	Sticker                                  string
	slipSign                                 float64
	Left                                     bool
	lastSeen, lastInput                      int64
	control                                  trailInput
	vz                                       float64
}

func (p *trailCar) step(dt float64, now int64) {
	if p.Finish != 0 || p.Left {
		return
	}
	c := p.control
	if now-p.lastInput > 750 {
		c = trailInput{}
	}
	_, grade, curve := segment(p.S)
	grip := 1.
	if p.Air {
		grip = .12
	}
	power, topSpeed := 17., 28.
	if c.Boost {
		power, topSpeed = 23, 34
	}
	if p.NitroUntil > now {
		power, topSpeed = 33, 42
		c.Gas = 1
	}
	if p.SlipUntil > now {
		c.Steer = c.Steer*.2 + p.slipSign*.64
	}
	engine := power*c.Gas - 19*c.Brake
	if p.Low {
		engine *= .65
	}
	p.Speed = bound(p.Speed+(engine-grade*7*math.Cos(p.Yaw))*dt*grip, -6, topSpeed)
	p.Speed -= math.Copysign(math.Min(math.Abs(p.Speed), (1.8+math.Abs(p.Speed)*.07)*dt), p.Speed)
	if c.Park && !p.Air {
		p.Speed -= math.Copysign(math.Min(math.Abs(p.Speed), 48*dt), p.Speed)
	}
	ds := p.Speed * math.Cos(p.Yaw) * dt
	p.Yaw = math.Remainder(p.Yaw+c.Steer*1.55*bound(p.Speed/8, -1, 1)*dt*grip-curve*ds, 2*math.Pi)
	crossing := p.S + ds - summit
	p.S = bound(p.S+ds, -8, summit)
	p.D += math.Sin(p.Yaw) * p.Speed * dt
	if math.Abs(p.D) > 5.6 {
		p.D = bound(p.D, -5.6, 5.6)
		p.Speed *= math.Exp(-4 * dt)
	}
	surface, nextGrade, _ := segment(p.S)
	floor := surface
	for _, g := range bridgeGaps {
		switch {
		case p.S >= g[0] && p.S < g[1]:
			floor -= 9
			if !p.Low {
				p.Air = true
			}
		case p.S >= g[1] && p.S < g[1]+28:
			if p.Air && !p.Low && p.H < surface-.7 {
				p.Low = true
				p.Speed *= .8
			}
			if p.Low {
				floor -= 9 * (1 - (p.S-g[1])/28)
				nextGrade += 9. / 28
			}
		}
	}
	if p.Air {
		p.vz -= 12 * dt
		p.H += p.vz * dt
		p.Pitch = math.Atan2(p.vz, math.Max(6, math.Abs(p.Speed)))
		if p.H <= floor {
			p.Air = false
		}
	}
	if !p.Air {
		p.Low = floor < surface-.01
	}
	if !p.Air {
		p.H = floor
		p.Pitch = math.Atan(nextGrade * math.Cos(p.Yaw))
		p.vz = nextGrade * p.Speed * math.Cos(p.Yaw)
	}
	if p.S >= summit {
		p.Finish = now - int64(bound(crossing/math.Max(ds, .001), 0, 1)*dt*1000)
		p.Speed = 0
	}
}

type trailRoom struct {
	Boxes         []trailBox
	Oil           []trailOil
	contact       [8][8]int64
	itemSerial    int
	ID, Host      string
	Cars          []*trailCar
	Start, End    int64
	Done          bool
	channel       string
	expires, last int64
	invitations   map[string]int64
}

func (r *trailRoom) car(id string) *trailCar {
	for _, p := range r.Cars {
		if p.ID == id {
			return p
		}
	}
	return nil
}
func gridSlot(i int) (s, d float64) { return -float64(i/4) * 3, float64(i%4)*2.7 - 4.05 }

func (r *trailRoom) add(p trailProfile) {
	// Repack the grid after a lobby departure to keep every car in a distinct slot.
	for i, car := range r.Cars {
		car.S, car.D = gridSlot(i)
		car.H, _, _ = segment(car.S)
	}
	s, d := gridSlot(len(r.Cars))
	h, _, _ := segment(s)
	p.Last = 0
	r.Cars = append(r.Cars, &trailCar{trailProfile: p, D: d, S: s, H: h})
}
func (r *trailRoom) advance(now int64) {
	if r.Start == 0 || r.Done {
		return
	}
	end := min(now, r.End)
	for r.last < end {
		next := min(end, r.last+40)
		dt := float64(next-r.last) / 1000
		finished := true
		var before [8]float64
		for i, p := range r.Cars {
			before[i] = p.S
			p.step(dt, next)
			finished = finished && (p.Finish != 0 || p.Left)
		}
		r.interact(before[:len(r.Cars)], next)
		r.last = next
		if finished {
			r.Done = true
			break
		}
	}
	if now >= r.End {
		r.Done = true
	}
}

type trailService struct {
	sync.Mutex
	rooms map[string]*trailRoom
}

func (world worldHandler) trailPlayer(ctx context.Context, id string) (trailProfile, error) {
	var p trailProfile
	raw, err := world.redis.HGet(ctx, world.key, id).Bytes()
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(raw, &p); err != nil {
		return p, err
	}
	if p.Last < time.Now().UnixMilli()-12000 {
		return p, redis.Nil
	}
	return p, nil
}
func (world worldHandler) mountainAction(ctx context.Context, w http.ResponseWriter, r *http.Request, id string) {
	var req struct {
		Action, Room, Target string
		Input                trailInput
	}
	if !readWorldJSON(w, r, 2048, &req) || !validTrailInput(req.Input) {
		http.Error(w, "无效操作", 400)
		return
	}
	me, err := world.trailPlayer(ctx, id)
	if err == nil && req.Action == "invite" {
		_, err = world.trailPlayer(ctx, req.Target)
	}
	if err != nil {
		if errors.Is(err, redis.Nil) {
			http.Error(w, "车手已离开当前地图频道", 409)
		} else {
			http.Error(w, "频道连接中断", 503)
		}
		return
	}
	service := world.trails
	service.Lock()
	defer service.Unlock()
	now := time.Now().UnixMilli()
	var mine *trailRoom
	targetBusy := false
	var invitations []map[string]string
	for key, r := range service.rooms {
		if r.expires < now {
			delete(service.rooms, key)
			continue
		}
		if r.channel != world.key {
			continue
		}
		if r.Start == 0 {
			r.Cars = slices.DeleteFunc(r.Cars, func(p *trailCar) bool { return now-p.lastSeen > 90000 })
			if len(r.Cars) == 0 {
				delete(service.rooms, key)
				continue
			}
			if r.car(r.Host) == nil {
				r.Host = r.Cars[0].ID
			}
		}
		if req.Action == "invite" {
			if guest := r.car(req.Target); guest != nil && !guest.Left && (r.Start != 0 || len(r.Cars) > 1) {
				targetBusy = true
			}
		}
		if driver := r.car(id); driver != nil && !driver.Left {
			mine = r
		}
		if r.Start == 0 && r.invitations[id] > now && len(r.Cars) < 8 {
			invitations = append(invitations, map[string]string{"room": r.ID, "name": r.car(r.Host).Name})
		}
	}
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	if req.Action == "inbox" {
		enc.Encode(invitations)
		return
	}
	room := service.rooms[req.Room]
	if room != nil && room.channel != world.key {
		room = nil
	}
	switch req.Action {
	case "open":
		room = mine
		if room == nil {
			if len(service.rooms) >= 1024 {
				http.Error(w, "发车区已满", 503)
				return
			}
			room = &trailRoom{ID: raceKey(), Host: id, channel: world.key, invitations: map[string]int64{}, expires: now + 120000}
			room.add(me)
			service.rooms[room.ID] = room
		}
	case "join", "decline":
		if room == nil || room.Start != 0 || room.invitations[id] <= now {
			http.Error(w, "邀请已失效", 409)
			return
		}
		if req.Action == "decline" {
			delete(room.invitations, id)
			enc.Encode(true)
			return
		}
		if mine != nil && mine != room && mine.Start == 0 && mine.Host == id && len(mine.Cars) == 1 && len(room.Cars) < 8 {
			// Accepting an invitation replaces a private empty staging grid.
			delete(service.rooms, mine.ID)
			mine = nil
		}
		if mine != nil && mine != room {
			http.Error(w, "请先退出当前发车区", 409)
			return
		}
		if len(room.Cars) >= 8 {
			http.Error(w, "发车区已满", 409)
			return
		}
		if room.car(id) == nil {
			room.add(me)
		}
		delete(room.invitations, id)
	default:
		if room == nil || room != mine {
			http.Error(w, "已离开发车区", 404)
			return
		}
	}
	room.advance(now)
	p := room.car(id)
	p.lastSeen = now
	switch req.Action {
	case "open", "join", "state":
	case "leave":
		if room.Start != 0 {
			p.Left = true
			p.Speed = 0
			if !slices.ContainsFunc(room.Cars, func(p *trailCar) bool { return !p.Left }) {
				delete(service.rooms, room.ID)
			}
			enc.Encode(true)
			return
		}
		for i, car := range room.Cars {
			if car.ID == id {
				room.Cars = append(room.Cars[:i], room.Cars[i+1:]...)
				break
			}
		}
		if len(room.Cars) == 0 {
			delete(service.rooms, room.ID)
		} else if room.Host == id {
			room.Host = room.Cars[0].ID
		}
		enc.Encode(true)
		return
	case "invite":
		if room.Host != id || req.Target == id || room.car(req.Target) != nil || room.Start != 0 || len(room.Cars) >= 8 {
			http.Error(w, "目前无法邀请该车手", 409)
			return
		}
		if targetBusy {
			http.Error(w, "这位车手已在另一场比赛中", 409)
			return
		}
		for guest, until := range room.invitations {
			if until <= now {
				delete(room.invitations, guest)
			}
		}
		room.invitations[req.Target] = now + 60000
	case "start":
		if room.Host != id || len(room.Cars) < 2 || room.Start != 0 {
			http.Error(w, "需要房主和至少两辆车才能发车", 409)
			return
		}
		room.stockTrack()
		room.Start = now + 3000
		room.last = room.Start
		room.End = room.Start + mountainLimit
		room.expires = room.End + 120000
	case "drive", "recover", "horn":
		room.play(p, trailCommand{Action: req.Action, Input: req.Input}, now)
	default:
		http.Error(w, "未知操作", 400)
		return
	}
	if room.Start == 0 {
		room.expires = now + 120000
	}
	reply := map[string]any{"room": room, "me": id, "now": now}
	if req.Action == "open" || req.Action == "join" {
		reply["route"] = mountainRoute
		reply["gaps"] = bridgeGaps
	}
	enc.Encode(reply)
}

type trailCommand struct {
	Action     string
	Input      trailInput
	Slot, Item int
	Sticker    string
}

func (room *trailRoom) play(p *trailCar, cmd trailCommand, now int64) string {
	if room.Done || room.Start == 0 || now < room.Start || p.Finish != 0 || p.Left {
		return ""
	}
	switch cmd.Action {
	case "drive":
		p.control = cmd.Input
		p.lastInput = now
	case "horn":
		if now-p.HornAt >= 900 {
			p.HornAt = now
			if !p.Air && !p.Low {
				p.vz += 4.5
				p.Air = true
			}
		}
	case "recover":
		p.S = math.Max(0, p.S-10)
		for _, g := range bridgeGaps {
			if p.S >= g[0]-5 && p.S <= g[1]+28 {
				p.S = g[0] - 25
			}
		}
		p.H, _, _ = segment(p.S)
		p.D = 0
		p.Yaw = 0
		p.Pitch = 0
		p.Speed = 0
		p.Air = false
		p.Low = false
		p.vz = 0
	case "use":
		return room.useItem(p, cmd.Slot, cmd.Item, now)
	case "sticker":
		if !slices.Contains([]string{"wave", "boost", "bonk", "pitstop", "heart"}, cmd.Sticker) {
			return "无效表情"
		}
		if now-p.StickerAt >= 850 {
			p.Sticker = cmd.Sticker
			p.StickerAt = now
		}
	default:
		return "未知比赛操作"
	}
	return ""
}
