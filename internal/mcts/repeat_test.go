package mcts

import (
	"math/rand"
	"testing"

	"github.com/Xordata/shelter-chess/internal/board"
)

func TestRepeatPenaltyChangesPick(t *testing.T) {
	b, _ := board.ParseFEN(board.StartFEN)
	// два вымышленных ребёнка с визитами 10 и 5
	e2e3, _ := b.ParseMove("e2e3")
	d2d4, _ := b.ParseMove("d2d4")
	root := &node{children: []*node{
		{move: e2e3, visits: 10},
		{move: d2d4, visits: 5},
	}}
	s := &Search{Eval: Material{}, Repeats: map[string]int{}}
	// штраф за воссоздание позиции после e2e3
	b.Make(e2e3)
	key := board.PositionKey(b.FEN())
	b.Unmake()
	s.Repeats[key] = 1

	w := s.rootWeights(b, root)
	if w[0] >= w[1] {
		t.Fatalf("штраф не сработал: w(e2e3)=%.1f w(d2d4)=%.1f", w[0], w[1])
	}
	mv := pick(root, 0, rand.New(rand.NewSource(1)), w)
	if mv != d2d4 {
		t.Errorf("выбран %s, ожидался d2d4", mv.UCI())
	}
	// без штрафа — как раньше, по визитам
	s2 := &Search{Eval: Material{}}
	if mv := pick(root, 0, rand.New(rand.NewSource(1)), s2.rootWeights(b, root)); mv != e2e3 {
		t.Errorf("без повторов выбран %s, ожидался e2e3", mv.UCI())
	}
}
