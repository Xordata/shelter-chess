// Command shelterchess — нейронный шахматный движок Shelter Chess.
// Говорит по UCI через stdin/stdout; чистый Go, CGO_ENABLED=0.
package main

import (
	"os"

	"github.com/Xordata/shelter-chess/internal/mcts"
	"github.com/Xordata/shelter-chess/internal/uci"
)

func main() {
	// TODO: заменить Material на int8-сеть (go:embed веса).
	eng := mcts.Engine{Eval: mcts.Material{}}
	if err := uci.Run(os.Stdin, os.Stdout, eng); err != nil {
		os.Exit(1)
	}
}
