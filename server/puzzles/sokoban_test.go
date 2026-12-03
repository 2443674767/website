package puzzles

import (
	"reflect"
	"testing"
)

func TestSokobanEachLayoutSolvesAndReplays(t *testing.T) {
	for seed := range uint32(24) {
		g := Factories["sokoban"](seed).(*sokoGame)
		before := g.View()
		if g.Move(99) || !reflect.DeepEqual(before, g.View()) {
			t.Fatal("bad move changed level")
		}
		type node struct {
			state sokoFrame
			path  []int
		}
		queue := []node{{g.board, nil}}
		seen := map[sokoFrame]bool{g.board: true}
		var answer []int
	search:
		for len(queue) > 0 {
			entry := queue[0]
			queue = queue[1:]
			for dir := range 4 {
				next, ok := g.step(entry.state, dir)
				if !ok || seen[next] {
					continue
				}
				seen[next] = true
				path := append(append([]int{}, entry.path...), dir)
				if next.crates == g.goals {
					answer = path
					break search
				}
				queue = append(queue, node{next, path})
			}
		}
		if len(answer) == 0 {
			t.Fatalf("unreachable seed %d", seed)
		}
		again := Factories["sokoban"](seed)
		for _, dir := range answer {
			if !g.Move(dir) || !again.Move(dir) {
				t.Fatal("solution rejected")
			}
		}
		v := g.View()
		if !v.Won || !v.Done || v.Score <= 0 || !reflect.DeepEqual(v, again.View()) {
			t.Fatal("replay failed")
		}
	}
}
func TestSokobanUndoRestoresBoxAndPlayer(t *testing.T) {
	g := Factories["sokoban"](0).(*sokoGame)
	start := g.board
	for dir := range 4 {
		if g.Move(dir) {
			break
		}
	}
	if !g.Move(4) || g.board != start {
		t.Fatal("undo failed")
	}
}
