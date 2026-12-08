// Command netcheck — валидация SCH1: геометрия + проход по стартовой позиции.
//
// Пример: go run ./cmd/netcheck path/to/net.sch1
package main

import (
	"fmt"
	"os"
	"sort"

	"github.com/Xordata/shelter-chess/internal/board"
	"github.com/Xordata/shelter-chess/internal/mcts"
	"github.com/Xordata/shelter-chess/internal/netint8"
)

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		fmt.Fprintln(os.Stderr, "netcheck: usage: netcheck <file.sch1> [fen]")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	net, err := netint8.Parse(data)
	if err != nil {
		panic(err)
	}
	fmt.Printf("SCH1 ok: planes=%d channels=%d blocks=%d headch=%d (%d байт)\n",
		net.Planes, net.Channels, net.Blocks, net.HeadCh, len(data))
	fen := board.StartFEN
	if len(os.Args) == 3 {
		fen = os.Args[2]
	}
	b, err := board.ParseFEN(fen)
	if err != nil {
		panic(err)
	}
	ev := mcts.NetEvaluator{Net: net}
	ms := b.LegalMoves()
	policy, value := ev.Evaluate(b)
	idx := make([]int, len(policy))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(i, j int) bool { return policy[idx[i]] > policy[idx[j]] })
	fmt.Printf("startpos: value=%.4f top3:", value)
	for k := 0; k < 3 && k < len(idx); k++ {
		fmt.Printf(" %s(%.3f)", ms[idx[k]].UCI(), policy[idx[k]])
	}
	fmt.Println()
}
