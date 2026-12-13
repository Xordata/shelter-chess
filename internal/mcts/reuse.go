// Переиспользование дерева между ходами (root tree reuse, приём
// Коциембы–Саймона; так же делают Lc0/AlphaZero): после нашего хода и
// ответа соперника новый корень — готовое поддерево на две полу-пли ниже,
// добор симов идёт от прогретого состояния, а не с нуля.
//
// Корректность: valueSum в узлах хранится от перспективы стороны хода
// ЭТОГО узла, поэтому сдвиг корня не требует пересчёта значений.
// Анти-повторный штраф (rootWeights) и тактический фильтр применяются к
// новому корню заново на каждом поиске — как в холодном.
package mcts

import (
	"math/rand"

	"github.com/Xordata/shelter-chess/internal/board"
)

// TreeState — прогретое дерево после поиска: корень, его позиция и ход,
// который мы им сыграли. Передаётся в следующий поиск как prev.
type TreeState struct {
	rootFEN string
	root    *node
	played  board.Move
}

// descend — узел subtree для новой позиции b: root --played--> c1 --c2--> == b.
// nil, если позиция не совпала (первое слово, правка партии в GUI, новая
// партия, табличная позиция) — вызывающий обязан старовать холодный поиск.
func (t *TreeState) descend(b *board.Board) *node {
	if t == nil || t.root == nil || len(t.root.children) == 0 {
		return nil
	}
	rb, err := board.ParseFEN(t.rootFEN)
	if err != nil || rb.Turn != b.Turn {
		return nil
	}
	var c1 *node
	for _, c := range t.root.children {
		if c.move == t.played && c.visits > 0 {
			c1 = c
			break
		}
	}
	// c1 с visits>0 раскрыт (посетивший лист раскрывается при первом визите),
	// кроме терминалов — у тех children пусты и reuse не нужен (партия кончилась).
	if c1 == nil || len(c1.children) == 0 {
		return nil
	}
	target := board.PositionKey(b.FEN())
	pb := rb.Clone()
	pb.Make(t.played)
	for _, c2 := range c1.children {
		pb.Make(c2.move)
		key := board.PositionKey(pb.FEN())
		pb.Unmake()
		if key == target {
			return c2
		}
	}
	return nil
}

// RunFullReuse — RunFull + наследование дерева. Если prev прогревает
// позицию b, sims добираются к уже существующему поддереву. Возвращает
// состояние для следующего хода (nil — reuse невозможен/не нужен).
func (s *Search) RunFullReuse(b *board.Board, sims int, temp float64, rng *rand.Rand, prev *TreeState) (board.Move, []float64, float64, *TreeState, error) {
	return s.run(b, sims, temp, rng, prev)
}

// RunMore — добор sims к дереву ТОЙ ЖЕ позиции (адаптивный бюджет под
// матовой угрозой): дерево тёплое, выбор пересобирается с удвоенным бюджетом.
func (s *Search) RunMore(b *board.Board, st *TreeState, sims int, temp float64, rng *rand.Rand) (board.Move, float64, *TreeState, error) {
	if st == nil || st.root == nil {
		return board.Move{}, 0, nil, ErrNoMoves
	}
	root := st.root
	if s.Threads > 1 {
		s.runWorkers(b, root, sims, s.MaxMs)
	} else {
		for i := 0; i < sims; i++ {
			v := s.search(b, root)
			root.visits++
			root.valueSum += v
		}
	}
	if len(root.children) == 0 {
		return board.Move{}, 0, nil, ErrNoMoves
	}
	w := s.rootWeights(b, root)
	if s.Tactics {
		w = s.tacticalFilter(b, root, w)
	}
	mv := pick(root, temp, rng, w)
	return mv, root.valueSum / float64(root.visits), &TreeState{rootFEN: b.FEN(), root: root, played: mv}, nil
}
