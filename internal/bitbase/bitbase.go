// Package bitbase — табличные Distance-to-Mate для базовых эндшпилей
// K+Q vs K, K+R vs K, K+P vs K (сильная сторона — всегда «белые» в индексах).
//
// DTM в полуходах; 255 = не выигрывается (ничья/пат).
// Генерация — cmd/bitbgen (обратный BFS от матовых позиций).
package bitbase

import (
	"encoding/binary"
	"fmt"

	"github.com/Xordata/shelter-chess/internal/board"
)

const magic = 0x42425431 // «BBT1»

const (
	KindKQK = 0
	KindKRK = 1
	KindKPK = 2
	Unknown = 255
)

// Table — DTM-массив одного типа.
// Индексы (sq — 0..63, a1=0; пешка — поле 8..63, без 1-й и 8-й горизонталей):
//
//	KQK/KRK: ((wk*64+bk)*64+psq)*2 + stm
//	KPK:     ((wk*64+bk)*48+(psq-8))*2 + stm
//	stm: 0 = ходит сильная сторона.
type Table struct {
	Kind uint32
	Dtm  []uint8
}

func Size(kind uint32) int {
	if kind == KindKPK {
		return 64 * 64 * 48 * 2
	}
	return 64 * 64 * 64 * 2
}

func (t *Table) Save() []byte {
	out := make([]byte, 8+len(t.Dtm))
	binary.LittleEndian.PutUint32(out[0:], magic)
	binary.LittleEndian.PutUint32(out[4:], t.Kind)
	copy(out[8:], t.Dtm)
	return out
}

func Load(data []byte) (*Table, error) {
	if len(data) < 8 {
		return nil, fmt.Errorf("bitbase: короткий файл")
	}
	k := binary.LittleEndian.Uint32(data[4:])
	if binary.LittleEndian.Uint32(data[0:]) != magic {
		return nil, fmt.Errorf("bitbase: bad magic")
	}
	if len(data)-8 != Size(k) {
		return nil, fmt.Errorf("bitbase: размер %d != %d", len(data)-8, Size(k))
	}
	dtm := make([]uint8, len(data)-8)
	copy(dtm, data[8:])
	return &Table{Kind: k, Dtm: dtm}, nil
}

// Исходы Query — с точки стороны, которая ходит.
const (
	NotApplicable = iota // не наш паттерн
	Draw                 // теоретическая ничья (K+K тоже)
	SideWins             // ходящая — сильная и выигрывает: Dtm до мата
	SideLoses            // ходящая — слабая и проигрывает: Dtm до её мата
)

// Query — распознаёт паттерн (2 короля + ровно одна фигура Q/R/P) и возвращает
// исход для стороны, которая ходит.
func Query(tables []*Table, b *board.Board) (outcome, dtm int) {
	var king [2]int = [2]int{-1, -1}
	var cnt [2]int // лишние фигуры по цветам
	var kind [2]board.Kind
	total := 0
	for r := 0; r < 8; r++ {
		for f := 0; f < 8; f++ {
			p := b.Sq[r*16+f]
			if p == 0 {
				continue
			}
			total++
			kd := board.Kind(p & 7)
			cl := board.Color(p >> 3)
			if kd == board.King {
				king[cl] = r*8 + f
			} else {
				cnt[cl]++
				kind[cl] = kd
			}
		}
	}
	if king[0] < 0 || king[1] < 0 {
		return NotApplicable, 0
	}
	if cnt[0] == 0 && cnt[1] == 0 {
		return Draw, 0
	}
	var strong board.Color
	if cnt[0] == 1 && cnt[1] == 0 {
		strong = board.White
	} else if cnt[1] == 1 && cnt[0] == 0 {
		strong = board.Black
	} else {
		return NotApplicable, 0
	}
	kd := kind[strong]
	if kd != board.Queen && kd != board.Rook && kd != board.Pawn {
		return NotApplicable, 0
	}
	// координаты таблицы: сильная сторона = «белые»
	weak := board.Color(1 - strong)
	w, k := king[strong], king[weak]
	ps := -1
	for r := 0; r < 8; r++ {
		for f := 0; f < 8; f++ {
			p := b.Sq[r*16+f]
			if p != 0 && board.Kind(p&7) == kd && board.Color(p>>3) == strong {
				ps = r*8 + f
			}
		}
	}
	if strong == board.Black {
		w, k, ps = w^56, k^56, ps^56
	}
	stm := 0
	if b.Turn != strong {
		stm = 1
	}
	var tk uint32
	var idx int
	switch kd {
	case board.Queen:
		tk = KindKQK
		idx = ((w*64+k)*64+ps)*2 + stm
	case board.Rook:
		tk = KindKRK
		idx = ((w*64+k)*64+ps)*2 + stm
	case board.Pawn:
		if ps/8 == 0 || ps/8 == 7 {
			return NotApplicable, 0
		}
		tk = KindKPK
		idx = ((w*64+k)*48+(ps-8))*2 + stm
	}
	for _, t := range tables {
		if t.Kind != tk {
			continue
		}
		d := t.Dtm[idx]
		if d == Unknown {
			return Draw, 0
		}
		if stm == 0 {
			return SideWins, int(d)
		}
		return SideLoses, int(d)
	}
	return NotApplicable, 0
}

// Value — значение ∈ [-1,1] для MCTS в шкале обучающих меток (1 − d/100).
func Value(outcome, dtm int) (float64, bool) {
	switch outcome {
	case Draw:
		return 0, true
	case SideWins:
		return mateScale(dtm), true
	case SideLoses:
		return -mateScale(dtm), true
	}
	return 0, false
}

func mateScale(dtm int) float64 {
	v := 1.0 - float64(dtm)/100.0
	if v < 0.4 {
		v = 0.4
	}
	return v
}
