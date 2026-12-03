package main

import "testing"

func TestRaceFinishAndCutoff(t *testing.T) {
	room := raceRoom{Start: 10000, last: 10000, End: 180000, Drivers: []*raceDriver{{Lane: 1}, {Lane: 0}}}
	// Driver one follows every boost sector (150 m at 28 m/s).
	for i := 0; i < 18; i++ {
		room.Drivers[0].Lane = racingLine[i%6]
		room.advance(10000 + int64(i+1)*5358)
	}
	if room.Drivers[0].Finish == 0 || room.Done {
		t.Fatal("premature settlement or missing finish")
	}
	room.advance(999999)
	if !room.Done || room.last != room.End || room.Drivers[0].Distance != 2700 {
		t.Fatal("deadline or finish line not enforced")
	}
	before := room.Drivers[1].Distance
	room.advance(1000000)
	if room.Drivers[1].Distance != before {
		t.Fatal("standings changed after settlement")
	}
}
