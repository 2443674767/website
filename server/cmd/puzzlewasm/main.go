//go:build js && wasm

package main

import (
	"encoding/json"
	"syscall/js"

	"personalhub/server/puzzles"
)

// Only the puzzle on the current page owns a running board.
func main() {
	var game puzzles.Game
	view := func() string {
		data, err := json.Marshal(game.View())
		if err != nil {
			return ""
		}
		return string(data)
	}
	js.Global().Set("hubPuzzleStart", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) < 2 {
			return ""
		}
		level := ""
		if len(args) > 2 {
			level = args[2].String()
		}
		game = puzzles.NewAtDifficulty(args[0].String(), uint32(args[1].Float()), level)
		if game == nil {
			return ""
		}
		return view()
	}))
	js.Global().Set("hubPuzzleMove", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if game == nil || !game.Move(args[0].Int()) {
			return ""
		}
		return view()
	}))
	select {}
}
