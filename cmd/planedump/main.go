// Command planedump — packed-плоскости позиции (hex) для сверки Go/Python-энкодеров.
//
// Пример: go run ./cmd/planedump "startpos" | "FEN..."
package main

import (
	"encoding/hex"
	"fmt"
	"os"

	"github.com/Xordata/shelter-chess/internal/board"
	"github.com/Xordata/shelter-chess/internal/mcts"
	"github.com/Xordata/shelter-chess/internal/segments"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "planedump: usage: planedump <fen|startpos>")
		os.Exit(2)
	}
	fen := os.Args[1]
	if fen == "startpos" {
		fen = board.StartFEN
	}
	b, err := board.ParseFEN(fen)
	if err != nil {
		panic(err)
	}
	bits := segments.PackPlanes(mcts.Planes(b))
	raw := make([]byte, 8*len(bits))
	for i, w := range bits {
		for j := 0; j < 8; j++ {
			raw[i*8+j] = byte(w >> (8 * j))
		}
	}
	fmt.Println(hex.EncodeToString(raw))
}
