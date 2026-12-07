package mcts

import (
	"math/rand"
	"testing"

	"github.com/Xordata/shelter-chess/internal/board"
)

func TestMateIn1(t *testing.T) {
	// Ra8# / Re8# — мат в 1 (короля чёрных запирают собственные пешки).
	b, err := board.ParseFEN("6k1/5ppp/8/8/8/8/5PPP/R3R1K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	s := &Search{Eval: Material{}, C: 1.25}
	mv, err := s.Run(b, 64, 0, rand.New(rand.NewSource(1)))
	if err != nil {
		t.Fatal(err)
	}
	b.Make(mv)
	if b.Status() != board.StatusCheckmate {
		t.Fatalf("move %s is not mate (fen %s)", mv.UCI(), b.FEN())
	}
}

func TestNoMovesInMate(t *testing.T) {
	b, _ := board.ParseFEN("6k1/5ppp/8/8/8/8/5PPP/R3R1K1 b - - 1 1")
	// это не мат (ход есть) — проверим наоборот: пат из board_test
	bm, _ := board.ParseFEN("7k/5Q2/6K1/8/8/8/8/8 b - - 0 1")
	if bm.Status() != board.StatusStalemate {
		t.Fatal("bad test position")
	}
	_ = b
	s := &Search{Eval: Material{}, C: 1.25}
	if _, err := s.Run(bm, 16, 0, rand.New(rand.NewSource(1))); err != ErrNoMoves {
		t.Fatalf("expected ErrNoMoves, got %v", err)
	}
}

func TestDeterministicAtZeroTemp(t *testing.T) {
	b, _ := board.ParseFEN(board.StartFEN)
	s := &Search{Eval: Material{}, C: 1.25}
	var prev string
	for i := 0; i < 3; i++ {
		mv, err := s.Run(b, 50, 0, rand.New(rand.NewSource(42)))
		if err != nil {
			t.Fatal(err)
		}
		if i > 0 && mv.UCI() != prev {
			t.Fatalf("T=0 not deterministic: %s vs %s", mv.UCI(), prev)
		}
		prev = mv.UCI()
	}
}

// Механизм backprop материала: MCTS не вешает ферзя и берёт бесплатный.
func TestMaterialBackprop(t *testing.T) {
	// Белая ферзь d2; чёрная пешка e4 бьёт d3/f3 — туда ходить нельзя.
	b, _ := board.ParseFEN("4k3/8/8/8/4p3/8/3Q4/4K3 w - - 0 1")
	s := &Search{Eval: Material{}, C: 1.25}
	mv, err := s.Run(b, 100, 0, rand.New(rand.NewSource(7)))
	if err != nil {
		t.Fatal(err)
	}
	if mv.UCI() == "d2d3" || mv.UCI() == "d2f3" {
		t.Fatalf("hung the queen: %s", mv.UCI())
	}
	// Чёрная пешка e3 бьёт d2 — бесплатный ферзь обязан быть взят.
	b2, _ := board.ParseFEN("4k3/8/8/8/8/4p3/3Q4/4K3 b - - 0 1")
	mv2, err := s.Run(b2, 100, 0, rand.New(rand.NewSource(7)))
	if err != nil {
		t.Fatal(err)
	}
	if mv2.UCI() != "e3d2" {
		t.Fatalf("missed free queen: %s", mv2.UCI())
	}
}
