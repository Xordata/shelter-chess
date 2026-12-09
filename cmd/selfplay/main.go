// Command selfplay — воркер самоигры: MCTS против MCTS, пишет сегмент SSG1.
//
// Пример: go run ./cmd/selfplay -games 8 -sims 64 -temp 1.0 -out Z:/Temp/seg0.ssg1
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"runtime"
	"sort"
	"time"

	"github.com/Xordata/shelter-chess/internal/bitbase"
	"github.com/Xordata/shelter-chess/internal/board"
	"github.com/Xordata/shelter-chess/internal/mcts"
	"github.com/Xordata/shelter-chess/internal/netint8"
	"github.com/Xordata/shelter-chess/internal/segments"
)

func main() {
	var (
		games    = flag.Int("games", 8, "число партий в сегменте")
		out      = flag.String("out", "", "файл сегмента (обязателен)")
		sims     = flag.Int("sims", 64, "симуляций на ход")
		temp     = flag.Float64("temp", 1.0, "температура выбора хода")
		maxPly   = flag.Int("maxplies", 400, "лимит полуходов (ничья по лимиту)")
		evalName = flag.String("eval", "material", "оценщик: material|net")
		netPath  = flag.String("net", "", "файл SCH1 для -eval net")
		seed     = flag.Int64("seed", time.Now().UnixNano(), "сид RNG")
	)
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "selfplay: -out обязателен")
		os.Exit(2)
	}
	var ev mcts.Evaluator
	switch *evalName {
	case "material":
		ev = mcts.Material{}
	case "net":
		data, err := os.ReadFile(*netPath)
		if err != nil {
			panic(err)
		}
		net, err := netint8.Parse(data)
		if err != nil {
			panic(err)
		}
		ev = mcts.NetEvaluator{Net: net}
	default:
		panic("неизвестный -eval: " + *evalName)
	}
	rng := rand.New(rand.NewSource(*seed))
	s := &mcts.Search{Eval: ev, C: 1.25}
	if _, isNet := ev.(mcts.NetEvaluator); isNet {
		s.Tables = bitbase.Builtin()
	}
	gs := make([]segments.Game, 0, *games)
	for i := 0; i < *games; i++ {
		g := playGame(s, rng, *sims, *temp, *maxPly)
		gs = append(gs, g)
		fmt.Printf("игра %d: result=%d plies=%d\n", i, g.Result, len(g.Pos))
	}
	meta, _ := json.Marshal(map[string]any{
		"eval": *evalName, "sims": *sims, "temp": *temp,
		"seed": *seed, "go": runtime.Version(),
		"ts": time.Now().UTC().Format(time.RFC3339),
	})
	f, err := os.Create(*out)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := segments.Write(f, mcts.NumPlanes, meta, gs); err != nil {
		panic(err)
	}
	fmt.Printf("сегмент записан: %s (%d игр)\n", *out, len(gs))
}

func playGame(s *mcts.Search, rng *rand.Rand, sims int, temp float64, maxPly int) segments.Game {
	b, _ := board.ParseFEN(board.StartFEN)
	type rec struct {
		planes []uint64
		policy []segments.Entry
		move   uint16
	}
	var recs []rec
	for ply := 0; ply < maxPly; ply++ {
		mv, pol, _, err := s.RunFull(b, sims, temp, rng)
		if err != nil {
			break // мат/пат
		}
		ms := b.LegalMoves()
		sum := map[uint16]float32{}
		for i, m := range ms {
			if i < len(pol) && pol[i] > 0 {
				idx := uint16(board.Pos64(m.From)*64 + board.Pos64(m.To))
				sum[idx] += float32(pol[i])
			}
		}
		ents := make([]segments.Entry, 0, len(sum))
		for idx, p := range sum {
			ents = append(ents, segments.Entry{Idx: idx, P: p})
		}
		sort.Slice(ents, func(i, j int) bool { return ents[i].Idx < ents[j].Idx })
		recs = append(recs, rec{
			planes: segments.PackPlanes(mcts.Planes(b)),
			policy: ents,
			move:   uint16(board.Pos64(mv.From)*64 + board.Pos64(mv.To)),
		})
		b.Make(mv)
	}
	// итог со стороны белых
	result := uint8(1)
	if b.Status() == board.StatusCheckmate {
		if b.Turn == board.White {
			result = 0
		} else {
			result = 2
		}
	}
	whiteVal := map[uint8]float32{0: -1, 1: 0, 2: 1}[result]
	g := segments.Game{Result: result}
	for i, r := range recs {
		v := whiteVal
		if i%2 == 1 { // ходили чёрные
			v = -whiteVal
		}
		g.Pos = append(g.Pos, segments.Position{Planes: r.planes, Policy: r.policy, Value: v, Move: r.move})
	}
	return g
}
