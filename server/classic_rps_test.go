package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestClassicRPS(t *testing.T) {
	checkClassic(t, "rps")
	p := arcadePosition{Status: "playing", Turn: 1, Scores: make([]int, 3)}
	g := partyFactories["rps"]("rps", 3, &p)
	for i, sign := range []int{0, 1, 1} {
		if msg := g.act(&p, i+1, arcadeRequest{X: &sign}); msg != "" {
			t.Fatal(msg)
		}
		if i == 0 && strings.Contains(g.snapshot(2).(classicView).Text, "石头") {
			t.Fatal("early reveal")
		}
	}
	if !reflect.DeepEqual(p.Scores, []int{2, 0, 0}) {
		t.Fatal(p.Scores)
	}
}
