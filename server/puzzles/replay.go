package puzzles

import (
	"strconv"
	"strings"
)

const MaxMoves = 4096

// Verify replays only accepted actions from the original seed. The client never specifies its score.
func Verify(id string, seed uint32, trace string) (int, bool) {
	newGame := Factories[id]
	if newGame == nil || trace == "" || strings.Count(trace, ",") >= MaxMoves {
		return 0, false
	}
	game := newGame(seed)
	for token := range strings.SplitSeq(trace, ",") {
		action, err := strconv.ParseInt(token, 10, 32)
		if err != nil || !game.Move(int(action)) {
			return 0, false
		}
	}
	v := game.View()
	return v.Score, v.Done && v.Won && v.Score > 0
}
