package mcts

// Решатель форсированного мата в корне: точный поиск «мат за N наших ходов»
// (булева альфа-бета) + фильтр «не ходить под мат в 1».
// Кандидаты наших ходов: все при N=1; иначе шах или взятие (практические
// маты почти всегда — форсированная последовательность).

import (
	"sort"

	"github.com/Xordata/shelter-chess/internal/board"
)

// MateIn1 — первый ход, дающий мат, и найден ли он.
func MateIn1(b *board.Board) (board.Move, bool) {
	for _, m := range b.LegalMoves() {
		b.Make(m)
		mate := b.Status() == board.StatusCheckmate
		b.Unmake()
		if mate {
			return m, true
		}
	}
	return board.Move{}, false
}

// AllowsMateIn1 — даёт ли ход m мат в 1 ответным ходом соперника.
func AllowsMateIn1(b *board.Board, m board.Move) bool {
	b.Make(m)
	_, found := MateIn1(b)
	b.Unmake()
	return found
}

// AllowsMateIn2 — даёт ли ход m форсированный мат в 2 ответом соперника
// (любой первый ход защитника, включая «тихие» угрозы).
func AllowsMateIn2(b *board.Board, m board.Move) bool {
	b.Make(m)
	_, found := MateIn2Quiet(b)
	b.Unmake()
	return found
}

// mateCandidates — все ходы (all=true) либо только шахи/взятия.
func mateCandidates(b *board.Board, all bool) []board.Move {
	ms := b.LegalMoves()
	if all {
		return ms
	}
	opp := b.Turn ^ 1
	out := make([]board.Move, 0, len(ms))
	for _, m := range ms {
		b.Make(m)
		chk := b.InCheck(opp)
		b.Unmake()
		kind, _, occ := b.PieceAt(m.To)
		if chk || (occ && kind != board.Empty) || m.Flag == board.FlagEnPassant {
			out = append(out, m)
		}
	}
	return out
}

// MateIn — форсированный мат за moves наших ходов (1..3): при moves>=2
// первые ходы только шахи/взятия, и найден ли он.
func MateIn(b *board.Board, moves int) (board.Move, bool) {
	return mateIn(b, moves, false)
}

// MateIn2Quiet — мат в 2 хода с ЛЮБЫМ первым ходом (ловит и «тихие»
// угрозы: первый ход не шах/взятие, но любой ответ ведёт к мату в 1).
// Полное переборное дерево ~35^3 ходов-деланий — доли миллисекунды.
func MateIn2Quiet(b *board.Board) (board.Move, bool) {
	return mateIn(b, 2, true)
}

func mateIn(b *board.Board, moves int, quiet bool) (board.Move, bool) {
	if moves <= 0 {
		return board.Move{}, false
	}
	for _, m := range mateCandidates(b, quiet || moves == 1) {
		b.Make(m)
		var ok bool
		switch b.Status() {
		case board.StatusCheckmate:
			ok = true
		case board.StatusOK:
			ok = refutesAll(b, moves-1, quiet)
		}
		b.Unmake()
		if ok {
			return m, true
		}
	}
	return board.Move{}, false
}

// refutesAll — все ответы соперника ведут к our mateIn(moves). Вечные шахи
// защитника здесь покрыты: каждый его ход (включая шаховые) обязан быть
// опровергнут матом в остаток глубины, иначе линия не считается матом.
func refutesAll(b *board.Board, moves int, quiet bool) bool {
	ms := b.LegalMoves()
	if len(ms) == 0 {
		return false
	}
	for _, r := range ms {
		b.Make(r)
		_, found := mateIn(b, moves, quiet)
		b.Unmake()
		if !found {
			return false
		}
	}
	return true
}

// ApplyMateSolver — пост-обработка выбора MCTS решателем мата в корне:
//  1. точный форсированный мат за ≤maxMoves наших ходов приоритетнее:
//     мат в 1 (все ходы) → мат в 2 с любым первым ходом (тихие угрозы)
//     → мат в 3 форсированный (шахи/взятия);
//  2. иначе если выбранный ход пропускает соперника заматовать в 1 или в 2,
//     берём лучшую по визитам безопасную альтернативу из children.
//
// Возвращает (итоговый ход, MateN). st может быть nil (табличный ход).
func ApplyMateSolver(b *board.Board, mv board.Move, st *TreeState, maxMoves int) (board.Move, int) {
	if mvM, ok := MateIn1(b); ok {
		return mvM, 1
	}
	if maxMoves >= 2 {
		if mvM, ok := MateIn2Quiet(b); ok {
			return mvM, 2
		}
	}
	if maxMoves >= 3 {
		if mvM, ok := MateIn(b, 3); ok {
			return mvM, 3
		}
	}
	// Защита: не пускать ход, после которого соперник форсированно матует
	// в 1 или в 2 (включая «тихие» матовые сети). Перебор альтернатив в
	// порядке убывания визитов: сначала совсем безопасная, откат — «не мат в 1».
	if AllowsMateIn1(b, mv) || AllowsMateIn2(b, mv) {
		if st != nil {
			kids := make([]*node, 0, len(st.root.children))
			for _, c := range st.root.children {
				if c.move != mv {
					kids = append(kids, c)
				}
			}
			sort.Slice(kids, func(i, j int) bool { return kids[i].visits > kids[j].visits })
			var fallback *node
			for _, c := range kids {
				if AllowsMateIn1(b, c.move) {
					continue
				}
				if !AllowsMateIn2(b, c.move) {
					return c.move, 0
				}
				if fallback == nil {
					fallback = c
				}
			}
			if fallback != nil {
				return fallback.move, 0
			}
		}
	}
	return mv, 0
}
