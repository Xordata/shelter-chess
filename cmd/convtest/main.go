// Command convtest — проверка конверсии выигранных эндшпилей.
//
// Сеть играет сильной стороной против material-защитника из заданных FEN;
// зачёт — мат в -maxplies полуходов. Ловит «выиграно, но не дожимаю».
// Пример: go run ./cmd/convtest -net dist/teacher4.sch1
package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"time"

	"github.com/Xordata/shelter-chess/internal/bitbase"
	"github.com/Xordata/shelter-chess/internal/board"
	"github.com/Xordata/shelter-chess/internal/mcts"
	"github.com/Xordata/shelter-chess/internal/netint8"
)

var fens = []string{
	"8/8/8/8/8/4k3/8/R3K3 w - - 0 1", // K+R vs K, центр
	"k7/8/8/8/8/8/8/KR6 w - - 0 1",   // K+R vs K, край
	"7k/8/8/8/8/8/8/K6R w - - 0 1",   // K+R vs K, угол
	"8/8/8/8/8/3k4/8/R2K4 w - - 0 1", // K+R vs K, близко
	"8/8/8/8/8/4k3/8/Q3K3 w - - 0 1", // K+Q vs K
	"7K/P7/8/8/8/8/4k3/8 w - - 0 1",  // K+P vs K (пешка на пороге превращения)
}

func main() {
	var (
		netPath = flag.String("net", "", "путь к .sch1")
		sims    = flag.Int("sims", 100, "симуляций сети")
		maxPl   = flag.Int("maxplies", 80, "лимит полуходов на партию")
		verbose = flag.Bool("v", false, "печать каждого хода")
		only    = flag.Int("only", -1, "играть только FEN с этим индексом")
		seed    = flag.Int64("seed", time.Now().UnixNano(), "сид RNG")
	)
	flag.Parse()
	data, err := os.ReadFile(*netPath)
	if err != nil {
		panic(err)
	}
	net, err := netint8.Parse(data)
	if err != nil {
		panic(err)
	}
	rng := rand.New(rand.NewSource(*seed))
	pass := 0
	for i, fen := range fens {
		if *only >= 0 && i != *only {
			continue
		}
		b, err := board.ParseFEN(fen)
		if err != nil {
			fmt.Printf("FEN %d: ошибка %v\n", i, err)
			continue
		}
		mated := false
		for ply := 0; ply < *maxPl; ply++ {
			white := b.Turn == board.White
			var mv board.Move
			var serr error
			if white { // сеть — белые (все FEN w)
				s := &mcts.Search{Eval: mcts.NetEvaluator{Net: net}, C: 1.25, Tables: bitbase.Builtin()}
				mv, serr = s.Run(b, *sims, 0.1, rng)
			} else {
				s := &mcts.Search{Eval: mcts.Material{}, C: 1.25}
				mv, serr = s.Run(b, 30, 0.6, rng)
			}
			if serr != nil {
				if b.Status() == board.StatusCheckmate && !white {
					mated = true // мат чёрному королю
				}
				break
			}
			b.Make(mv)
			if *verbose {
				fmt.Printf("  ply %2d %s %s\n", ply, map[bool]string{true: "Б", false: "Ч"}[white], mv.UCI())
			}
			if b.Status() == board.StatusCheckmate {
				mated = white // мат поставила сторона, сделавшая ход (сеть — белые)
				break
			}
		}
		if mated {
			pass++
			fmt.Printf("FEN %d: МАТ ✓\n", i)
		} else {
			fmt.Printf("FEN %d: НЕ дожала ✗ (%s)\n", i, fen)
		}
	}
	fmt.Printf("итог: %d/%d\n", pass, len(fens))
	if pass < len(fens) {
		os.Exit(1)
	}
}
