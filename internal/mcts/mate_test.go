package mcts

import (
	"testing"
	"time"

	"github.com/Xordata/shelter-chess/internal/board"
)

func mustBoard(t *testing.T, fen string) *board.Board {
	t.Helper()
	b, err := board.ParseFEN(fen)
	if err != nil {
		t.Fatalf("FEN %q: %v", fen, err)
	}
	return b
}

// Мат ладьёй по 8-й горизонтали (задняя линия).
const backRank = "6k1/5ppp/8/8/8/8/5PPP/R5K1 w - - 0 1"

// «Задушение» (Philidor): 1.Qg8+! Rxg8 2.Nf7# — мат в 2 хода (проверено python-chess).
const smothered = "5r1k/6pp/7N/8/2Q5/8/6PP/6K1 w - - 0 1"

func TestSolverMateIn1(t *testing.T) {
	b := mustBoard(t, backRank)
	mv, ok := MateIn1(b)
	if !ok || mv.UCI() != "a1a8" {
		t.Fatalf("MateIn1(backRank) = %v %v, want a1a8 true", mv.UCI(), ok)
	}
	b2 := mustBoard(t, board.StartFEN)
	if _, ok := MateIn1(b2); ok {
		t.Fatal("MateIn1(startpos) должен быть false")
	}
}

func TestSolverMateIn2(t *testing.T) {
	b := mustBoard(t, smothered)
	mv, ok := MateIn(b, 2)
	if !ok || mv.UCI() != "c4g8" {
		t.Fatalf("MateIn(smothered,2) = %v %v, want c4g8 true", mv.UCI(), ok)
	}
	// мат в 1 ⊂ мат в 2
	b2 := mustBoard(t, backRank)
	if mv, ok := MateIn(b2, 2); !ok || mv.UCI() != "a1a8" {
		t.Fatalf("MateIn(backRank,2) = %v %v", mv.UCI(), ok)
	}
	// в стартовой позиции мата нет ни за 1, ни за 2, ни за 3 хода
	b3 := mustBoard(t, board.StartFEN)
	if _, ok := MateIn(b3, 3); ok {
		t.Fatal("MateIn(startpos,3) должен быть false")
	}
}

func TestSolverAllowsMateIn1(t *testing.T) {
	// после собственного мата соперник не матует
	b := mustBoard(t, backRank)
	m, _ := MateIn1(b)
	if AllowsMateIn1(b, m) {
		t.Fatal("после мата соперник не может матовать")
	}
}

// «Тихая» мат-в-2 угроза (взята из mateprobe suite, позиция 13):
// единственный матующий первый ход g8g3 — не шах и не взятие (проверено python-chess).
const quietMate2 = "6Q1/5K2/8/7k/8/8/8/8 w - - 1 59"

func TestSolverQuietMateIn2(t *testing.T) {
	b := mustBoard(t, quietMate2)
	mv, ok := MateIn2Quiet(b)
	if !ok || mv.UCI() != "g8g3" {
		t.Fatalf("MateIn2Quiet(quietMate2) = %v %v, want g8g3 true", mv.UCI(), ok)
	}
	// форсированная версия (только шахи/взятия) этот мат НЕ видит:
	if _, ok := MateIn(b, 2); ok {
		t.Fatal("MateIn(2) не должен находить тихий мат — тест различия режимов")
	}
}

// Позиции из живой партии владелец-vs-бот (14.12): после 19.Rxh6.
const afterRxh6 = "r1b1r1k1/1pp5/p2qp2R/4n1p1/2P1Q3/3PP1P1/PP4BP/3R2K1 b - - 0 19"

// Та же партия после 21.Qh8+: Ke7 ведёт к немедленному Qf6#!
const afterQh8 = "r3rk1Q/1ppb4/p2qp2R/4n1p1/2P5/3PP1P1/PP4BP/3R2K1 b - - 4 21"

func TestSolverAllowsMateIn2(t *testing.T) {
	b := mustBoard(t, afterRxh6)
	kf8, err := b.ParseMove("g8f8")
	if err != nil {
		t.Fatal(err)
	}
	// 19...Kf8 — самый упорный ход: форсированного мата в 1-2 нет (проверено
	// чистым референсом mate_ref.py; mate-in-3 тоже нет — дольше Bd7).
	if AllowsMateIn1(b, kf8) || AllowsMateIn2(b, kf8) {
		t.Fatal("19...Kf8 не должен пропускать M1/M2")
	}
	bd7, err := b.ParseMove("c8d7")
	if err != nil {
		t.Fatal(err)
	}
	// 19...Bd7 — M1/M2 нет, но есть M3 (Qh7+!): глубокий слой обязан увидеть.
	if AllowsMateIn1(b, bd7) || AllowsMateIn2(b, bd7) {
		t.Fatal("19...Bd7 не должен пропускать M1/M2")
	}
	if !OppHasCheckAfter(b, bd7) {
		t.Fatal("после 19...Bd7 есть шах Qh7+ — гейт обязан сработать")
	}
	if !AllowsMateIn3(b, bd7) {
		t.Fatal("19...Bd7 ведёт к форсированному мату в 3 (Qh7+)")
	}
	if AllowsMateIn3(b, kf8) {
		t.Fatal("19...Kf8 — упорнейший ход, M3 быть не должно")
	}
	b2 := mustBoard(t, afterQh8)
	ke7, err := b2.ParseMove("f8e7")
	if err != nil {
		t.Fatal(err)
	}
	if !AllowsMateIn1(b2, ke7) {
		t.Fatal("21...Ke7 проигрывает Qf6# (мат в 1!) — референс партии")
	}
	kf7, err := b2.ParseMove("f8f7")
	if err != nil {
		t.Fatal(err)
	}
	// 21...Kf7 — единственный M1-безопасный ход, но ведёт к M2 (Qf6+ Kg8 Rh8#):
	// фильтр пометит его, альтернатив не найдёт (Ke7 — M1) и оставит как есть.
	if AllowsMateIn1(b2, kf7) {
		t.Fatal("21...Kf7 — не M1")
	}
	if !AllowsMateIn2(b2, kf7) {
		t.Fatal("21...Kf7 ведёт к Qf6+ Kg8 Rh8# — M2 обязан светиться")
	}
}

// Регрессия дыры «замена на M3-опасный ход»: если выбор помечен M1/M2,
// альтернативы всё равно обязаны проверяться на M3. Позиция afterRxh6:
// Ng6/Nd7/Kf7/Kg7 — M1/M2-чистые, но под форсированным M3; Kf8 полностью
// безопасен. Старый фильтр (deep только для первых 3 альтернатив) возвращал
// Kg7 на 4-й позиции; новый обязан дойти до Kf8.
func TestSolverReplacementFullDepth(t *testing.T) {
	b := mustBoard(t, afterRxh6)
	bd7, err := b.ParseMove("c8d7")
	if err != nil {
		t.Fatal(err)
	}
	mk := func(uci string, v int) *node {
		m, err := b.ParseMove(uci)
		if err != nil {
			t.Fatalf("%s: %v", uci, err)
		}
		return &node{move: m, visits: v}
	}
	st := &TreeState{rootFEN: b.FEN(), root: &node{children: []*node{
		mk("e5g6", 40), mk("e5d7", 30), mk("g8f7", 20), mk("g8g7", 15), mk("g8f8", 10),
	}}}
	got, mn := ApplyMateSolver(b, bd7, st, 3)
	if mn != 0 {
		t.Fatalf("MateN=%d, want 0 (у чёрных мата нет)", mn)
	}
	if got.UCI() != "g8f8" {
		t.Fatalf("замена Bd7 = %s, want g8f8 (первые 4 альтернативы — под M3)", got.UCI())
	}
}

func TestSolverMateInTiming(t *testing.T) {
	// worst-case провал: тихий мат в 2 + форсированный мат в 3 из стартовой позиции
	b := mustBoard(t, board.StartFEN)
	start := time.Now()
	MateIn2Quiet(b)
	MateIn(b, 3)
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("MateIn2Quiet+MateIn(3) на startpos: %v — слишком медленно", d)
	}
}
