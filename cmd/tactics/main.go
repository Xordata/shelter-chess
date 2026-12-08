// tactics — тактическая проверка связки «сеть → Go-интерпретатор → MCTS».
//
//	go run ./cmd/tactics -net dist/teacher3.sch1 [-sims 100]
//
// Позиции: взятие висящего ферзя, мат в 1, обязательный взях шаховской фигуры,
// и контроль знака value на позиции с лишним ферзём.
package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"

	"github.com/Xordata/shelter-chess/internal/board"
	"github.com/Xordata/shelter-chess/internal/mcts"
	"github.com/Xordata/shelter-chess/internal/netint8"
)

type test struct {
	name, fen string
	want      []string // ожидаемый ход (UCI), любой из списка
	minValue  float64  // нижняя граница root value (0 = не проверять)
}

func main() {
	netPath := flag.String("net", "", "файл SCH1")
	sims := flag.Int("sims", 100, "симуляций")
	flag.Parse()
	data, err := os.ReadFile(*netPath)
	if err != nil {
		fmt.Println("чтение сети:", err)
		os.Exit(2)
	}
	net, err := netint8.Parse(data)
	if err != nil {
		fmt.Println("разбор SCH1:", err)
		os.Exit(2)
	}
	ev := mcts.NetEvaluator{Net: net}
	tests := []test{
		{"взять висящий ферзь", "q6k/8/8/8/8/8/8/R3K3 w - - 0 1", []string{"a1a8"}, 0.0},
		{"мат в 1", "6k1/5ppp/8/8/8/8/5PPP/R5K1 w - - 0 1", []string{"a1a8"}, 0.5},
		{"сбить шаховскую фигуру", "4k3/8/8/8/8/8/4q3/4K2Q w - - 0 1", []string{"e1e2"}, 0.0},
		{"лишний ферзь — value>0", "Q6k/8/8/8/8/8/8/4K3 w - - 0 1", nil, 0.5},
		{"ухудшение хода: зевнуть ферзь под слона", "4k3/8/8/1b6/8/8/8/3QK3 w - - 0 1", nil, 0.0},
	}
	rng := rand.New(rand.NewSource(7))
	fails := 0
	for _, t := range tests {
		b, err := board.ParseFEN(t.fen)
		if err != nil {
			fmt.Printf("%-40s FEN-ошибка: %v\n", t.name, err)
			fails++
			continue
		}
		s := &mcts.Search{Eval: ev, C: 1.25}
		mv, _, val, err := s.RunFull(b, *sims, 0.0, rng)
		if err != nil {
			fmt.Printf("%-40s поиск: %v\n", t.name, err)
			fails++
			continue
		}
		ok := true
		detail := fmt.Sprintf("ход=%s value=%.2f", mv.UCI(), val)
		if len(t.want) > 0 {
			hit := false
			for _, w := range t.want {
				if mv.UCI() == w {
					hit = true
				}
			}
			ok = hit
		}
		if t.minValue > 0 && val < t.minValue {
			ok = false
		}
		status := "OK "
		if !ok {
			status = "FAIL"
			fails++
		}
		fmt.Printf("%s %-40s %s\n", status, t.name, detail)
	}
	if fails > 0 {
		fmt.Printf("провалено: %d/%d\n", fails, len(tests))
		os.Exit(1)
	}
	fmt.Println("все тесты пройдены")
}
