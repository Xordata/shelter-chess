// Временный пробник: policy-вероятности конкретных ходов в произвольной FEN.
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
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	net, err := netint8.Parse(data)
	if err != nil {
		panic(err)
	}
	b, err := board.ParseFEN(os.Args[2])
	if err != nil {
		panic(err)
	}
	ev := mcts.NetEvaluator{Net: net}
	pol, val := ev.Evaluate(b)
	ms := b.LegalMoves()
	type pv struct {
		mv string
		p  float64
	}
	var list []pv
	for i, m := range ms {
		list = append(list, pv{m.UCI(), pol[i]})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].p > list[j].p })
	fmt.Printf("value=%.4f\n", val)
	n := 8
	if len(list) < n {
		n = len(list)
	}
	for _, x := range list[:n] {
		fmt.Printf("  %s %.3f\n", x.mv, x.p)
	}
	// явно ищем рокировки/взятие на проходе
	for i, m := range ms {
		if m.Flag == board.FlagCastle || m.Flag == board.FlagEnPassant {
			fmt.Printf("  [особый] %s flag=%d p=%.4f\n", m.UCI(), m.Flag, pol[i])
		}
	}
}
