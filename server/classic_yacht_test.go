package main

import "testing"

func TestClassicYachtAllSeats(t *testing.T) { checkClassic(t, "yacht") }

func TestYachtCategoryScores(t *testing.T) {
	for _, v := range []struct {
		category int
		dice     [5]int
		want     int
	}{
		{1, [5]int{2, 2, 2, 3, 3}, 6}, {6, [5]int{6, 6, 6, 6, 3}, 24}, {7, [5]int{2, 2, 2, 3, 3}, 12}, {7, [5]int{6, 6, 6, 6, 6}, 0}, {8, [5]int{1, 2, 3, 4, 5}, 30}, {8, [5]int{2, 3, 4, 5, 6}, 0}, {9, [5]int{2, 3, 4, 5, 6}, 30}, {10, [5]int{1, 2, 3, 4, 6}, 16}, {11, [5]int{4, 4, 4, 4, 4}, 50},
	} {
		if got := yachtScore(v.category, v.dice); got != v.want {
			t.Fatalf("%+v got %d", v, got)
		}
	}
}
