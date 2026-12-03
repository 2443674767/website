package main

import "testing"

func TestMastermindClassic(t *testing.T) { checkClassic(t, "mastermind") }

func TestMastermindMechanics(t *testing.T) {
	a, b := colorClues([3]int{0, 0, 1}, [3]int{0, 1, 1})
	if a != 2 || b != 0 {
		t.Fatalf("duplicate count %d/%d", a, b)
	}
	a, b = colorClues([3]int{0, 1, 2}, [3]int{2, 0, 1})
	if a != 0 || b != 3 {
		t.Fatalf("misplaced %d/%d", a, b)
	}
}
