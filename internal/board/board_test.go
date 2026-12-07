package board

import "testing"

// Классические perft-позиции (chessprogramming.org).
func TestPerft(t *testing.T) {
	cases := []struct {
		name string
		fen  string
		want []uint64 // глубины 1..len
	}{
		{"startpos", StartFEN, []uint64{20, 400, 8902, 197281, 4865609}},
		{"kiwipete", "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1",
			[]uint64{48, 2039, 97862, 4085603}},
		{"pos3", "8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1",
			[]uint64{14, 191, 2812, 43238, 674624}},
		{"pos4", "r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1",
			[]uint64{6, 264, 9467, 422333}},
		{"pos6", "n1n5/PPPk4/8/8/8/8/4Kppp/5N1N b - - 0 1",
			[]uint64{24, 496, 9483, 182838}},
	}
	for _, c := range cases {
		b, err := ParseFEN(c.fen)
		if err != nil {
			t.Fatalf("%s: ParseFEN: %v", c.name, err)
		}
		for d, want := range c.want {
			if got := Perft(b, d+1); got != want {
				t.Errorf("%s perft(%d) = %d, want %d", c.name, d+1, got, want)
			}
		}
	}
}

func TestFENRoundTrip(t *testing.T) {
	for _, fen := range []string{
		StartFEN,
		"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1",
		"8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 b - - 3 41",
	} {
		b, err := ParseFEN(fen)
		if err != nil {
			t.Fatalf("%q: %v", fen, err)
		}
		if got := b.FEN(); got != fen {
			t.Errorf("round-trip:\n got %q\nwant %q", got, fen)
		}
	}
}

func TestMakeUnmakeRestore(t *testing.T) {
	b, err := ParseFEN("r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	before := b.FEN()
	for _, m := range b.LegalMoves() {
		b.Make(m)
		b.Unmake()
		if got := b.FEN(); got != before {
			t.Fatalf("after %s make/unmake:\n got %q\nwant %q", m.UCI(), got, before)
		}
	}
}

func TestParseMoveAndMates(t *testing.T) {
	b, err := ParseFEN(StartFEN)
	if err != nil {
		t.Fatal(err)
	}
	m, err := b.ParseMove("e2e4")
	if err != nil {
		t.Fatal(err)
	}
	if m.UCI() != "e2e4" {
		t.Fatalf("UCI = %s", m.UCI())
	}
	if _, err := b.ParseMove("e2e5"); err == nil {
		t.Fatal("illegal move accepted")
	}
	// мат ферзём ладьёй: Rd1#? — классический «учительский» мат.
	bm, err := ParseFEN("6k1/5ppp/8/8/8/8/5PPP/R5K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	bm.Make(mustMove(t, bm, "a1a8"))
	if bm.Status() != StatusCheckmate {
		t.Fatalf("expected mate, got %v (fen %s)", bm.Status(), bm.FEN())
	}
	// пат: чёрный король a8, ферзь b6... классика.
	bs, err := ParseFEN("7k/5Q2/6K1/8/8/8/8/8 b - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if bs.Status() != StatusStalemate {
		t.Fatalf("expected stalemate, got %v", bs.Status())
	}
}

func mustMove(t *testing.T, b *Board, uci string) Move {
	t.Helper()
	m, err := b.ParseMove(uci)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestApplyUCIMoves(t *testing.T) {
	b, err := ApplyUCIMoves(StartFEN, []string{"e2e4", "e7e5", "g1f3", "b8c6", "f1b5", "g8f6", "e1g1"})
	if err != nil {
		t.Fatal(err)
	}
	if b.Castle&(WKingSide|WQueenSide) != 0 {
		t.Fatal("castling rights not cleared after O-O")
	}
	if b.Sq[6] != piece(King, White) || b.Sq[5] != piece(Rook, White) || b.Sq[7] != 0 {
		t.Fatalf("castled rook/king misplaced: %d %d %d", b.Sq[4], b.Sq[5], b.Sq[6])
	}
}
