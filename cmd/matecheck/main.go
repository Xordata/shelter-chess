// matecheck — вердикты решателя мата по списку FEN (для кросс-валидации
// с независимым python-chess референсом).
//
// Usage: matecheck fens.txt
//
// Вывод: "<fen>\td1=<uci|-> d2=<uci|-> d3=<uci|->"
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/Xordata/shelter-chess/internal/board"
	"github.com/Xordata/shelter-chess/internal/mcts"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: matecheck fens.txt")
		os.Exit(1)
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fen := strings.TrimSpace(sc.Text())
		if fen == "" {
			continue
		}
		b, err := board.ParseFEN(fen)
		if err != nil {
			fmt.Printf("%s\tERR\n", fen)
			continue
		}
		s1, s2, s3 := "-", "-", "-"
		if m, ok := mcts.MateIn1(b); ok {
			s1 = m.UCI()
		}
		if m, ok := mcts.MateIn2Quiet(b); ok {
			s2 = m.UCI()
		}
		if m, ok := mcts.MateIn(b, 3); ok {
			s3 = m.UCI()
		}
		fmt.Printf("%s\td1=%s d2=%s d3=%s\n", fen, s1, s2, s3)
	}
}
