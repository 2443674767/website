package main

import (
	"fmt"
	"math/rand/v2"
)

func init() { partyFactories["battleships"] = newFleetGame }

type fleetGame struct {
	pos    *arcadePosition
	fleet  [][16]bool
	fired  [][16]bool
	health []int
	target int
	last   string
}

func newFleetGame(_ string, n int, p *arcadePosition) partyModule {
	g := &fleetGame{pos: p, fleet: make([][16]bool, n), fired: make([][16]bool, n), health: make([]int, n)}
	for seat := range g.fleet {
		for _, length := range []int{3, 2} {
			// Enumerate all placements so a crowded fleet can never stall setup.
			var options [][]int
			for start := 0; start < 16; start++ {
				for _, step := range []int{1, 4} {
					if step == 1 && start%4+length > 4 || start+(length-1)*step >= 16 {
						continue
					}
					var ship []int
					for k := 0; k < length; k++ {
						i := start + k*step
						if g.fleet[seat][i] {
							break
						}
						ship = append(ship, i)
					}
					if len(ship) == length {
						options = append(options, ship)
					}
				}
			}
			for _, i := range options[rand.IntN(len(options))] {
				g.fleet[seat][i] = true
				g.health[seat]++
			}
		}
	}
	return g
}
func fleetCoord(i int) string { return fmt.Sprintf("%c%d", 'A'+i%4, 1+i/4) }
func (g *fleetGame) targets(side int) []int {
	var targets []int
	for i, h := range g.health {
		if h > 0 && i+1 != side {
			targets = append(targets, i+1)
		}
	}
	return targets
}
func (g *fleetGame) shots() []int {
	var shots []int
	for i, fired := range g.fired[g.target-1] {
		if !fired {
			shots = append(shots, i)
		}
	}
	return shots
}
func (g *fleetGame) snapshot(side int) any {
	board := side
	if g.pos.Turn == side && g.target != 0 {
		board = g.target
	}
	v := classicView{Grid: 4, Text: fmt.Sprintf("玩家 %d 的海域，剩余 %d 段舰身。%s", board, g.health[board-1], g.last)}
	for i, ship := range g.fleet[board-1] {
		label := "·"
		switch {
		case g.fired[board-1][i] && ship:
			label = "命中"
		case g.fired[board-1][i]:
			label = "落空"
		case board == side && ship:
			label = "舰"
		}
		v.Board = append(v.Board, fleetCoord(i)+" "+label)
	}
	if g.pos.Status == "playing" && g.pos.Turn == side {
		if g.target == 0 {
			for _, id := range g.targets(side) {
				v.Choices = append(v.Choices, fmt.Sprintf("瞄准 P%d（%d 段舰身）", id, g.health[id-1]))
			}
		} else {
			for _, i := range g.shots() {
				v.Cells = append(v.Cells, i)
				v.Choices = append(v.Choices, "射击 "+fleetCoord(i))
			}
		}
	}
	return v
}
func (g *fleetGame) act(p *arcadePosition, side int, req arcadeRequest) string {
	if g.target == 0 {
		opts := g.targets(side)
		k, ok := classicIndex(p, side, req, len(opts))
		if !ok {
			return "请选择仍在海上的对手"
		}
		g.target = opts[k]
		return ""
	}
	opts := g.shots()
	k, ok := classicIndex(p, side, req, len(opts))
	if !ok {
		return "请选择未射击的格子"
	}
	i := opts[k]
	target := g.target - 1
	g.fired[target][i] = true
	result := "落空"
	if g.fleet[target][i] {
		g.health[target]--
		p.Scores[side-1]++
		result = "命中"
	}
	g.last = fmt.Sprintf("P%d 向 P%d 的 %s 开火，%s。", side, g.target, fleetCoord(i), result)
	g.target = 0
	if len(g.targets(side)) == 0 {
		p.finish(side)
		return ""
	}
	for next := partyNext(side, len(g.health)); ; next = partyNext(next, len(g.health)) {
		if g.health[next-1] > 0 {
			p.Turn = next
			break
		}
	}
	return ""
}
