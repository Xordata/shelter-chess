package mcts

import (
	"math/rand"
	"testing"

	"github.com/Xordata/shelter-chess/internal/board"
	"github.com/Xordata/shelter-chess/internal/engine"
)

// childBy — ребёнок узла, сделавший ход m (nil, если нет).
func childBy(n *node, m board.Move) *node {
	for _, c := range n.children {
		if c.move == m {
			return c
		}
	}
	return nil
}

// TestReuseDescendShift — прогретое дерево: поиск на две полу-пли ниже
// (наш ход + ответ соперника) с sims=0 обязан вернуть распределение
// визитов унаследованного поддерева, а не ErrNoMoves.
func TestReuseDescendShift(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	s := &Search{Eval: Material{}, C: 1.25}
	b, _ := board.ParseFEN(board.StartFEN)
	mv, _, _, st, err := s.run(b, 150, 0.0, rng, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st == nil || st.root == nil {
		t.Fatal("нет TreeState после холодного поиска")
	}
	b.Make(mv)
	// берём ответ, который точно посещался в дереве (visits>0)
	c1 := childBy(st.root, mv)
	if c1 == nil {
		t.Fatal("сыгранный ход не в дереве")
	}
	var reply board.Move
	for _, c := range c1.children {
		if c.visits > 0 {
			reply = c.move
			break
		}
	}
	if reply == (board.Move{}) {
		t.Skip("в дереве нет посещённых ответов")
	}
	b.Make(reply)

	mv2, pol2, _, st2, err := s.run(b, 0, 0.0, rng, st)
	if err != nil {
		t.Fatalf("reuse с sims=0 должен был найти поддерево: %v", err)
	}
	c2 := childBy(c1, reply)
	if c2 == nil || len(c2.children) == 0 {
		t.Fatal("поддерево не найдено")
	}
	// pol2 == распределение визитов детей c2; mv2 == argmax по ним
	best, bestV := -1, -1
	for i, c := range c2.children {
		want := float64(c.visits) / float64(c2.visits)
		if pol2[i] != want {
			t.Fatalf("pol[%d]: %v != %v", i, pol2[i], want)
		}
		if c.visits > bestV {
			best, bestV = i, c.visits
		}
	}
	if mv2 != c2.children[best].move {
		t.Fatalf("mv2=%v, ожидали argmax поддерева %v", mv2.UCI(), c2.children[best].move.UCI())
	}
	if st2 == nil || st2.rootFEN != b.FEN() {
		t.Fatal("TreeState не обновлён на новую позицию")
	}
}

// TestReuseMismatch — чужая позиция (не ребёнок прогретого корня) =>
// холодный старт без ошибки.
func TestReuseMismatch(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	s := &Search{Eval: Material{}, C: 1.25}
	b, _ := board.ParseFEN(board.StartFEN)
	_, _, _, st, _ := s.run(b, 50, 0.0, rng, nil)
	// уйдём далеко: 4 произвольных легальных хода
	b2, _ := board.ParseFEN(board.StartFEN)
	for i := 0; i < 4; i++ {
		ms := b2.LegalMoves()
		b2.Make(ms[i*3%len(ms)])
	}
	mv, _, _, st2, err := s.run(b2, 50, 0.0, rng, st)
	if err != nil {
		t.Fatal(err)
	}
	if mv == (board.Move{}) {
		t.Fatal("пустой ход")
	}
	if st2.rootFEN != b2.FEN() {
		t.Fatal("холодный старт не зафиксировал новую позицию")
	}
}

// TestRunFullUnchanged — рефакторинг RunFull не менял поведение:
// тот же сид, тот же ход и то же распределение.
func TestRunFullUnchanged(t *testing.T) {
	b, _ := board.ParseFEN("r1bqkbnr/pppp1ppp/2n5/4p3/2B1P3/5N2/PPPP1PPP/RNBQK2R w KQkq - 4 4")
	s1 := &Search{Eval: Material{}, C: 1.25}
	mv1, pol1, v1, err := s1.RunFull(b, 100, 0.0, rand.New(rand.NewSource(7)))
	if err != nil {
		t.Fatal(err)
	}
	s2 := &Search{Eval: Material{}, C: 1.25}
	mv2, pol2, v2, _, err := s2.run(b, 100, 0.0, rand.New(rand.NewSource(7)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if mv1 != mv2 || v1 != v2 {
		t.Fatalf("RunFull после рефакторинга разошёлся: %v/%v vs %v/%v", mv1, v1, mv2, v2)
	}
	for i := range pol1 {
		if pol1[i] != pol2[i] {
			t.Fatal("pol разошёлся")
		}
	}
}

// TestEngineReuseFlow — движок: два ходе подряд с Reuse=true (кэш внутри),
// затем правка партии (чужая позиция) — не должен падать.
func TestEngineReuseFlow(t *testing.T) {
	e := &Engine{Eval: Material{}}
	opts := engine.Options{Level: 3, Reuse: true}
	mv1, err := e.Move(board.StartFEN, opts)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := board.ParseFEN(board.StartFEN)
	m1, _ := b.ParseMove(mv1)
	b.Make(m1)
	replies := b.LegalMoves()
	b.Make(replies[0])
	mv2, err := e.Move(b.FEN(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if mv2 == "" {
		t.Fatal("пустой ответ")
	}
	// правка партии: совсем другая позиция
	if _, err := e.Move("r1bqkbnr/pppp1ppp/2n5/4p3/2B1P3/5N2/PPPP1PPP/RNBQK2R w KQkq - 4 4", opts); err != nil {
		t.Fatal(err)
	}
	// Reuse=false — кэш не используется, всё равно играет
	if _, err := e.Move(board.StartFEN, engine.Options{Level: 3}); err != nil {
		t.Fatal(err)
	}
}

// TestReuseThreaded — многопоточный добор к прогретому корню без гонок.
func TestReuseThreaded(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	s := &Search{Eval: Material{}, C: 1.25, Threads: 4}
	b, _ := board.ParseFEN(board.StartFEN)
	mv, _, _, st, err := s.run(b, 200, 0.0, rng, nil)
	if err != nil {
		t.Fatal(err)
	}
	b.Make(mv)
	b.Make(b.LegalMoves()[0])
	if _, _, _, _, err := s.run(b, 100, 0.0, rng, st); err != nil {
		t.Fatal(err)
	}
}
