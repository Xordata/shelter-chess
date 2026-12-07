// Command shelterchess — нейронный шахматный движок Shelter Chess.
// Говорит по UCI через stdin/stdout; чистый Go, CGO_ENABLED=0.
//
// -net file.sch1 — играть обученной сетью (без флага — эвристика Material).
package main

import (
	"flag"
	"os"

	"github.com/Xordata/shelter-chess/internal/mcts"
	"github.com/Xordata/shelter-chess/internal/netint8"
	"github.com/Xordata/shelter-chess/internal/uci"
)

func main() {
	netPath := flag.String("net", "", "файл весов SCH1 (пусто — заглушка Material)")
	flag.Parse()
	var ev mcts.Evaluator = mcts.Material{}
	if *netPath != "" {
		data, err := os.ReadFile(*netPath)
		if err != nil {
			panic(err)
		}
		net, err := netint8.Parse(data)
		if err != nil {
			panic(err)
		}
		ev = mcts.NetEvaluator{Net: net}
	}
	eng := mcts.Engine{Eval: ev}
	if err := uci.Run(os.Stdin, os.Stdout, eng); err != nil {
		os.Exit(1)
	}
}
