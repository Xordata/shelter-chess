// Command shelterchess — нейронный шахматный движок Shelter Chess.
// Говорит по UCI через stdin/stdout; чистый Go, CGO_ENABLED=0.
//
// -net file.sch1 — играть обученной сетью (без флага — эвристика Material).
// Ключи задаются в командной строке и защищают опции от setoption:
// -level 5 (1..5), -sims 2000 (перебивает level), -movetime 500 (мс),
// -tactics=false — выключить фильтр зевков.
package main

import (
	"flag"
	"os"

	"github.com/Xordata/shelter-chess/internal/engine"
	"github.com/Xordata/shelter-chess/internal/mcts"
	"github.com/Xordata/shelter-chess/internal/netint8"
	"github.com/Xordata/shelter-chess/internal/uci"
)

func main() {
	netPath := flag.String("net", "", "файл весов SCH1 (пусто — заглушка Material)")
	level := flag.Int("level", 3, "уровень 1..5 (бюджет симуляций и температура)")
	sims := flag.Int("sims", 0, "симуляций на ход (0 = по уровню; >0 перебивает уровень)")
	movetime := flag.Int("movetime", 500, "миллисекунд на ход (справочно)")
	tactics := flag.Bool("tactics", true, "фильтр зевков: не вешать фигуры, брать бесплатные")
	threads := flag.Int("threads", 1, "воркеров MCTS (1 = последовательный поиск)")
	reuse := flag.Bool("reuse", true, "наследовать дерево поиска прошлого хода")
	solver := flag.Bool("solver", true, "решатель мата в корне (мат ≤3 + запрет под мат в 1)")
	boost := flag.Bool("boost", true, "адаптивный бюджет: ×2 sims под матовой угрозой")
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
	eng := &mcts.Engine{Eval: ev}
	opts := engine.Options{
		Level: *level, Simulations: *sims, TimeMs: *movetime, Tactics: *tactics,
		Threads: *threads, Reuse: *reuse, NoSolver: !*solver, NoBoost: !*boost,
		Locked: map[string]bool{}, Net: *netPath,
	}
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "level":
			opts.Locked["level"] = true
		case "sims":
			opts.Locked["simulations"] = true
		case "movetime":
			opts.Locked["movetimems"] = true
		case "tactics":
			opts.Locked["tactics"] = true
		case "threads":
			opts.Locked["threads"] = true
		case "reuse":
			opts.Locked["reuse"] = true
		case "solver":
			opts.Locked["solver"] = true
		case "boost":
			opts.Locked["boost"] = true
		}
	})
	if err := uci.Run(os.Stdin, os.Stdout, eng, opts); err != nil {
		os.Exit(1)
	}
}
