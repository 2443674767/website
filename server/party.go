package main

import "slices"

// A game keeps its hidden information here. Only the authenticated player's
// projection is captured for an HTTP response, while the room lock is held.
type partyModule interface {
	act(pos *arcadePosition, side int, req arcadeRequest) string
	snapshot(side int) any
}

type partyFactory func(string, int, *arcadePosition) partyModule

var partyFactories = map[string]partyFactory{
	"crazy8":     newCardParty,
	"oldmaid":    newCardParty,
	"gofish":     newCardParty,
	"boxes":      newBoardParty,
	"pairs":      newBoardParty,
	"ladders":    newBoardParty,
	"numberbomb": newNumberParty,
	"nim":        newNumberParty,
	"shutbox":    newNumberParty,
}

func roomSeats(game string) int {
	if partyFactories[game] != nil || game == "dice" {
		return 6
	}
	switch game {
	case "gomoku", "reversi", "connect4":
		return 2
	}
	return 0
}

func partyNext(side, players int) int {
	return side%players + 1
}

func partyFinishScores(pos *arcadePosition) {
	high := slices.Max(pos.Scores)
	winner := 0
	for i, score := range pos.Scores {
		if score == high {
			if winner != 0 {
				pos.finish(0)
				return
			}
			winner = i + 1
		}
	}
	pos.finish(winner)
}
