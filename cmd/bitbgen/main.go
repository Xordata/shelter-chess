// Command bitbgen — генерация DTM-таблиц KQK / KRK (итерации Беллмана-Форда:
// обратный BFS с очередью некорректен, т.к. DTM защитника = 1+max(детей)
// нарушает монотонность очереди и фиксирует неминимальные значения).
//
// Запись: internal/bitbase/data/{kqk,krk}.bin (идут в go:embed).
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/Xordata/shelter-chess/internal/bitbase"
)

const U = bitbase.Unknown

var kingMask [64]uint64
var rookAtk [64][4096]uint64
var queenAtk [64][4096]uint64
var kingMoves [64][]int

func bit(s int) uint64 { return 1 << uint(s) }

func init() {
	for s := 0; s < 64; s++ {
		f, r := s&7, s>>3
		for df := -1; df <= 1; df++ {
			for dr := -1; dr <= 1; dr++ {
				if df == 0 && dr == 0 {
					continue
				}
				nf, nr := f+df, r+dr
				if nf >= 0 && nf < 8 && nr >= 0 && nr < 8 {
					t := nr*8 + nf
					kingMask[s] |= bit(t)
					kingMoves[s] = append(kingMoves[s], t)
				}
			}
		}
	}
	dirs := [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}}
	for p := 0; p < 64; p++ {
		for b1 := 0; b1 < 64; b1++ {
			for b2 := b1; b2 < 64; b2++ {
				occ := bit(b1) | bit(b2)
				var rook, queen uint64
				for di, d := range dirs {
					c, r := p&7+d[0], p>>3+d[1]
					for c >= 0 && c < 8 && r >= 0 && r < 8 {
						sq := r*8 + c
						if di < 4 {
							rook |= bit(sq)
						}
						queen |= bit(sq)
						if occ&bit(sq) != 0 {
							break
						}
						c += d[0]
						r += d[1]
					}
				}
				rookAtk[p][b1*64+b2] = rook
				rookAtk[p][b2*64+b1] = rook
				queenAtk[p][b1*64+b2] = queen
				queenAtk[p][b2*64+b1] = queen
			}
		}
	}
}

var slideDirs = [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}}

// childrenDef — легальные ходы короля-защитника (цели); взятие фигуры — если не защищена.
func childrenDef(atk [64][4096]uint64, wk, bk, p int, out []int) []int {
	out = out[:0]
	for _, t := range kingMoves[bk] {
		if t == wk {
			continue
		}
		if t == p {
			if kingMask[wk]&bit(p) == 0 {
				out = append(out, t) // взятие — уход в K+K (ничья)
			}
			continue
		}
		if kingMask[wk]&bit(t) != 0 {
			continue
		}
		if atk[p][wk*64+t]&bit(t) != 0 {
			continue
		}
		out = append(out, t)
	}
	return out
}

func genLongRange(queen bool) []uint8 {
	atk := queenAtk
	if !queen {
		atk = rookAtk
	}
	n := 64 * 64 * 64 * 2
	dtm := make([]uint8, n)
	for i := range dtm {
		dtm[i] = U
	}
	idx := func(wk, bk, p, stm int) int { return ((wk*64+bk)*64+p)*2 + stm }

	// терминалы: мат (stm=1, шах, нет ходов) = 0
	var buf [16]int
	for wk := 0; wk < 64; wk++ {
		for bk := 0; bk < 64; bk++ {
			if kingMask[bk]&bit(wk) != 0 {
				continue
			}
			for p := 0; p < 64; p++ {
				if p == wk || p == bk {
					continue
				}
				if atk[p][wk*64+bk]&bit(bk) != 0 && len(childrenDef(atk, wk, bk, p, buf[:0])) == 0 {
					dtm[idx(wk, bk, p, 1)] = 0
				}
			}
		}
	}

	for pass := 1; ; pass++ {
		changed := 0
		for wk := 0; wk < 64; wk++ {
			for bk := 0; bk < 64; bk++ {
				if kingMask[bk]&bit(wk) != 0 {
					continue
				}
				for p := 0; p < 64; p++ {
					if p == wk || p == bk {
						continue
					}
					// атакующий ходит: min(1+дети)
					best := 300
					for _, w2 := range kingMoves[wk] {
						if w2 == bk || w2 == p || kingMask[w2]&bit(bk) != 0 {
							continue
						}
						if d := dtm[idx(w2, bk, p, 1)]; d != U && int(d)+1 < best {
							best = int(d) + 1
						}
					}
					for _, dxy := range slideDirs {
						if !queen && dxy[0] != 0 && dxy[1] != 0 {
							continue
						}
						c, r := p&7+dxy[0], p>>3+dxy[1]
						for c >= 0 && c < 8 && r >= 0 && r < 8 {
							ps := r*8 + c
							if ps == wk || ps == bk {
								break
							}
							if d := dtm[idx(wk, bk, ps, 1)]; d != U && int(d)+1 < best {
								best = int(d) + 1
							}
							c += dxy[0]
							r += dxy[1]
						}
					}
					i0 := idx(wk, bk, p, 0)
					if best != 300 && best < int(dtm[i0]) {
						dtm[i0] = uint8(best)
						changed++
					}
					// защитник ходит: все дети выигрышны (и ни один не взятие) → 1+max
					if dtm[idx(wk, bk, p, 1)] == 0 {
						continue // мат
					}
					kids := childrenDef(atk, wk, bk, p, buf[:0])
					if len(kids) == 0 {
						continue // пат — U
					}
					mx := 0
					all := true
					for _, t := range kids {
						if t == p {
							all = false // взятие фигуры → K+K
							break
						}
						d := dtm[idx(wk, t, p, 0)]
						if d == U {
							all = false
							break
						}
						if int(d)+1 > mx {
							mx = int(d) + 1
						}
					}
					if all {
						i1 := idx(wk, bk, p, 1)
						if dtm[i1] == U || uint8(mx) < dtm[i1] {
							dtm[i1] = uint8(mx)
							changed++
						}
					}
				}
			}
		}
		if changed == 0 {
			fmt.Printf("сходимость за %d проходов\n", pass)
			break
		}
	}
	resolved, maxD := 0, 0
	for _, v := range dtm {
		if v != U {
			resolved++
			if int(v) > maxD {
				maxD = int(v)
			}
		}
	}
	fmt.Printf("resolved %d/%d, maxDTM %d\n", resolved, n, maxD)
	return dtm
}

func main() {
	os.MkdirAll("internal/bitbase/data", 0o755)
	t0 := time.Now()
	kqk := genLongRange(true)
	os.WriteFile("internal/bitbase/data/kqk.bin",
		(&bitbase.Table{Kind: bitbase.KindKQK, Dtm: kqk}).Save(), 0o644)
	fmt.Printf("KQK: %v\n", time.Since(t0))
	t1 := time.Now()
	krk := genLongRange(false)
	os.WriteFile("internal/bitbase/data/krk.bin",
		(&bitbase.Table{Kind: bitbase.KindKRK, Dtm: krk}).Save(), 0o644)
	fmt.Printf("KRK: %v\n", time.Since(t1))
}
