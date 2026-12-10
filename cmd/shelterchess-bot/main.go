// Command shelterchess-bot — «одна кнопка»: обученная сеть вшита в exe
// (go:embed), бюджет хода задан по умолчанию — гадать «что запускаем и
// с какими параметрами» не нужно. Перед каждым bestmove движок печатает
// info string с фактической конфигурацией.
//
// Перед сборкой скопировать сеть в каталог пакета:
//
//	cp dist/teacher10.sch1 cmd/shelterchess-bot/
//	go build -trimpath -ldflags "-s -w" -o dist/shelterchess-bot.exe ./cmd/shelterchess-bot
//
// Флаги остались только для экспериментов: -sims перебивает бюджет,
// -tactics=false выключает фильтр зевков.
package main

import (
	_ "embed"
	"flag"
	"os"
	"strconv"

	"github.com/Xordata/shelter-chess/internal/engine"
	"github.com/Xordata/shelter-chess/internal/mcts"
	"github.com/Xordata/shelter-chess/internal/netint8"
	"github.com/Xordata/shelter-chess/internal/uci"
)

//go:embed teacher10.sch1
var netData []byte

const netName = "teacher10.sch1"

func main() {
	sims := flag.Int("sims", 11500, "симуляций на ход (0 = по уровню)")
	level := flag.Int("level", 3, "уровень 1..5 (бюджет по умолчанию, если -sims 0)")
	tactics := flag.Bool("tactics", true, "фильтр зевков: не вешать фигуры, брать бесплатные")
	flag.Parse()

	net, err := netint8.Parse(netData)
	if err != nil {
		panic(err)
	}
	eng := mcts.Engine{Eval: mcts.NetEvaluator{Net: net}}
	opts := engine.Options{
		Level: *level, Simulations: *sims, TimeMs: 500, Tactics: *tactics,
		Locked: map[string]bool{"simulations": true},
		Net:    "embedded:" + netName,
		Name:   "Shelter Chess " + netName + " sims" + strconv.Itoa(*sims),
	}
	if err := uci.Run(os.Stdin, os.Stdout, eng, opts); err != nil {
		os.Exit(1)
	}
}
