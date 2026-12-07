package engine

import (
	"errors"
	"math/rand"

	"github.com/Xordata/shelter-chess/internal/board"
)

// ErrNoLegalMoves — в позиции нет легальных ходов (мат или пат).
var ErrNoLegalMoves = errors.New("shelter-chess: no legal moves")

// Random — движок «случайный легальный ход»: переходная ступень до MCTS,
// но уже с настоящими правилами (мат/пат корректны, UCI-ход валиден).
type Random struct{}

// Move возвращает равномерно случайный легальный ход.
func (Random) Move(fen string, _ Options) (string, error) {
	b, err := board.ParseFEN(fen)
	if err != nil {
		return "", err
	}
	ms := b.LegalMoves()
	if len(ms) == 0 {
		return "", ErrNoLegalMoves
	}
	return ms[rand.Intn(len(ms))].UCI(), nil
}
