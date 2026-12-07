package mcts

import (
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/Xordata/shelter-chess/internal/board"
	"github.com/Xordata/shelter-chess/internal/netint8"
)

func TestPlanesStartpos(t *testing.T) {
	b, _ := board.ParseFEN(board.StartFEN)
	p := Planes(b)
	if len(p) != NumPlanes*64 {
		t.Fatalf("len %d", len(p))
	}
	// e2 белая пешка → плоскость Pawn(1), White(0): индекс 0*64+Pos64(e2)
	// e2 = ранг1 (0-based) col4 → 0x88 sq = 1*16+4=20 → Pos64=12
	if p[12] != 1 {
		t.Fatal("white pawn e2 missing")
	}
	// a8 чёрная ладья: чёрные R = plane 3*6+3=9
	if p[9*64+56] != 1 {
		t.Fatal("black rook a8 missing")
	}
	// stm=белые → плоскость 12 нулевая; рокировки все → 13..16 единичные
	for i := 0; i < 64; i++ {
		if p[12*64+i] != 0 || p[13*64+i] != 1 {
			t.Fatal("stm/castling planes wrong")
		}
	}
}

func TestNetEvaluatorSmoke(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "netint8", "testdata", "net_small.sch1"))
	if err != nil {
		t.Skip("run cmd/sch1gen first")
	}
	net, err := netint8.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := board.ParseFEN(board.StartFEN)
	ev := NetEvaluator{Net: net}
	policy, value := ev.Evaluate(b)
	ms := b.LegalMoves()
	if len(policy) != len(ms) {
		t.Fatalf("policy len %d, moves %d", len(policy), len(ms))
	}
	var sum float64
	for _, p := range policy {
		if p < 0 || math.IsNaN(p) {
			t.Fatalf("bad prob %v", p)
		}
		sum += p
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Fatalf("policy sum %v", sum)
	}
	if value < -1 || value > 1 {
		t.Fatalf("value %v", value)
	}
	// и сам поиск с сетью должен работать
	s := &Search{Eval: ev, C: 1.25}
	if _, err := s.Run(b, 20, 1.0, rand.New(rand.NewSource(1))); err != nil {
		t.Fatal(err)
	}
}
