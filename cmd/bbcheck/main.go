// Command bbcheck — DTM bitbase по списку FEN (строка = FEN, вывод = FEN|исход|dtm).
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/Xordata/shelter-chess/internal/bitbase"
	"github.com/Xordata/shelter-chess/internal/board"
)

func main() {
	files := []string{"internal/bitbase/data/kqk.bin", "internal/bitbase/data/krk.bin", "internal/bitbase/data/kpk.bin"}
	var tables []*bitbase.Table
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			panic(err)
		}
		t, err := bitbase.Load(data)
		if err != nil {
			panic(err)
		}
		tables = append(tables, t)
	}
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		fen := strings.TrimSpace(sc.Text())
		if fen == "" {
			continue
		}
		b, err := board.ParseFEN(fen)
		if err != nil {
			fmt.Printf("%s|err|0\n", fen)
			continue
		}
		outcome, dtm := bitbase.Query(tables, b)
		names := []string{"NA", "DRAW", "WIN", "LOSE"}
		fmt.Printf("%s|%s|%d\n", fen, names[outcome], dtm)
	}
}
