package tactics

import (
	"testing"

	"github.com/Xordata/shelter-chess/internal/board"
)

// 0x88: d5 = 4*16+3 = 67; b2 = 1*16+1 = 17; c4 = 3*16+2 = 50.
func TestHangingFreeQueen(t *testing.T) {
	b, _ := board.ParseFEN("4k3/8/8/3q4/8/2N5/8/4K3 w - - 0 1")
	h := Hanging(b, board.Black, 3)
	if h[67] != 9 {
		t.Errorf("висящий ферзь d5 не помечен: %v", h)
	}
}

func TestHangingRb2Blunder(t *testing.T) {
	// позиция партии владельца после 15...Nxh2: 16.Rb2?? — ладья под коня c4
	b, _ := board.ParseFEN("4rrk1/pppbqpp1/7p/3p4/PPn1p3/2P3PN/R2PPPBn/3QK1R1 w - - 0 16")
	mv, err := b.ParseMove("a2b2")
	if err != nil {
		t.Fatal(err)
	}
	b.Make(mv)
	if h := Hanging(b, board.White, 3); h[17] != 5 {
		t.Errorf("ладья на b2 не помечена висящей: %v", h)
	}
	b.Unmake()
	q, _ := b.ParseMove("d1c2")
	b.Make(q)
	if h := Hanging(b, board.White, 3); len(h) > 0 {
		t.Errorf("после безопасного Qc2 ложные висящие: %v", h)
	}
	b.Unmake()
}

func TestKnightUnderAttack(t *testing.T) {
	// белый конь на c4 бьётся конём e5 и не защищён — как 11.Nc4?? из партии
	b, _ := board.ParseFEN("4k3/8/8/4n3/2N5/8/8/4K3 b - - 0 1")
	h := Hanging(b, board.White, 3)
	if h[50] != 3 {
		t.Errorf("конь c4 не помечен висящим: %v", h)
	}
}

func TestQueenSacOnCheaperAttacker(t *testing.T) {
	// паттерн 5.Qa5?? из второй партии: ферзь защищён пешкой b4,
	// но бьётся конём c6 (3 < 9) — размен проигрывает ферзя
	b, _ := board.ParseFEN("4k3/8/2n5/8/QP6/8/8/4K3 w - - 0 5")
	mv, err := b.ParseMove("a4a5")
	if err != nil {
		t.Fatal(err)
	}
	b.Make(mv)
	h := Hanging(b, board.White, 3)
	if h[64] != 9 { // a5 = r=4,f=0 → 64
		t.Errorf("Qa5 под коня не помечен потерей: %v", h)
	}
	b.Unmake()
}

func TestDefendedPieceNotFlagged(t *testing.T) {
	// конь c4 защищён пешкой b3 — не висит
	b, _ := board.ParseFEN("4k3/8/8/4n3/2N5/1P6/8/4K3 b - - 0 1")
	h := Hanging(b, board.White, 3)
	if _, ok := h[50]; ok {
		t.Errorf("защищённый конь c4 ложно помечен: %v", h)
	}
}
