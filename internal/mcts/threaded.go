// Root-параллельный PUCT: общее дерево, N воркеров.
//
// Дисциплина блокировок: ОДИН мьютекс защищает все мутации дерева. Под залом
// выполняются только дешёвые фазы — спуск-выбор (claim листа / PUCT-спуск) и
// бэклоп; дорогой net forward (~9 мс) идёт БЕЗ зала на приватной копии доски.
// Коллизия воркеров на одном листе исключена флагом inflight (virtual loss).
//
// Семантика visits/valueSum идентична последовательному search(): valueSum
// хранится от перспективы самого узла, root инкрементируется раз на симуляцию.
// Threads<=1 в RunFull выбирает старый последовательный путь (детерминизм
// гейтов и тестов не меняется).
package mcts

import (
	"math"
	"runtime"
	"sync"
	"time"

	"github.com/Xordata/shelter-chess/internal/board"
)

// buildThreaded строит дерево воркерами: sims симуляций суммарно;
// ms>0 — мягкий бюджет времени (каждый воркер проверят дедлайн между
// симуляциями; минимум одна симуляция на воркер выполняется всегда).
func (s *Search) buildThreaded(b *board.Board, sims, ms int) *node {
	root := &node{}
	policy, _ := s.Eval.Evaluate(b)
	ms0 := b.LegalMoves()
	root.children = make([]*node, len(ms0))
	for i, m := range ms0 {
		p := 0.0
		if i < len(policy) {
			p = policy[i]
		}
		root.children[i] = &node{move: m, prior: p}
	}
	if sims < 1 || len(root.children) == 0 {
		return root
	}
	s.runWorkers(b, root, sims, ms)
	return root
}

// runWorkers — пул воркеров поверх готового корня (холодного или прогретого).
func (s *Search) runWorkers(b *board.Board, root *node, sims, ms int) {
	w := s.Threads
	if w < 1 {
		w = 1
	}
	if w > sims {
		w = sims
	}
	var mu sync.Mutex
	var deadline time.Time
	if ms > 0 {
		deadline = time.Now().Add(time.Duration(ms) * time.Millisecond)
	}
	var wg sync.WaitGroup
	for t := 0; t < w; t++ {
		n := sims / w
		if t < sims%w {
			n++
		}
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for i := 0; i < n; i++ {
				if ms > 0 && i > 0 && time.Now().After(deadline) {
					return
				}
				if !s.oneSim(b, root, &mu) {
					return
				}
			}
		}(n)
	}
	wg.Wait()
}

// oneSim — одна многопоточная симуляция. Возвращает false, если за разумное
// число попыток не удалось заявить лист (все потомки в полёте) — симуляция
// просто теряется, дерево остаётся консистентным.
func (s *Search) oneSim(b0 *board.Board, root *node, mu *sync.Mutex) bool {
	for tries := 0; tries < 64; tries++ {
		mu.Lock()
		b := b0.Clone()
		var path []*node
		cur := root
		var leaf *node
		claimed := false
		stuck := false
		for {
			// заявляем первого неразкрытого незанятого ребёнка
			for _, c := range cur.children {
				if c.visits == 0 && c.inflight == 0 {
					c.inflight++
					path = append(path, c)
					b.Make(c.move)
					leaf = c
					claimed = true
					break
				}
			}
			if claimed {
				break
			}
			// PUCT-спуск среди раскрытых
			bestU := math.Inf(-1)
			var bi *node
			sqrtN := math.Sqrt(float64(cur.visits))
			for _, c := range cur.children {
				if c.visits == 0 {
					continue // в полёте у другого воркера
				}
				q := -c.valueSum / float64(c.visits)
				u := q + s.C*c.prior*sqrtN/float64(1+c.visits)
				if u > bestU {
					bestU, bi = u, c
				}
			}
			if bi == nil {
				stuck = true
				break
			}
			path = append(path, bi)
			b.Make(bi.move)
			cur = bi
			if bi.terminal {
				break
			}
		}
		if stuck {
			mu.Unlock()
			runtime.Gosched()
			continue
		}
		// терминал (мат/пат) — бэклоп сразу, без оценки
		if cur.terminal {
			v := cur.termVal
			backprop(path, root, v)
			mu.Unlock()
			return true
		}
		if st := b.Status(); st != board.StatusOK {
			leaf.terminal = true
			if st == board.StatusCheckmate {
				leaf.termVal = -1
			} else {
				leaf.termVal = 0
			}
			leaf.inflight--
			backprop(path, root, leaf.termVal)
			mu.Unlock()
			return true
		}
		mu.Unlock()

		// дорогая фаза — без зала
		policy, value := s.Eval.Evaluate(b)
		legal := b.LegalMoves()

		mu.Lock()
		leaf.children = make([]*node, len(legal))
		for i, m := range legal {
			p := 0.0
			if i < len(policy) {
				p = policy[i]
			}
			leaf.children[i] = &node{move: m, prior: p}
		}
		leaf.inflight--
		backprop(path, root, value)
		mu.Unlock()
		return true
	}
	return false
}

// backprop — вызывается под залом. v — оценка со стороны хода ЛИСТА
// (path[len-1]); каждый уровень вверх меняет знак, как в последовательной версии.
func backprop(path []*node, root *node, v float64) {
	for i := len(path) - 1; i >= 0; i-- {
		path[i].visits++
		path[i].valueSum += v
		v = -v
	}
	root.visits++
	root.valueSum += v
}
