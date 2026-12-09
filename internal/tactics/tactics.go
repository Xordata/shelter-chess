// Package tactics — тактическая безопасность для выбора корневого хода:
// что висит (атаковано больше, чем защищено) и что можно взять бесплатно.
// Геометрия атак — прямая по 0x88 (в отличие от LegalMoves — без учёта
// связок, консервативно и достаточно для фильтра зевков).
package tactics

import "github.com/Xordata/shelter-chess/internal/board"

var pieceVal = map[board.Kind]int{
	board.Pawn: 1, board.Knight: 3, board.Bishop: 3, board.Rook: 5, board.Queen: 9,
}

// Value — относительная ценность фигуры (король — 0).
func Value(k board.Kind) int { return pieceVal[k] }

var (
	knightOff = []int8{-33, -31, -18, -14, 14, 18, 31, 33}
	kingOff   = []int8{-17, -16, -15, -1, 1, 15, 16, 17}
	bishopOff = []int8{-17, -15, 15, 17}
	rookOff   = []int8{-16, -1, 1, 16}
)

func onBoard(sq int) bool { return sq&0x88 == 0 }

// attackers — сколько фигур цвета by бьют поле sq (псевдо-атаки, связки не учитываются).
func attackers(b *board.Board, sq uint8, by board.Color) int {
	n := 0
	// пешки: белая бьёт вперёд-наискосок => стоит на sq-17/sq-15
	if by == board.White {
		for _, d := range []int{-17, -15} {
			t := int(sq) + d
			if onBoard(t) && b.Sq[t] != 0 && board.Kind(b.Sq[t]&7) == board.Pawn &&
				board.Color(b.Sq[t]>>3) == board.White {
				n++
			}
		}
	} else {
		for _, d := range []int{17, 15} {
			t := int(sq) + d
			if onBoard(t) && b.Sq[t] != 0 && board.Kind(b.Sq[t]&7) == board.Pawn &&
				board.Color(b.Sq[t]>>3) == board.Black {
				n++
			}
		}
	}
	for _, d := range knightOff {
		t := int(sq) + int(d)
		if onBoard(t) && b.Sq[t] != 0 && board.Kind(b.Sq[t]&7) == board.Knight &&
			board.Color(b.Sq[t]>>3) == by {
			n++
		}
	}
	for _, d := range kingOff {
		t := int(sq) + int(d)
		if onBoard(t) && b.Sq[t] != 0 && board.Kind(b.Sq[t]&7) == board.King &&
			board.Color(b.Sq[t]>>3) == by {
			n++
		}
	}
	scan := func(dirs []int8, want ...board.Kind) {
		for _, d := range dirs {
			for t := int(sq) + int(d); onBoard(t); t += int(d) {
				if p := b.Sq[t]; p != 0 {
					if board.Color(p>>3) == by {
						k := board.Kind(p & 7)
						for _, w := range want {
							if k == w {
								n++
							}
						}
					}
					break
				}
			}
		}
	}
	scan(bishopOff, board.Bishop, board.Queen)
	scan(rookOff, board.Rook, board.Queen)
	return n
}

// Hanging — поля фигур цвета victim (не король, ценность >= minVal),
// атакованных больше, чем защищённых. Значение — ценность фигуры.
func Hanging(b *board.Board, victim board.Color, minVal int) map[uint8]int {
	opp := board.Color(1 - victim)
	out := map[uint8]int{}
	for r := 0; r < 8; r++ {
		for f := 0; f < 8; f++ {
			sq := uint8(r*16 + f)
			p := b.Sq[sq]
			if p == 0 || board.Color(p>>3) != victim {
				continue
			}
			k := board.Kind(p & 7)
			if k == board.King {
				continue
			}
			v := Value(k)
			if v < minVal {
				continue
			}
			if attackers(b, sq, opp) > attackers(b, sq, victim) {
				out[sq] = v
			}
		}
	}
	return out
}
