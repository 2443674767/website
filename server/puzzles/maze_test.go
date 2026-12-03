package puzzles

import (
	"reflect"
	"testing"
)

func TestMazeSeededRouteAndInvalidWall(t *testing.T) {
	for seed := range uint32(40) {
		g := Factories["maze"](seed).(*mazeGame)
		replay := Factories["maze"](seed)
		before := g.View()
		if g.Move(0) || !reflect.DeepEqual(before, g.View()) {
			t.Fatal("walked through northern border")
		}
		type node struct {
			at   int
			path []int
		}
		q := []node{{g.at, nil}}
		seen := map[int]bool{g.at: true}
		var answer []int
		for len(q) > 0 {
			cur := q[0]
			q = q[1:]
			if cur.at == g.exit {
				answer = cur.path
				break
			}
			for dir, d := range []int{-11, 11, -1, 1} {
				at := cur.at + d
				if at >= 0 && at < len(before.Cells) && before.Cells[at].Kind != "wall" && !seen[at] {
					seen[at] = true
					q = append(q, node{at, append(append([]int{}, cur.path...), dir)})
				}
			}
		}
		if len(answer) == 0 {
			t.Fatal("exit unreachable")
		}
		for _, m := range answer {
			if !g.Move(m) || !replay.Move(m) {
				t.Fatal("advertised passage blocked")
			}
		}
		v := g.View()
		if !v.Won || !v.Done || v.Score != 1000 || !reflect.DeepEqual(v, replay.View()) {
			t.Fatal("shortest route or replay failed")
		}
	}
}
