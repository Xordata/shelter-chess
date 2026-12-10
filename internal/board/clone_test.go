package board

import "testing"

func TestCloneIndependent(t *testing.T) {
	b, err := ParseFEN(StartFEN)
	if err != nil {
		t.Fatal(err)
	}
	c := b.Clone()
	ms := c.LegalMoves()
	c.Make(ms[0])
	if c.FEN() == b.FEN() {
		t.Fatal("clone shares state with original")
	}
	// original нетронут: 20 ходов, та же FEN
	if len(b.LegalMoves()) != 20 || b.FEN() != StartFEN {
		t.Fatal("original mutated")
	}
	c.Unmake()
	if c.FEN() != b.FEN() {
		t.Fatal("clone unmake mismatch")
	}
}
