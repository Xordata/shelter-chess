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

// knightAtk — поля, атакуемые конём с s.
var knightAtk [64]uint64

func init() {
	for s := 0; s < 64; s++ {
		f, r := s&7, s>>3
		for _, d := range [][2]int{{1, 2}, {2, 1}, {2, -1}, {1, -2}, {-1, -2}, {-2, -1}, {-2, 1}, {-1, 2}} {
			nf, nr := f+d[0], r+d[1]
			if nf >= 0 && nf < 8 && nr >= 0 && nr < 8 {
				knightAtk[s] |= bit(nr*8 + nf)
			}
		}
	}
}

// bishopRay — диагонали со слона на s (блокеры — occ).
func bishopRay(s int, occ uint64) uint64 {
	var m uint64
	for _, d := range [][2]int{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
		c, r := s&7+d[0], s>>3+d[1]
		for c >= 0 && c < 8 && r >= 0 && r < 8 {
			sq := r*8 + c
			m |= bit(sq)
			if occ&bit(sq) != 0 {
				break
			}
			c += d[0]
			r += d[1]
		}
	}
	return m
}

// genKPK — KPK DTM. Индекс ((wk*64+bk)*48+(p-8))*2+stm, p — поле пешки 8..55.
// Превращение: Q/R — значения из таблиц KQK/KRK (взрослая позиция после хода),
// B/N — только немедленный мат (KNK/KBK теоретически ничьи).
func genKPK(kqk, krk []uint8) []uint8 {
	n := 64 * 64 * 48 * 2
	dtm := make([]uint8, n)
	for i := range dtm {
		dtm[i] = U
	}
	idx := func(wk, bk, p, stm int) int { return ((wk*64+bk)*48+(p-8))*2 + stm }

	type pk struct{ wk, bk, q int }
	bnCache := map[pk][2]bool{}
	// mateBN — мат от немедленного превращения в B/N на q (черные ходят).
	mateBN := func(wk, bk, q int) [2]bool {
		k := pk{wk, bk, q}
		if v, ok := bnCache[k]; ok {
			return v
		}
		var res [2]bool
		for bi := 0; bi < 2; bi++ {
			atk := func(t int) bool {
				if bi == 0 {
					return bishopRay(q, bit(wk))&bit(t) != 0
				}
				return knightAtk[q]&bit(t) != 0
			}
			if !atk(bk) {
				continue
			}
			esc := 0
			for _, t := range kingMoves[bk] {
				if t == wk || kingMask[wk]&bit(t) != 0 {
					continue
				}
				if t == q {
					if kingMask[wk]&bit(q) == 0 {
						esc++
					}
					continue
				}
				if !atk(t) {
					esc++
				}
			}
			res[bi] = esc == 0
		}
		bnCache[k] = res
		return res
	}

	for pass := 1; ; pass++ {
		changed := 0
		for wk := 0; wk < 64; wk++ {
			for bk := 0; bk < 64; bk++ {
				if kingMask[bk]&bit(wk) != 0 {
					continue
				}
				for p := 8; p < 56; p++ {
					if p == wk || p == bk {
						continue
					}
					pa, pb := -1, -1
					if p&7 > 0 {
						pa = p + 7
					}
					if p&7 < 7 {
						pb = p + 9
					}
					// --- белые ходят: min(1+дети)
					best := 300
					for _, w2 := range kingMoves[wk] {
						if w2 == bk || w2 == p || kingMask[w2]&bit(bk) != 0 {
							continue
						}
						if d := dtm[idx(w2, bk, p, 1)]; d != U && int(d)+1 < best {
							best = int(d) + 1
						}
					}
					q := p + 8
					if q != wk && q != bk {
						if q >= 56 { // превращение
							ti := ((wk*64+bk)*64 + q) * 2
							if d := kqk[ti+1]; d != U && int(d)+1 < best {
								best = int(d) + 1
							}
							if d := krk[ti+1]; d != U && int(d)+1 < best {
								best = int(d) + 1
							}
							if mb := mateBN(wk, bk, q); (mb[0] || mb[1]) && 1 < best {
								best = 1
							}
						} else if d := dtm[idx(wk, bk, q, 1)]; d != U && int(d)+1 < best {
							best = int(d) + 1
						}
						if p < 16 && q < 56 { // ход на 2 с 2-й горизонтали
							if q2 := p + 16; q2 != wk && q2 != bk {
								if d := dtm[idx(wk, bk, q2, 1)]; d != U && int(d)+1 < best {
									best = int(d) + 1
								}
							}
						}
					}
					i0 := idx(wk, bk, p, 0)
					if best != 300 && best < int(dtm[i0]) {
						dtm[i0] = uint8(best)
						changed++
					}
					// --- чёрные ходят: король; взятие пешки — ничья
					i1 := idx(wk, bk, p, 1)
					inChk := bk == pa || bk == pb
					kids, mx, all := 0, 0, true
					for _, t := range kingMoves[bk] {
						if t == wk || kingMask[wk]&bit(t) != 0 || t == pa || t == pb {
							continue
						}
						if t == p {
							if kingMask[wk]&bit(p) != 0 {
								continue // пешка защищена
							}
							kids++
							all = false // взятие -> K+K ничья
							continue
						}
						kids++
						d := dtm[idx(wk, t, p, 0)]
						if d == U {
							all = false
						} else if int(d)+1 > mx {
							mx = int(d) + 1
						}
					}
					if kids == 0 {
						if inChk {
							dtm[i1] = 0 // мат
						}
						// пат — остаётся U
					} else if all && (dtm[i1] == U || uint8(mx) < dtm[i1]) {
						dtm[i1] = uint8(mx)
						changed++
					}
				}
			}
		}
		if changed == 0 {
			fmt.Printf("KPK: сходимость за %d проходов\n", pass)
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
	fmt.Printf("KPK: resolved %d/%d, maxDTM %d\n", resolved, n, maxD)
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
	t2 := time.Now()
	kpk := genKPK(kqk, krk)
	os.WriteFile("internal/bitbase/data/kpk.bin",
		(&bitbase.Table{Kind: bitbase.KindKPK, Dtm: kpk}).Save(), 0o644)
	fmt.Printf("KPK: %v\n", time.Since(t2))
}
