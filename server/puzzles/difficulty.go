package puzzles

// Empty difficulty denotes the original challenge rules. An older browser
// can therefore start a trial and replay it exactly as before.
type difficulty string

type difficultyRules struct {
	mines, disks, mazeWidth, lightWidth, lightLimit int
}

var difficultyRulesets = map[difficulty]difficultyRules{
	"easy":   {6, 3, 7, 3, 15},
	"normal": {10, 4, 11, 4, 28},
	"hard":   {15, 5, 15, 5, 45},
}

func SupportsDifficulty(id, level string) bool {
	if _, ok := difficultyRulesets[difficulty(level)]; !ok {
		return false
	}
	switch id {
	case "minesweeper", "hanoi", "maze", "lightsout":
		return true
	}
	return false
}

func NewAtDifficulty(id string, seed uint32, level string) Game {
	if level == "" {
		if factory := Factories[id]; factory != nil {
			return factory(seed)
		}
		return nil
	}
	if !SupportsDifficulty(id, level) {
		return nil
	}
	d := difficulty(level)
	rules := difficultyRulesets[d]
	switch id {
	case "minesweeper":
		return &minesweeperGame{seed: seed, mines: rules.mines, difficulty: d}
	case "hanoi":
		return newHanoi(rules.disks, d)
	case "maze":
		return newMaze(seed, rules.mazeWidth, d)
	case "lightsout":
		return newLights(seed, rules.lightWidth, rules.lightLimit, d)
	}
	return nil
}

func (d difficulty) score(base int) int {
	switch d {
	case "easy":
		return max(1, base/2)
	case "hard":
		return max(1, 3*base/2)
	default:
		return base
	}
}
