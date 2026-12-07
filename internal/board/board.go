// Package board — шахматная позиция: FEN, легальные ходы, make/unmake.
//
// Представление 0x88: квадрат = ранг*16 + файл (ранг 0 = «1»);
// выход за доску определяется тривиально: sq&0x88 != 0.
package board

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Color — сторона хода.
type Color uint8

// Стороны.
const (
	White Color = 0
	Black Color = 1
)

// Kind — тип фигуры.
type Kind uint8

// Типы фигур.
const (
	Empty  Kind = 0
	Pawn   Kind = 1
	Knight Kind = 2
	Bishop Kind = 3
	Rook   Kind = 4
	Queen  Kind = 5
	King   Kind = 6
)

// Права рокировки (битовая маска).
const (
	WKingSide  uint8 = 1 << 0
	WQueenSide uint8 = 1 << 1
	BKingSide  uint8 = 1 << 2
	BQueenSide uint8 = 1 << 3
)

// Флаги ходов.
const (
	FlagNormal uint8 = iota
	FlagDoublePush
	FlagEnPassant
	FlagCastle
)

// ErrFEN — позиция не распарсилась.
var ErrFEN = errors.New("board: bad FEN")

// StartFEN — начальная позиция.
const StartFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

// Move — ход: из, в, превращение, флаг.
type Move struct {
	From, To uint8
	Promo    Kind
	Flag     uint8
}

// UCI — строка хода в нотации UCI (e2e4, e7e8q).
func (m Move) UCI() string {
	s := squareName(m.From) + squareName(m.To)
	if m.Promo != Empty {
		s += strings.ToLower(string(" PNBRQ"[m.Promo]))
	}
	return s
}

type histEntry struct {
	mv       Move
	captured uint8
	castle   uint8
	ep       int8
	half     int
	king     [2]uint8
}

// Board — позиция с историей для unmake.
type Board struct {
	Sq     [128]uint8
	Turn   Color
	Castle uint8
	EP     int8 // поле взятия на проходе; -1 = нет
	Half   int
	Full   int

	king [2]uint8
	hist []histEntry
}

func piece(k Kind, c Color) uint8 { return uint8(k) | uint8(c)<<3 }
func kindOf(p uint8) Kind         { return Kind(p & 7) }
func colorOf(p uint8) Color       { return Color(p >> 3) }

func fileOf(s uint8) int        { return int(s & 15) }
func rankOf(s uint8) int        { return int(s >> 4) }
func onBoard(s int) bool        { return s&0x88 == 0 }
func squareName(s uint8) string { return string(rune('a'+fileOf(s))) + string(rune('1'+rankOf(s))) }

func charPiece(ch rune) (Kind, Color, bool) {
	switch ch {
	case 'P':
		return Pawn, White, true
	case 'N':
		return Knight, White, true
	case 'B':
		return Bishop, White, true
	case 'R':
		return Rook, White, true
	case 'Q':
		return Queen, White, true
	case 'K':
		return King, White, true
	case 'p':
		return Pawn, Black, true
	case 'n':
		return Knight, Black, true
	case 'b':
		return Bishop, Black, true
	case 'r':
		return Rook, Black, true
	case 'q':
		return Queen, Black, true
	case 'k':
		return King, Black, true
	}
	return Empty, White, false
}

func pieceChar(p uint8) string {
	c := string(" PNBRQK"[kindOf(p)])
	if colorOf(p) == Black {
		return strings.ToLower(c)
	}
	return c
}

// ParseSquare — «e4» → индекс 0x88.
func ParseSquare(s string) (uint8, error) {
	if len(s) != 2 || s[0] < 'a' || s[0] > 'h' || s[1] < '1' || s[1] > '8' {
		return 0, ErrFEN
	}
	return uint8(int(s[1]-'1')*16 + int(s[0]-'a')), nil
}

// ParseFEN — разбор позиции из FEN (поля 4–6: ep, halfmove, fullmove — факультативны).
func ParseFEN(fen string) (*Board, error) {
	f := strings.Fields(fen)
	if len(f) < 4 {
		return nil, ErrFEN
	}
	b := &Board{EP: -1}
	rank, file := 7, 0
	for _, ch := range f[0] {
		switch {
		case ch >= '1' && ch <= '8':
			file += int(ch - '0')
		case ch == '/':
			rank--
			file = 0
		default:
			k, c, ok := charPiece(ch)
			if !ok || rank < 0 || file > 7 {
				return nil, ErrFEN
			}
			s := rank*16 + file
			b.Sq[s] = piece(k, c)
			if k == King {
				b.king[c] = uint8(s)
			}
			file++
		}
	}
	if rank != 0 || file > 8 {
		return nil, ErrFEN
	}
	switch f[1] {
	case "w":
		b.Turn = White
	case "b":
		b.Turn = Black
	default:
		return nil, ErrFEN
	}
	if f[2] != "-" {
		for _, ch := range f[2] {
			switch ch {
			case 'K':
				b.Castle |= WKingSide
			case 'Q':
				b.Castle |= WQueenSide
			case 'k':
				b.Castle |= BKingSide
			case 'q':
				b.Castle |= BQueenSide
			default:
				return nil, ErrFEN
			}
		}
	}
	if f[3] != "-" {
		s, err := ParseSquare(f[3])
		if err != nil {
			return nil, err
		}
		b.EP = int8(s)
	}
	if len(f) >= 5 {
		v, err := strconv.Atoi(f[4])
		if err != nil {
			return nil, ErrFEN
		}
		b.Half = v
	}
	if len(f) >= 6 {
		v, err := strconv.Atoi(f[5])
		if err != nil {
			return nil, ErrFEN
		}
		b.Full = v
	}
	return b, nil
}

// FEN — сериализация позиции (полупоследовательна к ParseFEN).
func (b *Board) FEN() string {
	var sb strings.Builder
	for r := 7; r >= 0; r-- {
		empty := 0
		for f := 0; f < 8; f++ {
			p := b.Sq[r*16+f]
			if p == 0 {
				empty++
				continue
			}
			if empty > 0 {
				sb.WriteString(strconv.Itoa(empty))
				empty = 0
			}
			sb.WriteString(pieceChar(p))
		}
		if empty > 0 {
			sb.WriteString(strconv.Itoa(empty))
		}
		if r > 0 {
			sb.WriteByte('/')
		}
	}
	sb.WriteString(" ")
	if b.Turn == White {
		sb.WriteString("w")
	} else {
		sb.WriteString("b")
	}
	cs := ""
	if b.Castle&WKingSide != 0 {
		cs += "K"
	}
	if b.Castle&WQueenSide != 0 {
		cs += "Q"
	}
	if b.Castle&BKingSide != 0 {
		cs += "k"
	}
	if b.Castle&BQueenSide != 0 {
		cs += "q"
	}
	if cs == "" {
		cs = "-"
	}
	sb.WriteString(" " + cs + " ")
	if b.EP < 0 {
		sb.WriteString("-")
	} else {
		sb.WriteString(squareName(uint8(b.EP)))
	}
	sb.WriteString(" " + strconv.Itoa(b.Half) + " " + strconv.Itoa(b.Full))
	return sb.String()
}

var (
	knightOff = [8]int{-33, -31, -18, -14, 14, 18, 31, 33}
	kingOff   = [8]int{-17, -16, -15, -1, 1, 15, 16, 17}
	bishopOff = [4]int{-17, -15, 15, 17}
	rookOff   = [4]int{-16, -1, 1, 16}
)

// attacked — атакуется ли квадрат sq цветом by.
func (b *Board) attacked(sq int, by Color) bool {
	pd := -16 // откуда «смотрит» пешка цвета by
	if by == Black {
		pd = 16
	}
	for _, d := range [2]int{pd - 1, pd + 1} {
		if t := sq + d; onBoard(t) && b.Sq[t] == piece(Pawn, by) {
			return true
		}
	}
	for _, d := range knightOff {
		if t := sq + d; onBoard(t) && b.Sq[t] == piece(Knight, by) {
			return true
		}
	}
	for _, d := range kingOff {
		if t := sq + d; onBoard(t) && b.Sq[t] == piece(King, by) {
			return true
		}
	}
	for _, d := range rookOff {
		for t := sq + d; onBoard(t); t += d {
			if p := b.Sq[t]; p != 0 {
				if p == piece(Rook, by) || p == piece(Queen, by) {
					return true
				}
				break
			}
		}
	}
	for _, d := range bishopOff {
		for t := sq + d; onBoard(t); t += d {
			if p := b.Sq[t]; p != 0 {
				if p == piece(Bishop, by) || p == piece(Queen, by) {
					return true
				}
				break
			}
		}
	}
	return false
}

// InCheck — шахов ли король цвета c.
func (b *Board) InCheck(c Color) bool { return b.attacked(int(b.king[c]), c^1) }

func castleMask(s uint8) uint8 {
	switch s {
	case 0:
		return WQueenSide
	case 7:
		return WKingSide
	case 112:
		return BQueenSide
	case 119:
		return BKingSide
	}
	return 0
}

func addPawnMove(ms *[]Move, from, to, promoRank int) {
	if rankOf(uint8(to)) == promoRank {
		for _, pr := range []Kind{Queen, Rook, Bishop, Knight} {
			*ms = append(*ms, Move{From: uint8(from), To: uint8(to), Promo: pr})
		}
		return
	}
	*ms = append(*ms, Move{From: uint8(from), To: uint8(to)})
}

// genMoves — псевдолегальные ходы стороны хода (без проверки шаха своему королю).
func (b *Board) genMoves() []Move {
	var ms []Move
	white := b.Turn == White
	dir, startRank, promoRank := 16, 1, 7
	if !white {
		dir, startRank, promoRank = -16, 6, 0
	}
	for s := 0; s < 120; s++ {
		if s&0x88 != 0 {
			continue
		}
		p := b.Sq[s]
		if p == 0 || colorOf(p) != b.Turn {
			continue
		}
		switch kindOf(p) {
		case Pawn:
			t := s + dir
			if onBoard(t) && b.Sq[t] == 0 {
				addPawnMove(&ms, s, t, promoRank)
				t2 := t + dir
				if rankOf(uint8(s)) == startRank && b.Sq[t2] == 0 {
					ms = append(ms, Move{From: uint8(s), To: uint8(t2), Flag: FlagDoublePush})
				}
			}
			for _, dc := range [2]int{dir - 1, dir + 1} {
				t := s + dc
				if !onBoard(t) {
					continue
				}
				q := b.Sq[t]
				if q != 0 && colorOf(q) != b.Turn {
					addPawnMove(&ms, s, t, promoRank)
				} else if int8(t) == b.EP {
					ms = append(ms, Move{From: uint8(s), To: uint8(t), Flag: FlagEnPassant})
				}
			}
		case Knight:
			for _, d := range knightOff {
				t := s + d
				if !onBoard(t) {
					continue
				}
				if q := b.Sq[t]; q == 0 || colorOf(q) != b.Turn {
					ms = append(ms, Move{From: uint8(s), To: uint8(t)})
				}
			}
		case King:
			for _, d := range kingOff {
				t := s + d
				if !onBoard(t) {
					continue
				}
				if q := b.Sq[t]; q == 0 || colorOf(q) != b.Turn {
					ms = append(ms, Move{From: uint8(s), To: uint8(t)})
				}
			}
			ms = b.addCastles(ms)
		default: // Bishop, Rook, Queen
			var offs []int
			switch kindOf(p) {
			case Bishop:
				offs = bishopOff[:]
			case Rook:
				offs = rookOff[:]
			default:
				offs = append(rookOff[:], bishopOff[:]...)
			}
			for _, d := range offs {
				for t := s + d; onBoard(t); t += d {
					q := b.Sq[t]
					if q == 0 {
						ms = append(ms, Move{From: uint8(s), To: uint8(t)})
						continue
					}
					if colorOf(q) != b.Turn {
						ms = append(ms, Move{From: uint8(s), To: uint8(t)})
					}
					break
				}
			}
		}
	}
	return ms
}

func (b *Board) addCastles(ms []Move) []Move {
	white := b.Turn == White
	kingSq, rookK, rookQ := 4, uint8(7), uint8(0)
	sideK, sideQ := WKingSide, WQueenSide
	if !white {
		kingSq, rookK, rookQ = 116, 119, 112
		sideK, sideQ = BKingSide, BQueenSide
	}
	foe := b.Turn ^ 1
	if b.Castle&sideK != 0 && b.Sq[kingSq+1] == 0 && b.Sq[kingSq+2] == 0 &&
		b.Sq[rookK] == piece(Rook, b.Turn) &&
		!b.attacked(kingSq, foe) && !b.attacked(kingSq+1, foe) && !b.attacked(kingSq+2, foe) {
		ms = append(ms, Move{From: uint8(kingSq), To: uint8(kingSq + 2), Flag: FlagCastle})
	}
	if b.Castle&sideQ != 0 && b.Sq[kingSq-1] == 0 && b.Sq[kingSq-2] == 0 && b.Sq[kingSq-3] == 0 &&
		b.Sq[rookQ] == piece(Rook, b.Turn) &&
		!b.attacked(kingSq, foe) && !b.attacked(kingSq-1, foe) && !b.attacked(kingSq-2, foe) {
		ms = append(ms, Move{From: uint8(kingSq), To: uint8(kingSq - 2), Flag: FlagCastle})
	}
	return ms
}

// Make — применить ход (ход обязан быть из LegalMoves).
func (b *Board) Make(m Move) {
	mover := b.Turn
	captured := b.Sq[m.To]
	if m.Flag == FlagEnPassant {
		// при взятии на проходе «битая» пешка стоит не на m.To
		capSq := int(m.To) - 16
		if mover == Black {
			capSq = int(m.To) + 16
		}
		captured = b.Sq[capSq]
	}
	b.hist = append(b.hist, histEntry{mv: m, captured: captured, castle: b.Castle, ep: b.EP, half: b.Half, king: b.king})
	p := b.Sq[m.From]
	k := kindOf(p)
	if m.Flag == FlagEnPassant {
		capSq := int(m.To) - 16
		if mover == Black {
			capSq = int(m.To) + 16
		}
		b.Sq[capSq] = 0
	}
	b.Sq[m.From] = 0
	if m.Promo != Empty {
		p = piece(m.Promo, mover)
	}
	b.Sq[m.To] = p
	if k == King {
		b.king[mover] = m.To
		if mover == White {
			b.Castle &^= WKingSide | WQueenSide
		} else {
			b.Castle &^= BKingSide | BQueenSide
		}
		if m.Flag == FlagCastle {
			switch m.To {
			case 6:
				b.Sq[5], b.Sq[7] = piece(Rook, White), 0
			case 2:
				b.Sq[3], b.Sq[0] = piece(Rook, White), 0
			case 118:
				b.Sq[117], b.Sq[119] = piece(Rook, Black), 0
			case 114:
				b.Sq[115], b.Sq[112] = piece(Rook, Black), 0
			}
		}
	}
	b.Castle &^= castleMask(m.From) | castleMask(m.To)
	if k == Pawn || captured != 0 || m.Flag == FlagEnPassant {
		b.Half = 0
	} else {
		b.Half++
	}
	b.EP = -1
	if m.Flag == FlagDoublePush {
		if mover == White {
			b.EP = int8(m.From + 16)
		} else {
			b.EP = int8(m.From - 16)
		}
	}
	if mover == Black {
		b.Full++
	}
	b.Turn = mover ^ 1
}

// Unmake — откатить последний Make (строгое LIFO).
func (b *Board) Unmake() {
	h := b.hist[len(b.hist)-1]
	b.hist = b.hist[:len(b.hist)-1]
	m := h.mv
	b.Turn ^= 1
	mover := b.Turn
	b.Castle, b.EP, b.Half, b.king = h.castle, h.ep, h.half, h.king
	p := b.Sq[m.To] // фигура, сходившая на m.To
	if m.Promo != Empty {
		p = piece(Pawn, mover)
	}
	b.Sq[m.From] = p
	if m.Flag == FlagEnPassant {
		capSq := int(m.To) - 16
		if mover == Black {
			capSq = int(m.To) + 16
		}
		b.Sq[capSq] = h.captured
		b.Sq[m.To] = 0
	} else {
		b.Sq[m.To] = h.captured
	}
	if m.Flag == FlagCastle {
		switch m.To {
		case 6:
			b.Sq[5], b.Sq[7] = 0, piece(Rook, mover)
		case 2:
			b.Sq[3], b.Sq[0] = 0, piece(Rook, mover)
		case 118:
			b.Sq[117], b.Sq[119] = 0, piece(Rook, mover)
		case 114:
			b.Sq[115], b.Sq[112] = 0, piece(Rook, mover)
		}
	}
	if mover == Black {
		b.Full--
	}
}

// LegalMoves — все легальные ходы стороны хода.
func (b *Board) LegalMoves() []Move {
	out := make([]Move, 0, 48)
	for _, m := range b.genMoves() {
		mover := b.Turn
		b.Make(m)
		if !b.InCheck(mover) {
			out = append(out, m)
		}
		b.Unmake()
	}
	return out
}

// Status — итог для стороны хода.
type Status uint8

// Итоги.
const (
	StatusOK Status = iota
	StatusCheckmate
	StatusStalemate
)

// Status — статус позиции (мат/пат для стороны хода).
func (b *Board) Status() Status {
	if len(b.LegalMoves()) > 0 {
		return StatusOK
	}
	if b.InCheck(b.Turn) {
		return StatusCheckmate
	}
	return StatusStalemate
}

// ParseMove — находит легальный ход по UCI-строке.
func (b *Board) ParseMove(uci string) (Move, error) {
	if len(uci) < 4 || len(uci) > 5 {
		return Move{}, fmt.Errorf("board: bad move %q", uci)
	}
	from, err := ParseSquare(uci[:2])
	if err != nil {
		return Move{}, err
	}
	to, err := ParseSquare(uci[2:4])
	if err != nil {
		return Move{}, err
	}
	var promo Kind
	if len(uci) == 5 {
		switch uci[4] {
		case 'q':
			promo = Queen
		case 'r':
			promo = Rook
		case 'b':
			promo = Bishop
		case 'n':
			promo = Knight
		default:
			return Move{}, fmt.Errorf("board: bad promotion %q", uci)
		}
	}
	for _, m := range b.LegalMoves() {
		if m.From == from && m.To == to && m.Promo == promo {
			return m, nil
		}
	}
	return Move{}, fmt.Errorf("board: no legal move %q", uci)
}

// ApplyUCIMoves — позиция из FEN со списком сыгранных UCI-ходов.
func ApplyUCIMoves(fen string, uciMoves []string) (*Board, error) {
	b, err := ParseFEN(fen)
	if err != nil {
		return nil, err
	}
	for _, u := range uciMoves {
		m, err := b.ParseMove(u)
		if err != nil {
			return nil, err
		}
		b.Make(m)
	}
	return b, nil
}

var kindVal = [7]float64{0, 1, 3, 3, 5, 9, 0}

// PieceValue — номинальная ценность фигуры (пешка = 1).
func PieceValue(k Kind) float64 { return kindVal[k] }

// Pos64 — индекс 8×8 (r*8+c) из поля 0x88.
func Pos64(sq uint8) int { return int(sq>>4)*8 + int(sq&15) }

// PieceAt — фигура на поле.
func (b *Board) PieceAt(sq uint8) (Kind, Color, bool) {
	p := b.Sq[sq]
	if p == 0 {
		return Empty, White, false
	}
	return kindOf(p), colorOf(p), true
}

// MaterialScore — материальный баланс (белые минус чёрные), в пешках.
func (b *Board) MaterialScore() float64 {
	var s float64
	for sq := 0; sq < 120; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		p := b.Sq[sq]
		if p == 0 {
			continue
		}
		if colorOf(p) == White {
			s += kindVal[kindOf(p)]
		} else {
			s -= kindVal[kindOf(p)]
		}
	}
	return s
}

// Perft — подсчёт узлов дерева ходов на глубину depth (эталон корректности).
func Perft(b *Board, depth int) uint64 {
	if depth == 0 {
		return 1
	}
	var n uint64
	for _, m := range b.LegalMoves() {
		b.Make(m)
		n += Perft(b, depth-1)
		b.Unmake()
	}
	return n
}
