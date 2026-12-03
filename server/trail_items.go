package main

import (
	"math"
	"slices"
)

type trailItem struct {
	Kind string
	ID   int
}

type trailBox struct {
	S, D  float64
	Ready int64
}

type trailOil struct {
	ID      int
	S, D, H float64
	Owner   string
	Expires int64
}

func (r *trailRoom) stockTrack() {
	for i, s := range []float64{28, 54, 85, 140, 202, 272, 310, 405, 482, 555, 618, 726, 807, 873} {
		for _, d := range [][]float64{{-4, 0, 4}, {-3, 1.5}, {-1.5, 3}}[i%3] {
			r.Boxes = append(r.Boxes, trailBox{S: s, D: d})
		}
	}
}

func (p *trailCar) emptySlot() int {
	for i, item := range p.Slots {
		if item.ID == 0 {
			return i
		}
	}
	return -1
}

func (r *trailRoom) pickups(before []float64, now int64) {
	for i := range r.Boxes {
		box := &r.Boxes[i]
		if box.Ready > now {
			continue
		}
		winner, first := -1, 2.
		for j, p := range r.Cars {
			if p.Left || p.Finish != 0 || p.Air || p.Low || p.emptySlot() < 0 || math.Abs(p.D-box.D) > 1.6 {
				continue
			}
			ds := p.S - before[j]
			if ds == 0 {
				continue
			}
			crossing := (box.S - before[j]) / ds
			if crossing > 0 && crossing <= 1 && crossing < first {
				winner, first = j, crossing
			}
		}
		if winner < 0 {
			continue
		}
		p := r.Cars[winner]
		r.itemSerial++
		kind := "nitro"
		if p.nextOil {
			kind = "oil"
		}
		p.nextOil = !p.nextOil
		p.Slots[p.emptySlot()] = trailItem{Kind: kind, ID: r.itemSerial}
		box.Ready = now + 6500
	}
}

func (r *trailRoom) useItem(p *trailCar, slot, expected int, now int64) string {
	if slot < 0 || slot >= len(p.Slots) {
		return "无效道具栏"
	}
	item := p.Slots[slot]
	if item.ID == 0 || item.ID != expected {
		return "道具栏已更新"
	}
	switch item.Kind {
	case "nitro":
		p.NitroUntil = max(now, p.NitroUntil) + 2400
	case "oil":
		if p.Air {
			return "落地后可放置油渍"
		}
		s := bound(p.S-2.4*math.Cos(p.Yaw), -8, summit)
		h, _, _ := segment(s)
		ground, _, _ := segment(p.S)
		r.Oil = append(r.Oil, trailOil{item.ID, s, bound(p.D-2.4*math.Sin(p.Yaw), -5.6, 5.6), h + p.H - ground, p.ID, now + 12000})
	default:
		return "未知道具"
	}
	p.Slots[slot] = trailItem{}
	return ""
}

func (r *trailRoom) interact(before []float64, now int64) {
	for i, p := range r.Cars {
		if p.Left || p.Finish != 0 {
			continue
		}
		for j := 0; j < i; j++ {
			other := r.Cars[j]
			if other.Left || other.Finish != 0 || math.Abs(p.H-other.H) > 1.15 {
				continue
			}
			ds, dd := p.S-other.S, p.D-other.D
			if math.Abs(ds) >= 2.2 || math.Abs(dd) >= 1.3 {
				continue
			}
			newImpact := now >= r.contact[i][j]
			if math.Abs(dd)/1.3 > math.Abs(ds)/2.2 {
				push := math.Copysign((1.34-math.Abs(dd))/2, dd)
				p.D = bound(p.D+push, -5.6, 5.6)
				other.D = bound(other.D-push, -5.6, 5.6)
				if newImpact {
					p.Yaw += math.Copysign(.08, push)
					other.Yaw -= math.Copysign(.08, push)
				}
			} else {
				front, back := p, other
				if before[i] < before[j] || (before[i] == before[j] && ds < 0) {
					front, back = other, p
				}
				approach := back.Speed*math.Cos(back.Yaw) - front.Speed*math.Cos(front.Yaw)
				if approach <= 0 {
					continue
				}
				impulse := math.Min(8, .55*approach)
				front.Speed += impulse * math.Cos(front.Yaw)
				back.Speed -= impulse * math.Cos(back.Yaw)
				// Separate bumpers without pushing either car over a finish or jump trigger.
				back.S = math.Max(-8, front.S-2.21)
			}
			if newImpact {
				p.BumpAt = now
				other.BumpAt = now
				r.contact[i][j] = now + 380
			}
		}
	}
	r.Oil = slices.DeleteFunc(r.Oil, func(o trailOil) bool {
		if o.Expires <= now {
			return true
		}
		for _, p := range r.Cars {
			if p.Left || p.Finish != 0 || p.ID == o.Owner || p.Air || math.Abs(p.H-o.H) > 1.4 {
				continue
			}
			if math.Abs(p.S-o.S) < 1.8 && math.Abs(p.D-o.D) < 1.5 {
				p.SlipUntil = now + 1400
				p.slipSign = math.Copysign(1, p.D-o.D)
				p.Speed *= .72
				return true
			}
		}
		return false
	})
	r.pickups(before, now)
}
