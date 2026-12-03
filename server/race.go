package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"math"
	"mime"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const lapMeters = 900
const raceLaps = 3
const sectorMeters = 150

var racingLine = []int{1, 0, 2, 0, 1, 2}

type raceDriver struct {
	ID       int     `json:"id"`
	Name     string  `json:"name"`
	Lane     int     `json:"lane"`
	Distance float64 `json:"distance"`
	Finish   float64 `json:"finish"`
	token    string
}
type raceRoom struct {
	ID      string        `json:"id"`
	Drivers []*raceDriver `json:"drivers"`
	Start   int64         `json:"start"`
	End     int64         `json:"end"`
	Done    bool          `json:"done"`
	last    int64
	expires int64
}
type raceService struct {
	sync.Mutex
	rooms map[string]*raceRoom
}

func raceKey() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// Advance to each sector boundary before applying the speed of the next sector.
func (room *raceRoom) advance(now int64) {
	if room.Done || room.Start == 0 || now <= room.last {
		return
	}
	stop := min(now, room.End)
	allFinished := true
	for _, p := range room.Drivers {
		at := float64(room.last)
		for p.Finish == 0 && at < float64(stop) {
			sector := int(p.Distance / sectorMeters)
			speed := 13.0
			if p.Lane == racingLine[sector%len(racingLine)] {
				speed = 28
			}
			boundary := float64((sector + 1) * sectorMeters)
			arrival := at + (boundary-p.Distance)*1000/speed
			if arrival > float64(stop) {
				p.Distance = math.Min(math.Nextafter(boundary, 0), p.Distance+(float64(stop)-at)*speed/1000)
				break
			}
			p.Distance = boundary
			at = arrival
			if boundary >= lapMeters*raceLaps {
				p.Finish = at - float64(room.Start)
			}
		}
		allFinished = allFinished && p.Finish != 0
	}
	room.last = stop
	room.Done = allFinished || stop >= room.End
}

func (s *raceService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action, Room, Name string
		Lane               int
	}
	w.Header().Set("Cache-Control", "no-store")
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		http.Error(w, "请使用 JSON 请求", http.StatusUnsupportedMediaType)
		return
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req) != nil {
		http.Error(w, "请求无效", 400)
		return
	}
	s.Lock()
	defer s.Unlock()
	now := time.Now().UnixMilli()
	for id, room := range s.rooms {
		if room.expires < now {
			delete(s.rooms, id)
		}
	}
	room := s.rooms[req.Room]
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	var me *raceDriver
	if room != nil {
		room.advance(now)
		for _, p := range room.Drivers {
			if token == p.token {
				me = p
				break
			}
		}
	}
	if req.Action == "create" {
		if len(s.rooms) >= 1024 {
			http.Error(w, "房间已满，请稍后再试", 503)
			return
		}
		room = &raceRoom{ID: raceKey(), expires: now + 1800000}
		s.rooms[room.ID] = room
		me = nil
	} else if room == nil {
		http.Error(w, "房间已过期，请创建新比赛", 404)
		return
	}

	switch req.Action {
	case "create", "join":
		if me == nil {
			if room.Start != 0 || len(room.Drivers) >= 8 {
				http.Error(w, "比赛已开始或房间已满", 409)
				return
			}
			name := strings.TrimSpace(req.Name)
			if name == "" || utf8.RuneCountInString(name) > 24 {
				name = "车手"
			}
			me = &raceDriver{ID: len(room.Drivers) + 1, Name: name, Lane: 1, token: raceKey()}
			room.Drivers = append(room.Drivers, me)
		}
	default:
		if me == nil {
			http.Error(w, "请先加入比赛", 403)
			return
		}
		switch req.Action {
		case "start":
			if me.ID != 1 {
				http.Error(w, "请等待房主发车", 403)
				return
			}
			if room.Start == 0 {
				room.Start = now + 3000
				room.last = room.Start
				room.End = room.Start + 170000
				room.expires = room.End + 600000
			}
		case "drive":
			if req.Lane < 0 || req.Lane > 2 {
				http.Error(w, "无效车道", 400)
				return
			}
			if !room.Done && room.Start > 0 && now >= room.Start && me.Finish == 0 {
				me.Lane = req.Lane
			}
		case "state":
		default:
			http.Error(w, "未知操作", 400)
			return
		}
	}
	drivers := append([]*raceDriver(nil), room.Drivers...)
	sort.SliceStable(drivers, func(i, j int) bool {
		if drivers[i].Distance == drivers[j].Distance {
			return drivers[i].Finish < drivers[j].Finish
		}
		return drivers[i].Distance > drivers[j].Distance
	})
	view := *room
	view.Drivers = drivers
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		*raceRoom
		Me    int    `json:"me"`
		Token string `json:"token,omitempty"`
		Now   int64  `json:"now"`
		Line  []int  `json:"line"`
		Lap   int    `json:"lap"`
		Laps  int    `json:"laps"`
	}{&view, me.ID, me.token, now, racingLine, lapMeters, raceLaps})
}
