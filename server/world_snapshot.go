package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	peerRadius       = 45
	peerLimit        = 32
	rosterLifetime   = 40 * time.Millisecond
	worldLeaseMillis = 12000
)

type worldVehicle struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Body        string     `json:"body"`
	Tire        string     `json:"tire"`
	Pose        [7]float64 `json:"pose"`
	Steering    float64    `json:"steering"`
	CyberTruck  bool       `json:"cyberTruck"`
	UpdatedAt   int64      `json:"updatedAt"`
	MotionEpoch int64      `json:"motionEpoch"`
}

type worldMarker struct {
	ID   string  `json:"id"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Body string  `json:"body"`
}

func (v worldVehicle) marker() worldMarker {
	return worldMarker{v.ID, math.Round(v.Pose[0]*10) / 10, math.Round(v.Pose[1]*10) / 10, v.Body}
}

type cachedPeer struct {
	vehicle      worldVehicle
	full, motion json.RawMessage
}

type worldRoster struct {
	peers           []cachedPeer
	markers         json.RawMessage
	ids             map[string]int
	coords          json.RawMessage
	guests          json.RawMessage
	overviewVersion string
}

type peerView struct {
	cursor    string
	visible   map[string]worldVehicle
	sortedIDs []string
	at        time.Time
}

// One immutable read across observers for a short interval. The authoritative
// collision check never uses this snapshot. Each API owns an independent cache.
type worldSnapshots struct {
	mu      sync.Mutex
	roster  *worldRoster
	until   time.Time
	viewsMu sync.Mutex
	views   map[string]peerView
}

func (world worldHandler) roster(ctx context.Context, now int64, online int, nearby bool, id string) (*worldRoster, error) {
	cache := world.snapshots
	if cache != nil {
		cache.mu.Lock()
		defer cache.mu.Unlock()
		if cache.roster != nil && time.Now().Before(cache.until) {
			_, contained := cache.roster.ids[id]
			if nearby || (contained && len(cache.roster.peers) == online) {
				return cache.roster, nil
			}
		}
	}
	rows, err := world.redis.HVals(ctx, world.key).Result()
	if err != nil {
		return nil, err
	}
	roster := &worldRoster{peers: make([]cachedPeer, 0, len(rows)), ids: make(map[string]int, len(rows))}
	for _, raw := range rows {
		var row struct {
			worldVehicle
			Last int64 `json:"last"`
		}
		if err := json.Unmarshal([]byte(raw), &row); err != nil {
			return nil, err
		}
		if row.Last <= now-worldLeaseMillis {
			continue
		}
		v := row.worldVehicle
		// The browser sends quaternions to three decimals. Normalizing for
		// collisions adds insignificant digits that needn't cross the network.
		for axis := 3; axis < len(v.Pose); axis++ {
			v.Pose[axis] = math.Round(v.Pose[axis]*10000) / 10000
		}
		if v.UpdatedAt == 0 {
			v.UpdatedAt = row.Last
		}
		p := v.Pose
		full, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		motion, err := json.Marshal([]any{v.ID, p[0], p[1], p[2], p[3], p[4], p[5], p[6], v.Steering, v.UpdatedAt, v.MotionEpoch})
		if err != nil {
			return nil, err
		}
		roster.peers = append(roster.peers, cachedPeer{v, full, motion})
	}
	// Redis hash iteration order can change between reads. A stable guest
	// order lets every observer reuse identities as the coordinates move.
	sort.Slice(roster.peers, func(i, j int) bool {
		return roster.peers[i].vehicle.ID < roster.peers[j].vehicle.ID
	})
	markers := make([]worldMarker, 0, len(roster.peers))
	coordinates := make([]float64, 0, len(roster.peers)*2)
	guests := make([][3]string, 0, len(roster.peers))
	for i, p := range roster.peers {
		v := p.vehicle
		roster.ids[v.ID] = i
		m := v.marker()
		markers = append(markers, m)
		coordinates = append(coordinates, m.X, m.Y)
		guests = append(guests, [3]string{v.ID, v.Name, v.Body})
	}
	roster.markers, err = json.Marshal(markers)
	if err != nil {
		return nil, err
	}
	roster.coords, err = json.Marshal(coordinates)
	if err != nil {
		return nil, err
	}
	roster.guests, err = json.Marshal(guests)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(roster.guests)
	roster.overviewVersion = base64.RawURLEncoding.EncodeToString(sum[:16])
	if cache != nil {
		cache.roster = roster
		cache.until = time.Now().Add(rosterLifetime)
	}
	return roster, nil
}

func (r *worldRoster) neighbors(self worldVehicle, nearby bool) []*cachedPeer {
	type candidate struct {
		p    *cachedPeer
		dist float64
	}
	candidates := make([]candidate, 0, len(r.peers))
	for i := range r.peers {
		p := &r.peers[i]
		if p.vehicle.ID == self.ID {
			continue
		}
		dx, dy := p.vehicle.Pose[0]-self.Pose[0], p.vehicle.Pose[1]-self.Pose[1]
		dist := dx*dx + dy*dy
		if !nearby || dist <= peerRadius*peerRadius {
			candidates = append(candidates, candidate{p, dist})
		}
	}
	if nearby && len(candidates) > peerLimit {
		sort.Slice(candidates, func(i, j int) bool {
			if candidates[i].dist == candidates[j].dist {
				return candidates[i].p.vehicle.ID < candidates[j].p.vehicle.ID
			}
			return candidates[i].dist < candidates[j].dist
		})
		candidates = candidates[:peerLimit]
	}
	neighbors := make([]*cachedPeer, len(candidates))
	for i, c := range candidates {
		neighbors[i] = c.p
	}
	return neighbors
}

func (cache *worldSnapshots) advance(id, cursor string, neighbors []*cachedPeer) (peerView, peerView) {
	cache.viewsMu.Lock()
	defer cache.viewsMu.Unlock()
	now := time.Now()
	if cache.views == nil {
		cache.views = make(map[string]peerView)
	}
	// Stale sessions never accumulate. Keep the hard bound even under rapid
	// join/leave churn; an evicted observer receives a full frame next time.
	old, exists := cache.views[id]
	if !exists && len(cache.views) >= 256 {
		var oldest string
		var oldestTime time.Time
		for key, v := range cache.views {
			if oldest == "" || v.at.Before(oldestTime) {
				oldest, oldestTime = key, v.at
			}
		}
		delete(cache.views, oldest)
	}
	next := peerView{cursor: rand.Text(), visible: make(map[string]worldVehicle, len(neighbors)), at: now}
	for _, p := range neighbors {
		next.visible[p.vehicle.ID] = p.vehicle
	}
	next.sortedIDs = make([]string, 0, len(neighbors))
	for _, p := range neighbors {
		next.sortedIDs = append(next.sortedIDs, p.vehicle.ID)
	}
	sort.Strings(next.sortedIDs)
	cache.views[id] = next
	if old.cursor != cursor {
		old = peerView{}
	}
	return old, next
}

// The ack selects a known baseline. Send only changed components as absolute
// numbers so reconstruction is lossless and never compounds rounding error.
func compactPose(index int, serverTime int64, prior, current worldVehicle) json.RawMessage {
	var values []byte
	mask := 0
	appendFloat := func(bit int, from, to float64) {
		if from == to {
			return
		}
		mask |= 1 << bit
		values = append(values, ',')
		values = strconv.AppendFloat(values, to, 'g', -1, 64)
	}
	for i, x := range current.Pose {
		appendFloat(i, prior.Pose[i], x)
	}
	appendFloat(7, prior.Steering, current.Steering)
	if prior.MotionEpoch != current.MotionEpoch {
		mask |= 1 << 8
		values = append(values, ',')
		values = strconv.AppendInt(values, current.MotionEpoch, 10)
	}
	row := strconv.AppendInt([]byte{'['}, int64(index), 10)
	row = append(row, ',')
	row = strconv.AppendInt(row, serverTime-current.UpdatedAt, 10)
	row = append(row, ',')
	row = strconv.AppendInt(row, int64(mask), 10)
	row = append(row, values...)
	return append(row, ']')
}

func appendJSONArray(b *strings.Builder, key string, values []json.RawMessage) {
	b.WriteString(`,"` + key + `":[`)
	for i, raw := range values {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(raw)
	}
	b.WriteByte(']')
}

func (world worldHandler) addPeers(ctx context.Context, raw string, input worldInput) (string, error) {
	var frame struct {
		Self       worldVehicle
		ServerTime int64
		Online     int
	}
	if err := json.Unmarshal([]byte(raw), &frame); err != nil {
		return "", err
	}
	roster, err := world.roster(ctx, frame.ServerTime, frame.Online, input.Nearby, frame.Self.ID)
	if err != nil {
		return "", err
	}
	neighbors := roster.neighbors(frame.Self, input.Nearby)
	var b strings.Builder
	b.Grow(len(raw) + len(neighbors)*90)
	b.WriteString(raw[:len(raw)-1])
	var prior, next peerView
	if input.PeerCursor != "" && input.Nearby && world.snapshots != nil {
		prior, next = world.snapshots.advance(frame.Self.ID, input.PeerCursor, neighbors)
		b.WriteString(`,"peerCursor":"` + next.cursor + `"`)
	}
	var full, poses []json.RawMessage
	for _, p := range neighbors {
		old, known := prior.visible[p.vehicle.ID]
		if !known || old.Name != p.vehicle.Name || old.Body != p.vehicle.Body || old.Tire != p.vehicle.Tire || old.CyberTruck != p.vehicle.CyberTruck {
			full = append(full, p.full)
		} else if old != p.vehicle {
			if input.Compact {
				index := sort.SearchStrings(prior.sortedIDs, p.vehicle.ID)
				poses = append(poses, compactPose(index, frame.ServerTime, old, p.vehicle))
			} else {
				poses = append(poses, p.motion)
			}
		}
	}
	appendJSONArray(&b, "peers", full)
	if prior.visible != nil {
		departed := make([]string, 0)
		for id := range prior.visible {
			if _, visible := next.visible[id]; !visible {
				departed = append(departed, id)
			}
		}
		ids, err := json.Marshal(departed)
		if err != nil {
			return "", err
		}
		b.WriteString(`,"peerDelta":true,"departed":`)
		b.Write(ids)
		appendJSONArray(&b, "poses", poses)
	}
	if input.Overview {
		b.WriteString(`,"overview":`)
		index, present := roster.ids[frame.Self.ID]
		if input.Compact {
			b.Write(roster.coords)
			if !present {
				index = -1
			}
			b.WriteString(`,"ownMarker":` + strconv.Itoa(index))
			if input.OverviewVersion != "" {
				b.WriteString(`,"overviewVersion":"` + roster.overviewVersion + `"`)
				if input.OverviewVersion != roster.overviewVersion {
					b.WriteString(`,"overviewGuests":`)
					b.Write(roster.guests)
				}
			}
		} else if present {
			b.Write(roster.markers)
		} else {
			b.Write(roster.markers[:len(roster.markers)-1])
			if len(roster.peers) > 0 {
				b.WriteByte(',')
			}
			marker, err := json.Marshal(frame.Self.marker())
			if err != nil {
				return "", err
			}
			b.Write(marker)
			b.WriteByte(']')
		}
	}
	b.WriteByte('}')
	return b.String(), nil
}
