package uci

import (
	"bytes"
	"strings"
	"testing"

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
	got := parsePosition(strings.Fields("position fen " + fen + " moves e2e4"))
	if got != fen {
		t.Fatalf("parsePosition = %q, want %q", got, fen)
	}
	if got := parsePosition(strings.Fields("position startpos moves e2e4")); got != startFEN {
		t.Fatalf("startpos: got %q", got)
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
