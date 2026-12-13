// Package mcts — PUCT-поиск (AlphaZero-style) поверх internal/board.
//
// Ядро однопоточное (корректность раньше скорости); root-параллелизм
// добавляется без смены контракта Evaluator.
package mcts

import (
	"errors"
	"math"
	"math/rand"
	"time"

	"github.com/Xordata/shelter-chess/internal/bitbase"
	"github.com/Xordata/shelter-chess/internal/board"
	"github.com/Xordata/shelter-chess/internal/engine"
	"github.com/Xordata/shelter-chess/internal/tactics"
)

// ErrNoMoves — в позиции нет ходов (мат/пат), искать нечего.
var ErrNoMoves = errors.New("mcts: no legal moves")

// Evaluator — сеть (позже) или эвристика: policy по легальным ходам
// (сумма ~1, порядок = board.LegalMoves) и value в [-1,1] со стороны ходящего.
type Evaluator interface {
	Evaluate(b *board.Board) (policy []float64, value float64)
}

type node struct {
	move     board.Move
	prior    float64
	visits   int
	valueSum float64 // сумма value со стороны хода ЭТОГО узла
	children []*node
	terminal bool
	termVal  float64
	inflight int // многопоточный virtual loss (только под залом)
}

// Search — параметры PUCT-поиска.
type Search struct {
	Eval    Evaluator
	C       float64          // константа исследования (обычно 1.0–1.6)
	Tables  []*bitbase.Table // если непусто — табличные позиции играются точно
	Repeats map[string]int   // позиции партии; воссоздание штрафуются (0 = выкл.)
	Tactics bool             // корневой фильтр зевков (для игры с человеком)
	Threads int              // >1 — root-параллельный поиск (threaded.go)
	MaxMs   int              // мягкий бюджет времени (мс) в многопоточном режиме; 0 = без лимита
}

// tacticalFilter — две поправки к весам детей root'а:
//  1. штраф ×0.01 ходам, после которых наша фигура ≥3 висит БЕЗ компенсации
//     взятия (ход сам что-то съел не дешевле);
//  2. если у соперника висит фигура ≥3 — выбор ограничивается взятиями
//     висящих фигур (сохраняя относительные веса между ними).
func (s *Search) tacticalFilter(b *board.Board, root *node, w []float64) []float64 {
	me := b.Turn
	opp := board.Color(1 - me)
	for i, c := range root.children {
		capVal := 0
		if p := b.Sq[c.move.To]; p != 0 {
			capVal = tactics.Value(board.Kind(p & 7))
		}
		b.Make(c.move)
		h := tactics.Hanging(b, me, 3)
		b.Unmake()
		loss := 0
		for _, v := range h {
			loss += v
		}
		if loss > capVal {
			w[i] *= 0.01
		}
	}
	if hang := tactics.Hanging(b, opp, 3); len(hang) > 0 {
		any := false
		for _, c := range root.children {
			if _, ok := hang[c.move.To]; ok {
				any = true
				break
			}
		}
		if any {
			for i, c := range root.children {
				if _, ok := hang[c.move.To]; !ok {
					w[i] = 0
				}
			}
		}
	}
	return w
}

// tableMove — табличный ход и его policy-разметка (one-hot по LegalMoves)
// плюс value в шкале обучающих меток. ok=false — позиция вне таблиц.
func (s *Search) tableMove(b *board.Board) (board.Move, []float64, float64, bool) {
	outcome, dtm := bitbase.Query(s.Tables, b)
	if outcome != bitbase.SideWins && outcome != bitbase.SideLoses {
		return board.Move{}, nil, 0, false
	}
	mv, ok := bitbase.BestMove(s.Tables, b)
	if !ok {
		return board.Move{}, nil, 0, false
	}
	legal := b.LegalMoves()
	pol := make([]float64, len(legal))
	for i, m := range legal {
		if m == mv {
			pol[i] = 1
		}
	}
	v, _ := bitbase.Value(outcome, dtm)
	return mv, pol, v, true
}

// search возвращает оценку со стороны стороны хода в позиции b.
// Визиты в узел инкрементирует РОДИТЕЛЬ (первый визит = раскрытие узла).
func (s *Search) search(b *board.Board, n *node) float64 {
	if n.terminal {
		return n.termVal
	}
	if n.visits == 0 {
		st := b.Status()
		if st != board.StatusOK {
			n.terminal = true
			if st == board.StatusCheckmate {
				n.termVal = -1
			} else {
				n.termVal = 0
			}
			return n.termVal
		}
		policy, value := s.Eval.Evaluate(b)
		ms := b.LegalMoves()
		n.children = make([]*node, len(ms))
		for i, m := range ms {
			p := 0.0
			if i < len(policy) {
				p = policy[i]
			}
			n.children[i] = &node{move: m, prior: p}
		}
		return value
	}
	// PUCT-выбор ребёнка
	bestU := math.Inf(-1)
	bi := -1
	sqrtN := math.Sqrt(float64(n.visits))
	for i, c := range n.children {
		var u float64
		if c.visits == 0 {
			u = math.Inf(1) // невозвращённые дети исследуются первыми
		} else {
			q := -c.valueSum / float64(c.visits) // из перспективы n
			u = q + s.C*c.prior*sqrtN/float64(1+c.visits)
		}
		if u > bestU {
			bestU = u
			bi = i
		}
	}
	c := n.children[bi]
	b.Make(c.move)
	v := s.search(b, c)
	b.Unmake()
	c.visits++
	c.valueSum += v
	return -v
}

// Run — sims симуляций, выбор хода по температуре temp (0 = argmax по визитам).
func (s *Search) Run(b *board.Board, sims int, temp float64, rng *rand.Rand) (board.Move, error) {
	mv, _, _, err := s.RunFull(b, sims, temp, rng)
	return mv, err
}

// RunFull — Run + корневые статистики для самоигры: распределение визитов
// (policy-цель, порядок = LegalMoves) и root value со стороны ходящего.
func (s *Search) RunFull(b *board.Board, sims int, temp float64, rng *rand.Rand) (board.Move, []float64, float64, error) {
	mv, pol, v, _, err := s.run(b, sims, temp, rng, nil)
	return mv, pol, v, err
}

// run — ядро поиска. prev != nil и удавшийся descend => sims добираются
// к прогретому поддереву; иначе холодный старт. Возвращает TreeState для
// следующего хода (nil для табличных позиций и ошибок).
func (s *Search) run(b *board.Board, sims int, temp float64, rng *rand.Rand, prev *TreeState) (board.Move, []float64, float64, *TreeState, error) {
	if len(s.Tables) > 0 {
		if mv, pol, v, ok := s.tableMove(b); ok {
			return mv, pol, v, nil, nil
		}
	}
	root := prev.descend(b)
	if root == nil {
		if s.Threads > 1 {
			root = s.buildThreaded(b, sims, s.MaxMs)
		} else {
			root = &node{}
			for i := 0; i < sims; i++ {
				v := s.search(b, root)
				root.visits++
				root.valueSum += v
			}
		}
	} else if sims > 0 {
		if s.Threads > 1 {
			s.runWorkers(b, root, sims, s.MaxMs)
		} else {
			for i := 0; i < sims; i++ {
				v := s.search(b, root)
				root.visits++
				root.valueSum += v
			}
		}
	}
	if len(root.children) == 0 {
		return board.Move{}, nil, 0, nil, ErrNoMoves
	}
	pol := make([]float64, len(root.children))
	for i, c := range root.children {
		pol[i] = float64(c.visits) / float64(root.visits)
	}
	w := s.rootWeights(b, root)
	if s.Tactics {
		w = s.tacticalFilter(b, root, w)
	}
	mv := pick(root, temp, rng, w)
	return mv, pol, root.valueSum / float64(root.visits), &TreeState{rootFEN: b.FEN(), root: root, played: mv}, nil
}

// rootWeights — эффективные веса детей root'а: visits с анти-повторным
// штрафом ×0.2^k за каждое воссоздание уже виденной в партии позиции.
func (s *Search) rootWeights(b *board.Board, root *node) []float64 {
	w := make([]float64, len(root.children))
	for i, c := range root.children {
		v := float64(c.visits)
		if len(s.Repeats) > 0 {
			b.Make(c.move)
			key := board.PositionKey(b.FEN())
			b.Unmake()
			if r := s.Repeats[key]; r > 0 {
				v *= math.Pow(0.2, float64(r))
			}
		}
		w[i] = v
	}
	return w
}

// pick — выбор по распределению weights^(1/T) (weights = visits с анти-повторным штрафом).
func pick(root *node, temp float64, rng *rand.Rand, weights []float64) board.Move {
	if temp <= 1e-6 {
		best, bi := weights[0], 0
		for i, v := range weights[1:] {
			if v > best {
				best, bi = v, i+1
			}
		}
		return root.children[bi].move
	}
	var sum float64
	w := make([]float64, len(weights))
	for i, v := range weights {
		w[i] = math.Pow(v, 1.0/temp)
		sum += w[i]
	}
	r := rng.Float64() * sum
	for i := range w {
		r -= w[i]
		if r <= 0 {
			return root.children[i].move
		}
	}
	return root.children[len(w)-1].move
}

// LevelParams — лесенка сложности (см. docs/architecture.md).
func LevelParams(level int) (sims int, temp float64) {
	switch {
	case level <= 1:
		return 8, 2.0
	case level == 2:
		return 32, 1.0
	case level == 3:
		return 100, 0.5
	case level == 4:
		return 250, 0.25
	default:
		return 500, 0.0
	}
}

// Engine — реализация engine.Engine поверх PUCT-поиска.
// Переиспользование дерева между Move() включается opts.Reuse;
// кэш живёт в самом движке (указатель-получатель).
type Engine struct {
	Eval  Evaluator
	cache *TreeState
}

// Move — поиск хода: Simulations>0 перебивает уровень; температура — от уровня.
func (e *Engine) Move(fen string, opts engine.Options) (string, error) {
	mv, _, err := e.MoveWithStat(fen, opts)
	return mv, err
}

// MoveWithStat — тот же Move, но со сводкой поиска (для UCI-строк info).
func (e *Engine) MoveWithStat(fen string, opts engine.Options) (string, engine.Stat, error) {
	b, err := board.ParseFEN(fen)
	if err != nil {
		return "", engine.Stat{}, err
	}
	sims, temp := LevelParams(opts.Level)
	if opts.Simulations > 0 {
		sims = opts.Simulations
	}
	var prev *TreeState
	if opts.Reuse {
		prev = e.cache
	}
	s := &Search{Eval: e.Eval, C: 1.25, Tables: bitbase.Builtin(), Repeats: opts.Repeats, Tactics: opts.Tactics, Threads: opts.Threads}
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	mv, _, val, st, err := s.run(b, sims, temp, rng, prev)
	if err != nil {
		e.cache = nil
		return "", engine.Stat{}, err
	}
	e.cache = st
	if st == nil { // попадание в табличную базу: дерева нет, ход уже оптимален
		return mv.UCI(), engine.Stat{Value: val}, nil
	}
	// Адаптивный бюджет: если выбор MCTS ведёт в матовую сеть (M1/M2) или
	// у соперника есть шаховый ответ — удваиваем sims (добор к тёплому
	// дереву) и пересобираем выбор. В тихих позициях не платим ничего.
	if !opts.NoBoost {
		threat, _ := MateThreat(b, mv, false)
		if threat || OppHasCheckAfter(b, mv) {
			if mv2, val2, st2, err2 := s.RunMore(b, st, sims, temp, rng); err2 == nil {
				mv, val, st = mv2, val2, st2
				e.cache = st2
			}
		}
	}
	stat := engine.Stat{Value: val, Nodes: st.root.visits}
	for _, c := range st.root.children {
		if c.move == mv && c.terminal && c.termVal < 0 {
			stat.MateN = 1
		}
	}
	// Решатель мата в корне (лечение матовой слепоты v2): точный форсированный
	// мат за ≤3 наших хода приоритетнее выбора MCTS; зевки «под мат в 1»
	// заменяются лучшей безопасной альтернативой по визитам.
	if stat.MateN == 0 && !opts.NoSolver {
		var mn int
		mv, mn = ApplyMateSolver(b, mv, st, 3)
		stat.MateN = mn
	}
	return mv.UCI(), stat, nil
}

// Material — эвристика-заглушка до появления сети: policy с приоритетом
// взятий/шахов + материальный счёт. Годится для проверки механики поиска.
type Material struct{}

// Evaluate — контракт Evaluator.
func (Material) Evaluate(b *board.Board) ([]float64, float64) {
	ms := b.LegalMoves()
	pol := make([]float64, len(ms))
	var sum float64
	mover := b.Turn
	for i, m := range ms {
		w := 1.0
		if k, _, ok := b.PieceAt(m.To); ok && k != board.Empty {
			w += board.PieceValue(k)
		}
		if m.Promo != board.Empty {
			w += board.PieceValue(m.Promo)
		}
		b.Make(m)
		if b.InCheck(mover ^ 1) {
			w += 2
		}
		b.Unmake()
		pol[i] = w
		sum += w
	}
	if sum > 0 {
		for i := range pol {
			pol[i] /= sum
		}
	}
	return pol, math.Tanh(b.MaterialScore() / 3)
}
