// Command bbsolve — независимая перепроверка DTM-таблиц: ретроградный
// Беллман-Форд поверх генератора ходов internal/board (перft-верифицирован),
// дифф с сохранёнными internal/bitbase/data/*.bin.
//
// Запуск: go run ./cmd/bbsolve [kqk|krk]   (без аргумента — обе)
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Xordata/shelter-chess/internal/bitbase"
	"github.com/Xordata/shelter-chess/internal/board"
)

const U = uint8(255)

func fenFor(wk, bk, p int, pc string, whiteTurn bool) string {
	sq := make([]string, 64)
	for i := range sq {
		sq[i] = ""
	}
	sq[wk] = "K"
	sq[bk] = "k"
	sq[p] = pc
	var b strings.Builder
	for r := 7; r >= 0; r-- {
		empty := 0
		for f := 0; f < 8; f++ {
			s := sq[r*8+f]
			if s == "" {
				empty++
				continue
			}
			if empty > 0 {
				fmt.Fprintf(&b, "%d", empty)
				empty = 0
			}
			b.WriteString(s)
		}
		if empty > 0 {
			fmt.Fprintf(&b, "%d", empty)
		}
		if r > 0 {
			b.WriteByte('/')
		}
	}
	t := " b"
	if whiteTurn {
		t = " w"
	}
	b.WriteString(t + " - - 0 1")
	return b.String()
}

func adjacent(a, b int) bool {
	af, ar, bf, br := a&7, a>>3, b&7, b>>3
	df, dr := af-bf, ar-br
	if df < 0 {
		df = -df
	}
	if dr < 0 {
		dr = -dr
	}
	return df <= 1 && dr <= 1
}

func solve(kind uint32, tbl *bitbase.Table) {
	pc := "Q"
	name := "KQK"
	if kind == bitbase.KindKRK {
		pc = "R"
		name = "KRK"
	}
	idx := func(wk, bk, p, stm int) int { return ((wk*64+bk)*64+p)*2 + stm }

	// Предвычисление детей и терминалей через internal/board.
	type kids struct {
		list []int32 // индексы состояний; -1 = ребёнок-ничья (взятие фигуры)
	}
	k0 := make([]kids, 64*64*64)
	k1 := make([]kids, 64*64*64)
	mate := make([]bool, 64*64*64)
	valid := make([]bool, 64*64*64)

	for wk := 0; wk < 64; wk++ {
		for bk := 0; bk < 64; bk++ {
			if adjacent(wk, bk) {
				continue
			}
			for p := 0; p < 64; p++ {
				if p == wk || p == bk {
					continue
				}
				tr := (wk*64+bk)*64 + p
				valid[tr] = true
				bd, err := board.ParseFEN(fenFor(wk, bk, p, pc, true))
				if err != nil {
					panic(err)
				}
				for _, m := range bd.LegalMoves() {
					w2, p2 := wk, p
					if board.Pos64(m.From) == wk {
						w2 = board.Pos64(m.To)
					} else {
						p2 = board.Pos64(m.To)
					}
					k0[tr].list = append(k0[tr].list, int32(idx(w2, bk, p2, 1)))
				}
				bd.Turn = board.Black
				switch bd.Status() {
				case board.StatusCheckmate:
					mate[tr] = true
				case board.StatusStalemate:
					// нет детей, не мат -> ничья, k1 пуст
				default:
					for _, m := range bd.LegalMoves() {
						to := board.Pos64(m.To)
						c := int32(idx(wk, to, p, 0))
						if to == p {
							c = -1 // взятие фигуры -> K+K ничья
						}
						k1[tr].list = append(k1[tr].list, c)
					}
				}
			}
		}
	}

	dtm := make([]uint8, 64*64*64*2)
	for i := range dtm {
		dtm[i] = U
	}
	for tr := range mate {
		if mate[tr] {
			dtm[2*tr+1] = 0
		}
	}
	for pass := 1; ; pass++ {
		changed := 0
		for tr := 0; tr < 64*64*64; tr++ {
			if !valid[tr] {
				continue
			}
			wk, bk, p := tr/(64*64), (tr/64)%64, tr%64
			_ = wk
			_ = bk
			_ = p
			i0 := 2*tr + 0
			best := 300
			for _, c := range k0[tr].list {
				if d := dtm[c]; d != U && int(d)+1 < best {
					best = int(d) + 1
				}
			}
			if best != 300 && best < int(dtm[i0]) {
				dtm[i0] = uint8(best)
				changed++
			}
			i1 := 2*tr + 1
			if dtm[i1] == 0 {
				continue
			}
			mx, all := 0, true
			for _, c := range k1[tr].list {
				if c < 0 || dtm[c] == U {
					all = false
					break
				}
				if int(dtm[c])+1 > mx {
					mx = int(dtm[c]) + 1
				}
			}
			if all && len(k1[tr].list) > 0 && (dtm[i1] == U || uint8(mx) < dtm[i1]) {
				dtm[i1] = uint8(mx)
				changed++
			}
		}
		if changed == 0 {
			fmt.Printf("%s: сходимость за %d проходов\n", name, pass)
			break
		}
	}

	// Дифф с сохранённой таблицей.
	var opt, pess, valDiff, missWin, missLoss int
	shown := 0
	for tr := 0; tr < 64*64*64; tr++ {
		if !valid[tr] {
			continue
		}
		for stm := 0; stm < 2; stm++ {
			mine, theirs := dtm[2*tr+stm], tbl.Dtm[2*tr+stm]
			if mine == theirs {
				continue
			}
			wk, bk, p := tr/(64*64), (tr/64)%64, tr%64
			fen := fenFor(wk, bk, p, pc, stm == 0)
			tag := ""
			switch {
			case mine == U && theirs != U:
				missWin++ // таблица обещает выигрыш, которого нет
				tag = "ЛОЖНЫЙ-ВЫИГРЫШ"
			case mine != U && theirs == U:
				missLoss++ // таблица проглядела выигрыш
				tag = "ПРОПУСК"
			case theirs < mine:
				opt++
				tag = "ОПТИМИСТ"
			default:
				pess++
				tag = "ПЕССИМИСТ"
			}
			if valDiff < 0 {
				valDiff = 0
			}
			if shown < 20 {
				fmt.Printf("%s: %s таблица=%d независимо=%d\n", tag, fen, theirs, mine)
				shown++
			}
		}
	}
	fmt.Printf("%s: оптимистов=%d пессимистов=%d ложных-выигрышей=%d пропусков=%d\n",
		name, opt, pess, missWin, missLoss)
}

func main() {
	for _, spec := range []struct {
		name string
		kind uint32
	}{{"kqk", bitbase.KindKQK}, {"krk", bitbase.KindKRK}} {
		if len(os.Args) > 1 && os.Args[1] != spec.name {
			continue
		}
		data, err := os.ReadFile("internal/bitbase/data/" + spec.name + ".bin")
		if err != nil {
			panic(err)
		}
		tbl, err := bitbase.Load(data)
		if err != nil {
			panic(err)
		}
		solve(spec.kind, tbl)
	}
}
