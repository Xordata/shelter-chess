package uci

import (
	"testing"

	"github.com/Xordata/shelter-chess/internal/board"
)

func TestBuildHistoryRepetition(t *testing.T) {
	// кони сыграли туда-обратно: стартовая позиция встретилась дважды
	moves := []string{"g1f3", "g8f6", "f3g1", "f6g8"}
	h := buildHistory(board.StartFEN, moves)
	start := board.PositionKey(board.StartFEN)
	if h[start] != 2 {
		t.Errorf("стартовая: счётчик %d, ожидалось 2", h[start])
	}
	if len(h) != 4 { // старт(×2), после g1f3, после g8f6, после f3g1
		t.Errorf("уникальных позиций %d, ожидалось 4", len(h))
	}
}
