// Package puzzles contains deterministic rules used by both the browser and the score verifier.
package puzzles

type Cell struct {
	Text   string `json:"text"`
	Kind   string `json:"kind,omitempty"`
	Label  string `json:"label,omitempty"`
	Action int    `json:"action"`
	Active bool   `json:"active,omitempty"`
}

type Action struct {
	Text string `json:"text"`
	ID   int    `json:"id"`
	Key  string `json:"key,omitempty"`
}

type View struct {
	Steps   int      `json:"steps"`
	Cols    int      `json:"cols"`
	Cells   []Cell   `json:"cells"`
	Actions []Action `json:"actions"`
	Message string   `json:"message"`
	Done    bool     `json:"done"`
	Won     bool     `json:"won"`
	Score   int      `json:"score"`
}

type Game interface {
	View() View
	Move(action int) bool
}

var Factories = map[string]func(uint32) Game{}
