package puzzles

import "fmt"

type waterLevel struct {
	capacities      [2]int
	target, optimum int
}

var waterLevels = [...]waterLevel{
	{[2]int{3, 5}, 4, 6}, {[2]int{4, 7}, 2, 8}, {[2]int{5, 8}, 4, 10}, {[2]int{3, 7}, 5, 8},
	{[2]int{5, 9}, 7, 12}, {[2]int{4, 9}, 6, 8}, {[2]int{6, 10}, 8, 6}, {[2]int{7, 11}, 5, 12},
}

type waterGame struct {
	level waterLevel
	water [2]int
	steps int
	done  bool
}

func init() {
	Factories["waterpour"] = func(seed uint32) Game {
		l := waterLevels[seed%uint32(len(waterLevels))]
		if (seed/uint32(len(waterLevels)))&1 != 0 {
			l.capacities[0], l.capacities[1] = l.capacities[1], l.capacities[0]
		}
		return &waterGame{level: l}
	}
}

func (g *waterGame) after(id int) [2]int {
	w := g.water
	switch id {
	case 0, 1:
		w[id] = g.level.capacities[id]
	case 2, 3:
		w[id-2] = 0
	case 4, 5:
		from := id - 4
		to := 1 - from
		amount := min(w[from], g.level.capacities[to]-w[to])
		w[from] -= amount
		w[to] += amount
	}
	return w
}

func (g *waterGame) Move(action int) bool {
	if g.done || action < 0 || action > 5 {
		return false
	}
	w := g.after(action)
	if w == g.water {
		return false
	}
	g.water = w
	g.steps++
	g.done = w[0] == g.level.target || w[1] == g.level.target
	return true
}

func (g *waterGame) View() View {
	v := View{Steps: g.steps, Cols: 2, Done: g.done, Won: g.done, Message: fmt.Sprintf("目标 %d 升 · 已用 %d 步 · 最短 %d 步", g.level.target, g.steps, g.level.optimum)}
	names := [2]string{"甲杯", "乙杯"}
	for i, amount := range g.water {
		text := fmt.Sprintf("%s\n%d / %d 升", names[i], amount, g.level.capacities[i])
		kind := "empty"
		if amount > 0 {
			kind = "filled"
		}
		v.Cells = append(v.Cells, Cell{Text: text, Kind: kind, Label: fmt.Sprintf("%s容量 %d 升，现有 %d 升", names[i], g.level.capacities[i], amount)})
	}
	if g.done {
		v.Score = max(1, 1000-25*(g.steps-g.level.optimum))
		v.Message = fmt.Sprintf("量出了 %d 升！共用 %d 步，获得 %d 分。", g.level.target, g.steps, v.Score)
		return v
	}
	for id, label := range []string{"装满甲杯", "装满乙杯", "倒空甲杯", "倒空乙杯", "甲杯倒入乙杯", "乙杯倒入甲杯"} {
		if g.after(id) != g.water {
			v.Actions = append(v.Actions, Action{ID: id, Text: label, Key: fmt.Sprint(id + 1)})
		}
	}
	return v
}
