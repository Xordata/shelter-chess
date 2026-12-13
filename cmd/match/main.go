// Command match — матч двух движков (A против B, цвета чередуются).
//
// Сторона: "material" или путь к .sch1. Результат — очки A, перфо-Эло.
// Пример: go run ./cmd/match -a net.sch1 -b material -games 20 -simsA 100 -simsB 100
package main

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"strings"
	"time"

	"github.com/Xordata/shelter-chess/internal/bitbase"
	"github.com/Xordata/shelter-chess/internal/board"
	"github.com/Xordata/shelter-chess/internal/mcts"
	"github.com/Xordata/shelter-chess/internal/netint8"
)

type side struct {
	name    string
	ev      mcts.Evaluator
	sims    int
	temp    float64
	threads int
	ms      int // мягкий бюджет мс на ход (многопоточно); 0 = только sims
	reuse   bool
	solver  bool
	boost   bool
}

func loadSide(name string, sims int, temp float64) side {
	s := side{name: name, sims: sims, temp: temp}
	if name == "material" {
		s.ev = mcts.Material{}
		return s
	}
	data, err := os.ReadFile(name)
	if err != nil {
		panic(err)
	}
	net, err := netint8.Parse(data)
	if err != nil {
		panic(err)
	}
	s.ev = mcts.NetEvaluator{Net: net}
	return s
}

func main() {
	var (
		aName    = flag.String("a", "material", "сторона A: material|файл.sch1")
		bName    = flag.String("b", "material", "сторона B: material|файл.sch1")
		games    = flag.Int("games", 10, "число партий")
		simsA    = flag.Int("simsA", 64, "симуляций A")
		simsB    = flag.Int("simsB", 64, "симуляций B")
		tempA    = flag.Float64("tempA", 0.1, "температура A")
		tempB    = flag.Float64("tempB", 0.1, "температура B")
		maxPly   = flag.Int("maxplies", 400, "лимит полуходов")
		seed     = flag.Int64("seed", time.Now().UnixNano(), "сид RNG")
		verbose  = flag.Bool("v", false, "печать каждой партии")
		pgnFile  = flag.String("pgn", "", "файл для записи партий (UCI-ходы, одна партия на строку)")
		fenList  = flag.String("fenlist", "", "файл со стартовыми FEN (по строке на партию, цикл)")
		threadsA = flag.Int("threadsA", 1, "воркеров MCTS стороны A")
		threadsB = flag.Int("threadsB", 1, "воркеров MCTS стороны B")
		msA      = flag.Int("msA", 0, "мягкий бюджет мс на ход A (0 = только sims)")
		msB      = flag.Int("msB", 0, "мягкий бюджет мс на ход B (0 = только sims)")
		reuseA   = flag.Bool("reuseA", false, "A наследует дерево прошлого хода (root tree reuse)")
		reuseB   = flag.Bool("reuseB", false, "B наследует дерево прошлого хода")
		solverA  = flag.Bool("solverA", true, "A: решатель мата в корне")
		solverB  = flag.Bool("solverB", true, "B: решатель мата в корне")
		boostA   = flag.Bool("boostA", true, "A: адаптивный бюджет ×2 sims под угрозой")
		boostB   = flag.Bool("boostB", true, "B: адаптивный бюджет")
	)
	flag.Parse()
	var pgnOut *os.File
	if *pgnFile != "" {
		var ferr error
		pgnOut, ferr = os.Create(*pgnFile)
		if ferr != nil {
			fmt.Println("не записать пгн:", ferr)
			os.Exit(2)
		}
		defer pgnOut.Close()
	}
	A := loadSide(*aName, *simsA, *tempA)
	B := loadSide(*bName, *simsB, *tempB)
	A.threads, A.ms, A.reuse = *threadsA, *msA, *reuseA
	B.threads, B.ms, B.reuse = *threadsB, *msB, *reuseB
	A.solver, B.solver = *solverA, *solverB
	A.boost, B.boost = *boostA, *boostB
	var fens []string
	if *fenList != "" {
		data, ferr := os.ReadFile(*fenList)
		if ferr != nil {
			fmt.Println("не прочитать fenlist:", ferr)
			os.Exit(2)
		}
		for _, ln := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			if strings.TrimSpace(ln) != "" {
				fens = append(fens, strings.TrimSpace(ln))
			}
		}
	}
	rng := rand.New(rand.NewSource(*seed))
	w, d, l := 0, 0, 0
	for g := 0; g < *games; g++ {
		aWhite := g%2 == 0
		fen := board.StartFEN
		if len(fens) > 0 {
			fen = fens[g%len(fens)]
		}
		var moves []string
		res := playMatch(rng, A, B, aWhite, *maxPly, fen, &moves)
		if pgnOut != nil {
			fmt.Fprintf(pgnOut, "%s | %s | %d\n", fen, strings.Join(moves, " "), res)
		}
		switch res {
		case 1:
			w++
		case 0:
			d++
		case -1:
			l++
		}
		if *verbose {
			fmt.Printf("игра %d (%s белыми): %d\n", g, sideName(&A, aWhite), res)
		}
	}
	score := (float64(w) + 0.5*float64(d)) / float64(*games)
	s := math.Min(math.Max(score, 0.001), 0.999)
	elo := 400 * math.Log10(s/(1-s))
	fmt.Printf("A=%s B=%s n=%d: W%d D%d L%d | очки A: %.1f%% | перфо-Эло A: %+.0f\n",
		A.name, B.name, *games, w, d, l, score*100, elo)
}

func sideName(s *side, white bool) string {
	if white {
		return s.name + "(б)"
	}
	return s.name + "(ч)"
}

// playMatch: +1 победа A, 0 ничья, -1 победа B.
func playMatch(rng *rand.Rand, A, B side, aWhite bool, maxPly int, startFen string, moves *[]string) int {
	b, _ := board.ParseFEN(startFen)
	var prevA, prevB *mcts.TreeState
	for ply := 0; ply < maxPly; ply++ {
		white := b.Turn == board.White
		cur := A
		prev := prevA
		if white != aWhite {
			cur = B
			prev = prevB
		}
		if !cur.reuse {
			prev = nil
		}
		s := &mcts.Search{Eval: cur.ev, C: 1.25, Threads: cur.threads, MaxMs: cur.ms}
		if _, isNet := cur.ev.(mcts.NetEvaluator); isNet {
			s.Tables = bitbase.Builtin()
		}
		mv, _, _, st, err := s.RunFullReuse(b, cur.sims, cur.temp, rng, prev)
		if white == aWhite {
			prevA = st
		} else {
			prevB = st
		}
		if err != nil {
			// мат/пат: ходящий проиграл (мат) или ничья (пат)
			if b.Status() == board.StatusCheckmate {
				if white == aWhite {
					return -1
				}
				return 1
			}
			return 0
		}
		if cur.boost && st != nil {
			threat, _ := mcts.MateThreat(b, mv, false)
			if threat || mcts.OppHasCheckAfter(b, mv) {
				if mv2, _, st2, err2 := s.RunMore(b, st, cur.sims, cur.temp, rng); err2 == nil {
					mv, st = mv2, st2
					if white == aWhite {
						prevA = st2
					} else {
						prevB = st2
					}
				}
			}
		}
		if cur.solver {
			mv, _ = mcts.ApplyMateSolver(b, mv, st, 3)
		}
		b.Make(mv)
		*moves = append(*moves, mv.UCI())
	}
	return 0
}
