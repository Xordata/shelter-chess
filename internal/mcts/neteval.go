package mcts

import (
	"math"

	"github.com/Xordata/shelter-chess/internal/board"
	"github.com/Xordata/shelter-chess/internal/netint8"
)

// NumPlanes — размер набора плоскостей v0.
const NumPlanes = 17

// Planes — кодирование позиции v0: 12 фигурных плоскостей (цвет × тип),
// плоскость «ход чёрных», 4 плоскости прав рокировки. Порядок:
// [белые P N B R Q K][чёрные P N B R Q K][stm][K Q k q].
func Planes(b *board.Board) []float32 {
	p := make([]float32, NumPlanes*64)
	for sq := 0; sq < 120; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		k, c, ok := b.PieceAt(uint8(sq))
		if !ok {
			continue
		}
		p[(int(c)*6+int(k)-1)*64+board.Pos64(uint8(sq))] = 1
	}
	if b.Turn == board.Black {
		for i := 0; i < 64; i++ {
			p[12*64+i] = 1
		}
	}
	for i, bit := range []uint8{board.WKingSide, board.WQueenSide, board.BKingSide, board.BQueenSide} {
		if b.Castle&bit != 0 {
			base := (13 + i) * 64
			for j := 0; j < 64; j++ {
				p[base+j] = 1
			}
		}
	}
	return p
}

// NetEvaluator — Evaluator поверх SCH1-сети: policy по легальным ходам
// (softmax по from×to-логитам), value из головы сети.
type NetEvaluator struct{ Net *netint8.Net }

// Evaluate возвращает policy (по чину LegalMoves) и value ∈ [-1,1].
func (e NetEvaluator) Evaluate(b *board.Board) ([]float64, float64) {
	logits, value := e.Net.Forward(Planes(b))
	ms := b.LegalMoves()
	policy := make([]float64, len(ms))
	maxl := math.Inf(-1)
	for i, m := range ms {
		l := logits[board.Pos64(m.From)*64+board.Pos64(m.To)]
		policy[i] = l
		if l > maxl {
			maxl = l
		}
	}
	var sum float64
	for i := range policy {
		policy[i] = math.Exp(policy[i] - maxl)
		sum += policy[i]
	}
	for i := range policy {
		policy[i] /= sum
	}
	return policy, value
}
