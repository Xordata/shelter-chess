package bitbase

import (
	"embed"

	"github.com/Xordata/shelter-chess/internal/board"
)

//go:embed data/kqk.bin data/krk.bin
var tableFS embed.FS

var (
	builtin   []*Table
	builtinOK bool
)

// Builtin — вкомпилированные проверенные таблицы KQK/KRK (bbsolve: 0 расхождений).
func Builtin() []*Table {
	if !builtinOK {
		for _, name := range []string{"data/kqk.bin", "data/krk.bin"} {
			data, err := tableFS.ReadFile(name)
			if err != nil {
				panic("bitbase: embed " + name + ": " + err.Error())
			}
			t, err := Load(data)
			if err != nil {
				panic("bitbase: " + err.Error())
			}
			builtin = append(builtin, t)
		}
		builtinOK = true
	}
	return builtin
}

// BestMove — табличный ход: при SideWins — кратчайший путь к мату, при
// SideLoses — максимальное сопротивление (ничья, если возможна).
// ok=false, если позиция вне таблицы или ничейна.
func BestMove(tables []*Table, b *board.Board) (board.Move, bool) {
	outcome, _ := Query(tables, b)
	if outcome != SideWins && outcome != SideLoses {
		return board.Move{}, false
	}
	var best board.Move
	bestD, found := 0, false
	for _, m := range b.LegalMoves() {
		b.Make(m)
		co, cd := Query(tables, b)
		b.Unmake()
		switch outcome {
		case SideWins:
			// ребёнок: соперник ходит и проигрывает; меньше DTM — быстрее мат
			if co != SideLoses {
				continue
			}
			if !found || cd < bestD {
				best, bestD, found = m, cd, true
			}
		case SideLoses:
			// защита: лучше всего ничья; иначе — максимум DTM до нашего мата
			if co == Draw || co == SideLoses {
				return m, true
			}
			if co == SideWins && (!found || cd > bestD) {
				best, bestD, found = m, cd, true
			}
		}
	}
	return best, found
}
