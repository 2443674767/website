package main

import "testing"

func TestSevensTable(t *testing.T) { checkClassic(t, "sevens") }
func TestSevensSpecial(t *testing.T) {
	g := &sevensTable{}
	if g.legal(5) || !g.legal(6) {
		t.Fatal("a suit must open at seven")
	}
	g.lanes[0][6] = true
	if !g.legal(5) || !g.legal(7) || g.legal(8) || g.legal(18) {
		t.Fatal("only adjacent cards in the same suit may follow")
	}
}
