package mcts

import (
	"math/rand"
	"testing"

	"github.com/Xordata/shelter-chess/internal/board"
)

func TestThreadedMateIn1(t *testing.T) {
	// Тот же мат в 1, что и в последовательном тесте, но root-параллельно.
	b, err := board.ParseFEN("6k1/5ppp/8/8/8/8/5PPP/R3R1K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	for trial := 0; trial < 5; trial++ {
		s := &Search{Eval: Material{}, C: 1.25, Threads: 4}
		mv, err := s.Run(b, 64, 0, rand.New(rand.NewSource(int64(trial))))
		if err != nil {
			t.Fatal(err)
		}
		b.Make(mv)
		if b.Status() != board.StatusCheckmate {
			t.Fatalf("trial %d: move %s is not mate", trial, mv.UCI())
		}
		b.Unmake()
	}
}

func TestThreadedVisitsCoverage(t *testing.T) {
	// При sims > числа легальных ходов все дети root'а обязаны быть посещены
	// (claim неразкрытых детей приоритетен), сумма pol = 1.
	b, _ := board.ParseFEN(board.StartFEN)
	s := &Search{Eval: Material{}, C: 1.25, Threads: 4}
	_, pol, _, err := s.RunFull(b, 200, 0.0, rand.New(rand.NewSource(7)))
	if err != nil {
		t.Fatal(err)
	}
	n := len(b.LegalMoves())
	if len(pol) != n {
		t.Fatalf("pol len %d != legal %d", len(pol), n)
	}
	var sum float64
	for i, p := range pol {
		if p <= 0 {
			t.Fatalf("child %d unvisited (p=%v)", i, p)
		}
		sum += p
	}
	if sum < 0.999 || sum > 1.001 {
		t.Fatalf("pol sum %v", sum)
	}
}

func TestThreadedEndgameNoStarvation(t *testing.T) {
	// Узкое дерево (эндшпиль) с 8 воркерами: поиск обязан завершиться и
	// вернуть легальный ход (защита от deadlock/starvation при ветвлении < threads).
	b, _ := board.ParseFEN("8/8/8/8/8/4k3/8/R3K3 w Q - 0 1")
	s := &Search{Eval: Material{}, C: 1.25, Threads: 8}
	mv, err := s.Run(b, 400, 0, rand.New(rand.NewSource(3)))
	if err != nil {
		t.Fatal(err)
	}
	legal := false
	for _, m := range b.LegalMoves() {
		if m == mv {
			legal = true
		}
	}
	if !legal {
		t.Fatalf("illegal move %s", mv.UCI())
	}
}

func TestThreadedStress(t *testing.T) {
	// Стресс: много sims, 16 воркеров — ловит гонки/зависания на практике
	// (go test -race там, где доступен; здесь — корректность и завершаемость).
	b, _ := board.ParseFEN("r1bqkbnr/pppp1ppp/2n5/4p3/2B1P3/5N2/PPPP1PPP/RNBQK2R w KQkq - 4 4")
	s := &Search{Eval: Material{}, C: 1.25, Threads: 16}
	for i := 0; i < 3; i++ {
		mv, pol, v, err := s.RunFull(b, 2000, 0.0, rand.New(rand.NewSource(int64(i))))
		if err != nil {
			t.Fatal(err)
		}
		if v < -1.001 || v > 1.001 {
			t.Fatalf("value out of range: %v", v)
		}
		var sum float64
		for _, p := range pol {
			sum += p
		}
		if sum < 0.999 || sum > 1.001 {
			t.Fatalf("pol sum %v", sum)
		}
		legal := false
		for _, m := range b.LegalMoves() {
			if m == mv {
				legal = true
			}
		}
		if !legal {
			t.Fatalf("illegal move %s", mv.UCI())
		}
	}
}

func TestThreadedTimeBudget(t *testing.T) {
	// ms-бюджет: поиск завершается и при малом бюджете (sims завышены).
	b, _ := board.ParseFEN(board.StartFEN)
	s := &Search{Eval: Material{}, C: 1.25, Threads: 4, MaxMs: 50}
	mv, err := s.Run(b, 1000000, 0, rand.New(rand.NewSource(11)))
	if err != nil {
		t.Fatal(err)
	}
	legal := false
	for _, m := range b.LegalMoves() {
		if m == mv {
			legal = true
		}
	}
	if !legal {
		t.Fatalf("illegal move %s", mv.UCI())
	}
}
