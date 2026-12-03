package puzzles

import (
	"strings"
	"testing"
)

func TestVerifyHanoiTranscript(t *testing.T) {
	const trace = "0,2,0,1,2,1,0,2,1,0,1,2,0,2"
	if score, ok := Verify("hanoi", 0, trace); !ok || score != 1000 {
		t.Fatalf("correct solution rejected: %d / %v", score, ok)
	}
	for _, invalid := range []string{"", "0,2", trace + ",0", "0,-99", strings.Repeat("0,", MaxMoves) + "2"} {
		if _, ok := Verify("hanoi", 0, invalid); ok {
			t.Fatal("invalid or unfinished game qualified")
		}
	}
	if _, ok := Verify("unknown", 0, trace); ok {
		t.Fatal("unknown game qualified")
	}
}
