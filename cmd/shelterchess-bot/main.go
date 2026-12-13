// Command shelterchess-bot — «одна кнопка»: сеть вшита в exe (go:embed),
// ВСЕ настройки читаются из shelterchess-bot.ini рядом с исполняемым файлом.
// Приоритет: явный флаг командной строки > ini > встроенный дефолт.
// Перед каждым bestmove движок печатает info string с фактической конфигурацией.
//
// Сборка (сеть копируется в пакет, она в .gitignore):
//
//	cp dist/<боевая>.sch1 cmd/shelterchess-bot/net.sch1
//	go build -trimpath -ldflags "-s -w" -o dist/shelterchess-bot.exe ./cmd/shelterchess-bot
package main

import (
	_ "embed"
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Xordata/shelter-chess/internal/engine"
	"github.com/Xordata/shelter-chess/internal/mcts"
	"github.com/Xordata/shelter-chess/internal/netint8"
	"github.com/Xordata/shelter-chess/internal/uci"
)

//go:embed net.sch1
var netData []byte

const embeddedNet = "embedded:net.sch1"

func main() {
	// Флаги — аварийный люк: явный флаг перебивает ini.
	fs := flag.NewFlagSet("shelterchess-bot", flag.ExitOnError)
	sims := fs.Int("sims", 0, "симуляций на ход (перебивает ini)")
	level := fs.Int("level", 0, "уровень 1..5 (перебивает ini)")
	tactics := fs.Bool("tactics", true, "фильтр зевков (перебивает ini)")
	movetime := fs.Int("movetime", 0, "мс на ход, справочно (перебивает ini)")
	reuse := fs.Bool("reuse", true, "наследовать дерево поиска прошлого хода (перебивает ini)")
	solver := fs.Bool("solver", true, "решатель мата в корне (перебивает ini)")
	boost := fs.Bool("boost", true, "адаптивный бюджет ×2 sims под угрозой (перебивает ini)")
	fs.Parse(os.Args[1:])
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

	dir := exeDir()
	cfgPath := filepath.Join(dir, "shelterchess-bot.ini")
	cfg, warns, err := loadINI(cfgPath)
	if err != nil {
		warns = append(warns, "ini: "+err.Error())
	}
	cfgTag := "ini:нет"
	if cfg != nil {
		cfgTag = "ini:" + filepath.Base(cfgPath)
	}

	// Дефолты зашитые; ini поверх; явные флаги поверх ini.
	simsV := iniInt(cfg, "sims", 11500, &warns)
	if set["sims"] {
		simsV = *sims
	}
	levelV := iniInt(cfg, "level", 3, &warns)
	if set["level"] {
		levelV = *level
	}
	movetimeV := iniInt(cfg, "movetime", 500, &warns)
	if set["movetime"] {
		movetimeV = *movetime
	}
	tacticsV := iniBool(cfg, "tactics", true, &warns)
	if set["tactics"] {
		tacticsV = *tactics
	}
	reuseV := iniBool(cfg, "reuse", true, &warns)
	if set["reuse"] {
		reuseV = *reuse
	}
	solverV := iniBool(cfg, "solver", true, &warns)
	if set["solver"] {
		solverV = *solver
	}
	boostV := iniBool(cfg, "boost", true, &warns)
	if set["boost"] {
		boostV = *boost
	}
	netV := iniStr(cfg, "net", "embedded", &warns)
	nameV := iniStr(cfg, "name", "", &warns)

	netDataUse := netData
	netLabel := embeddedNet
	if netV != "" && !strings.EqualFold(netV, "embedded") {
		p := netV
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			warns = append(warns, "net: "+err.Error()+" (откат на embedded)")
		} else {
			netDataUse, netLabel = data, filepath.Base(p)
		}
	}

	net, err := netint8.Parse(netDataUse)
	if err != nil {
		panic(err)
	}
	if nameV == "" {
		nameV = "Shelter Chess " + netLabel + " sims" + strconv.Itoa(simsV)
	}
	if len(warns) > 0 {
		nameV += " [cfg: " + strings.Join(warns, "; ") + "]"
	}

	eng := &mcts.Engine{Eval: mcts.NetEvaluator{Net: net}}
	opts := engine.Options{
		Level: levelV, Simulations: simsV, TimeMs: movetimeV, Tactics: tacticsV,
		Reuse:    reuseV,
		NoSolver: !solverV,
		NoBoost:  !boostV,
		Threads:  iniInt(cfg, "threads", 1, &warns),
		Locked:   map[string]bool{"simulations": true},
		Net:      netLabel,
		Name:     nameV,
		Cfg:      cfgTag,
	}
	if err := uci.Run(os.Stdin, os.Stdout, eng, opts); err != nil {
		os.Exit(1)
	}
}
