package board

import "strings"

// PositionKey — идентификатор позиции для детектора повторов: FEN без
// получасового счётчика и нумерации ходов (считаются рокировки и взятие на проходе).
func PositionKey(fen string) string {
	f := strings.Fields(fen)
	if len(f) < 4 {
		return fen
	}
	return strings.Join(f[:4], " ")
}
