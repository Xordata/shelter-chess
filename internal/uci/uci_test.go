package uci

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Xordata/shelter-chess/internal/board"
	"github.com/Xordata/shelter-chess/internal/engine"
)

func run(t *testing.T, input string) string {
	t.Helper()
	var out bytes.Buffer
	if err := Run(strings.NewReader(input), &out, engine.Stub{}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return out.String()
}

func TestHandshake(t *testing.T) {
	s := run(t, "uci\nisready\nquit\n")
	for _, want := range []string{"id name Shelter Chess", "uciok", "readyok"} {
		if !strings.Contains(s, want) {
			t.Fatalf("output missing %q:\n%s", want, s)
		}
	}
}

func TestGoStub(t *testing.T) {
	s := run(t, "position startpos\ngo\nquit\n")
	if !strings.Contains(s, "bestmove (none)") {
		t.Fatalf("expected stub bestmove (none):\n%s", s)
	}
	if !strings.Contains(s, "info string") {
		t.Fatalf("expected info string about stub:\n%s", s)
	}
}

func TestPositionFEN(t *testing.T) {
	fen := "8/8/8/4k3/8/8/8/4K3 w - - 0 1"
	got, moves := parsePosition(strings.Fields("position fen " + fen + " moves e2e4"))
	if got != fen || len(moves) != 1 || moves[0] != "e2e4" {
		t.Fatalf("parsePosition = %q, %v", got, moves)
	}
	if got, _ := parsePosition(strings.Fields("position startpos moves e2e4")); got != board.StartFEN {
		t.Fatalf("startpos: got %q", got)
	}
}

// Регрессия (баг cutechess): в ветке "startpos" список moves терялся —
// движок играл из начальной позиции и выдавал нелегальные ходы.
func TestPositionStartposMoves(t *testing.T) {
	_, moves := parsePosition(strings.Fields("position startpos moves g1h3 d7d5"))
	if len(moves) != 2 || moves[0] != "g1h3" || moves[1] != "d7d5" {
		t.Fatalf("moves = %v", moves)
	}
	var out bytes.Buffer
	in := strings.NewReader("position startpos moves e2e4\ngo\nquit\n")
	if err := Run(in, &out, engine.Random{}); err != nil {
		t.Fatal(err)
	}
	var mv string
	for _, line := range strings.Split(out.String(), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "bestmove" {
			mv = f[1]
		}
	}
	if mv == "" {
		t.Fatalf("no bestmove:\n%s", out.String())
	}
	b, err := board.ApplyUCIMoves(board.StartFEN, []string{"e2e4"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.ParseMove(mv); err != nil {
		t.Fatalf("bestmove %s нелегален в позиции после e2e4 (ход за чёрных): %v", mv, err)
	}
}

func TestGoRandomLegal(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader("position startpos moves e2e4 e7e5\ngo\nquit\n")
	if err := Run(in, &out, engine.Random{}); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if !strings.Contains(s, "bestmove ") || strings.Contains(s, "(none)") {
		t.Fatalf("expected a real move:\n%s", s)
	}
}

func TestSetOption(t *testing.T) {
	opts := engine.Options{}
	applyOption(&opts, strings.Fields("setoption name Level value 5"))
	applyOption(&opts, strings.Fields("setoption name MoveTimeMs value 1000"))
	if opts.Level != 5 || opts.TimeMs != 1000 {
		t.Fatalf("opts = %+v", opts)
	}
}
