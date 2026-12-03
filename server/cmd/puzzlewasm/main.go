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
		factory := puzzles.Factories[args[0].String()]
		if factory == nil {
			return ""
		}
		game = factory(uint32(args[1].Float()))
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
