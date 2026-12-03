package main

// Each seat receives its own table and only the choices legal for that seat.
// A room revision binds each submitted choice index to the table that offered it.
type classicView struct {
	Text    string   `json:"text"`
	Board   []string `json:"board,omitempty"`
	Grid    int      `json:"grid,omitempty"`
	Cells   []int    `json:"cells,omitempty"`
	Choices []string `json:"choices,omitempty"`
}

func classicIndex(pos *arcadePosition, side int, req arcadeRequest, count int) (int, bool) {
	if pos.Status != "playing" || side < 1 || pos.Turn != side || req.X == nil || *req.X < 0 || *req.X >= count {
		return 0, false
	}
	return *req.X, true
}

func classicDeck() []int {
	cards := make([]int, 52)
	for i := range cards {
		cards[i] = i
	}
	shufflePartyCards(cards)
	return cards
}

func classicCardName(c int) string { return partyCardSuits[c/13] + partyCardRanks[c%13] }
