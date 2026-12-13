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

// OppHasCheckAfter — после хода m у соперника есть ход, объявляющий шах.
// Дешёвый гейт для дорогой M3-защиты: форсированный мат (наши кандидаты —
// шахи/взятия) без шаховых ответов у матующего возможен, но редок.
func OppHasCheckAfter(b *board.Board, m board.Move) bool {
	b.Make(m)
	mover := b.Turn ^ 1
	found := false
	for _, r := range b.LegalMoves() {
		b.Make(r)
		if b.InCheck(mover) {
			found = true
		}
		b.Unmake()
		if found {
			break
		}
	}
	b.Unmake()
	return found
}

// AllowsMateIn3 — после хода m соперник форсированно матует за ≤3 своих
// хода (шахи/взятия первыми). Дорого (~миллионы ходо-деланий) — звать
// только под гейтом OppHasCheckAfter.
func AllowsMateIn3(b *board.Board, m board.Move) bool {
	b.Make(m)
	_, found := mateIn(b, 3, false)
	b.Unmake()
	return found
}

// MateThreat — компактный вопрос: грозит ли ход m форсированным матом
// в 1/2 (дёшево) или, под гейтом шаховых ответов, в 3 (дорого).
// Возвращает (есть угроза, сработал ли M3-слой).
func MateThreat(b *board.Board, m board.Move, deep bool) (bool, bool) {
	if AllowsMateIn1(b, m) || AllowsMateIn2(b, m) {
		return true, false
	}
	if deep && OppHasCheckAfter(b, m) {
		if AllowsMateIn3(b, m) {
			return true, true
		}
	}
	return false, false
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
	// в 1/2/3 (M3 — под гейтом шаховых ответов). Альтернативы проверяются
	// на ПОЛНУю глубину (иначе «улучшение» M1-зевака может оказаться ходом
	// под форсированный M3 — дыра, найденная на живой позиции 19.Rxh6):
	// первый полностью безопасный по визитам; нет — первый без M1/M2;
	// нет — первый без M1.
	threat, _ := MateThreat(b, mv, maxMoves >= 3)
	if threat && st != nil {
		kids := make([]*node, 0, len(st.root.children))
		for _, c := range st.root.children {
			if c.move != mv {
				kids = append(kids, c)
			}
		}
		sort.Slice(kids, func(i, j int) bool { return kids[i].visits > kids[j].visits })
		deep := maxMoves >= 3
		var m1safe, m2safe *node
		for _, c := range kids {
			if AllowsMateIn1(b, c.move) {
				continue
			}
			if m1safe == nil {
				m1safe = c
			}
			if AllowsMateIn2(b, c.move) {
				continue
			}
			if m2safe == nil {
				m2safe = c
			}
			if !deep || !OppHasCheckAfter(b, c.move) || !AllowsMateIn3(b, c.move) {
				return c.move, 0
			}
		}
		if m2safe != nil {
			return m2safe.move, 0
		}
		if m1safe != nil {
			return m1safe.move, 0
		}
	}
	return mv, 0
}
