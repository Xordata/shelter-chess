// Command segcheck — сводка по сегменту SSG1 (валидатор для сегментов,
// написанных не-Go инструментами).
//
// Пример: go run ./cmd/segcheck file.ssg1
package main

import (
	"fmt"
	"os"

	"github.com/Xordata/shelter-chess/internal/segments"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "segcheck: usage: segcheck <file.ssg1>")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	planes, meta, games, err := segments.Read(data)
	if err != nil {
		panic(err)
	}
	total := 0
	for _, g := range games {
		total += len(g.Pos)
	}
	fmt.Printf("SSG1 ok: planes=%d игр=%d позиций=%d meta=%s\n", planes, len(games), total, string(meta))
}
