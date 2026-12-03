package main

import (
	"slices"
	"sync"
)

type arcadeSettlement struct {
	mu          sync.Mutex
	saved       bool
	game, match string
	results     []rankResult
}

func (room *arcadeRoom) finalStandings() *arcadeSettlement {
	result := &arcadeSettlement{game: room.game, match: room.matchID}
	high := 0
	if len(room.Scores) > 0 {
		high = slices.Max(room.Scores)
	}
	for i, player := range room.visitors {
		if slices.Contains(room.visitors[:i], player) {
			// A visitor may practice using multiple tabs, but cannot award themselves a win.
			result.results = nil
			return result
		}
		points := 0
		switch {
		case room.Winner == i+1:
			points = 3
		case room.Status == "draw" && (len(room.Scores) != len(room.visitors) || room.Scores[i] == high):
			points = 1
		}
		result.results = append(result.results, rankResult{Player: player, Value: points})
	}
	return result
}

func (s *arcadeSettlement) save(ranks *arcadeRanks) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saved || len(s.results) == 0 {
		return nil
	}
	if err := ranks.record(s.game, s.match, s.results); err != nil {
		return err
	}
	s.saved = true
	return nil
}
