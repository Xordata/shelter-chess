package bitbase

import (
	"testing"

	"github.com/Xordata/shelter-chess/internal/board"
)

// Таблица против таблицы: из любой выигранной KQK/KRK позиции — мат.
func TestBestMoveConverges(t *testing.T) {
	fens := []string{
		"8/8/8/8/8/4k3/8/R3K3 w - - 0 1",
		"k7/8/8/8/8/8/8/KR6 w - - 0 1",
		"7k/8/8/8/8/8/8/K6R w - - 0 1",
		"8/8/8/8/8/3k4/8/R2K4 w - - 0 1",
		"8/8/8/8/8/4k3/8/Q3K3 w - - 0 1",
		"8/8/8/8/8/4k3/8/R5K1 b - - 0 1", // слабая сторона ходит — защита
	}
	tables := Builtin()
	for _, fen := range fens {
		b, err := board.ParseFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		mated := false
		for ply := 0; ply < 64 && !mated; ply++ {
			mv, ok := BestMove(tables, b)
			if !ok {
				t.Fatalf("%s: ply %d — нет табличного хода, статус %v", fen, ply, b.Status())
			}
			b.Make(mv)
			if b.Status() == board.StatusCheckmate {
				mated = true
			}
		}
		if !mated {
			t.Errorf("%s: мат не достигнут за 64 полухода", fen)
		}
	}
}

// DTM монотонно убывает при нашей игре и растёт при лучшей защите.
func TestBestMoveDTMMatch(t *testing.T) {
	tables := Builtin()
	b, _ := board.ParseFEN("8/8/8/8/8/4k3/8/R3K3 w - - 0 1")
	outcome, dtm := Query(tables, b)
	if outcome != SideWins {
		t.Fatalf("ожидался выигрыш, получили %d", outcome)
	}
	mv, ok := BestMove(tables, b)
	if !ok {
		t.Fatal("нет хода")
	}
	b.Make(mv)
	_, cd := Query(tables, b)
	if cd != dtm-1 {
		t.Errorf("DTM ребёнка %d != %d-1", cd, dtm)
	}
}

// KPK: учебные позиции — выигрыш короля на 6-й перед пешкой, ничья ладейной.
func TestKPKQuery(t *testing.T) {
	tables := Builtin()
	type tc struct {
		fen  string
		want int
	}
	for _, c := range []tc{
		{"4k3/8/4K3/4P3/8/8/8/8 w - - 0 1", SideWins}, // король на 6-й перед пешкой
		{"4k3/8/8/4P3/8/8/8/4K3 w - - 0 1", Draw},     // защитник точно перед пешкой
		{"7k/8/6K1/8/8/8/7P/8 w - - 0 1", Draw},       // ладейная пешка, король в углу
	} {
		b, err := board.ParseFEN(c.fen)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := Query(tables, b)
		if got != c.want {
			t.Errorf("%s: исход %d, ожидался %d", c.fen, got, c.want)
		}
	}
}

// KPK: из выигранной позиции табличная игра доводит до мата.
// Вторая позиция — нетривиальная (WIN 43 по таблице): если бы это был
// ложный выигрыш, BestMove застрял бы (нет ребёнка с DTM-1).
func TestKPKBestMoveConverges(t *testing.T) {
	tables := Builtin()
	for _, fen := range []string{
		"4k3/8/4K3/4P3/8/8/8/8 w - - 0 1",
		"4k3/8/8/8/8/8/4P3/4K3 w - - 0 1",
	} {
		b, err := board.ParseFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		mated := false
		for ply := 0; ply < 64 && !mated; ply++ {
			mv, ok := BestMove(tables, b)
			if !ok {
				t.Fatalf("%s: ply %d — нет табличного хода, статус %v", fen, ply, b.Status())
			}
			b.Make(mv)
			if b.Status() == board.StatusCheckmate {
				mated = true
			}
		}
		if !mated {
			t.Errorf("%s: KPK: мат не достигнут за 64 полухода", fen)
		}
	}
}
