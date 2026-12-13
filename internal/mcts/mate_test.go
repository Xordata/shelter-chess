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
