// Command shelterchess — нейронный шахматный движок Shelter Chess.
// Говорит по UCI через stdin/stdout; чистый Go, CGO_ENABLED=0.
package main

import (
	"os"

	"github.com/Xordata/shelter-chess/internal/engine"
	"github.com/Xordata/shelter-chess/internal/uci"
)

func main() {
	// TODO: заменить Random на MCTS-движок с int8-сетью (go:embed веса).
	if err := uci.Run(os.Stdin, os.Stdout, engine.Random{}); err != nil {
		os.Exit(1)
	}
}
