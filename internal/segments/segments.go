// Package segments — формат SSG1: пакеты партий самоигры (worker → trainer).
//
// Файл сегмента: заголовок + игры + CRC32 в хвосте. Позиция хранит
// УПАКОВАННЫЕ В БИТЫ плоскости (воркер посчитал — тренер не перекодировал:
// расхождение энкодеров между языками исключено), разреженную policy-цель
// (индекс = from64*64+to64), value со стороны ходящего и сыгранный ход.
//
// Ограничение v0: ход кодируется from→to без типа превращения —
// промоушены делят индекс с базовым ходом (тренировщик по умолчанию Q).
package segments

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"math"
)

// ErrSSG1 — файл битый/чужой/CRC не сошёлся.
var ErrSSG1 = errors.New("segments: bad SSG1")

// Entry — разреженный элемент policy-цели.
type Entry struct {
	Idx uint16  // from64*64+to64 (0..4095)
	P   float32 // вероятность (визиты корня)
}

// Position — обучающая позиция одного полухода.
type Position struct {
	Planes []uint64 // биты плоскостей: planes[i] — i-я плоскость 8×8
	Policy []Entry  // не нормирована обязана быть ровно 1 (промоушены слиты)
	Value  float32  // исход партии со стороны ходящего ∈ [-1,1]
	Move   uint16   // сыгранный ход from64*64+to64
}

// Game — одна партия.
type Game struct {
	Result uint8 // со стороны белых: 0 проигрыш, 1 ничья, 2 победа
	Pos    []Position
}

// PackPlanes — float-плоскости (n*64, значения 0/1) → n uint64.
func PackPlanes(planes []float32) []uint64 {
	n := (len(planes) + 63) / 64
	out := make([]uint64, n)
	for i, v := range planes {
		if v != 0 {
			out[i/64] |= 1 << (uint(i) % 64)
		}
	}
	return out
}

// UnpackPlanes — обратная распаковка (для тестов/отладки).
func UnpackPlanes(bits []uint64) []float32 {
	out := make([]float32, len(bits)*64)
	for i, w := range bits {
		for b := 0; b < 64; b++ {
			if w&(1<<uint(b)) != 0 {
				out[i*64+b] = 1
			}
		}
	}
	return out
}

// Write — сериализация сегмента: planes — число плоскостей, meta — JSON-метаданные.
func Write(w io.Writer, planes int, meta []byte, games []Game) error {
	var buf bytes.Buffer
	u32 := func(v uint32) { binary.Write(&buf, binary.LittleEndian, v) }
	u16 := func(v uint16) { binary.Write(&buf, binary.LittleEndian, v) }
	f32 := func(v float32) { binary.Write(&buf, binary.LittleEndian, v) }
	buf.WriteString("SSG1")
	u32(1)
	u32(uint32(planes))
	u32(uint32(len(games)))
	u32(uint32(len(meta)))
	buf.Write(meta)
	for _, g := range games {
		buf.WriteByte(g.Result)
		u32(uint32(len(g.Pos)))
		for _, p := range g.Pos {
			if len(p.Planes) != planes {
				return ErrSSG1
			}
			for _, bits := range p.Planes {
				binary.Write(&buf, binary.LittleEndian, bits)
			}
			u16(uint16(len(p.Policy)))
			for _, e := range p.Policy {
				u16(e.Idx)
				f32(e.P)
			}
			f32(p.Value)
			u16(p.Move)
		}
	}
	u32(crc32.ChecksumIEEE(buf.Bytes()))
	_, err := w.Write(buf.Bytes())
	return err
}

// Read — разбор с проверкой CRC.
func Read(data []byte) (planes int, meta []byte, games []Game, err error) {
	if len(data) < 24 || string(data[:4]) != "SSG1" {
		return 0, nil, nil, ErrSSG1
	}
	body, want := data[:len(data)-4], binary.LittleEndian.Uint32(data[len(data)-4:])
	if crc32.ChecksumIEEE(body) != want {
		return 0, nil, nil, ErrSSG1
	}
	if binary.LittleEndian.Uint32(data[4:]) != 1 {
		return 0, nil, nil, ErrSSG1
	}
	planes = int(binary.LittleEndian.Uint32(data[8:]))
	ng := int(binary.LittleEndian.Uint32(data[12:]))
	mlen := int(binary.LittleEndian.Uint32(data[16:]))
	if planes <= 0 || planes > 1024 || ng < 0 || mlen < 0 || 20+mlen > len(data) {
		return 0, nil, nil, ErrSSG1
	}
	meta = data[20 : 20+mlen]
	p := 20 + mlen
	getU32 := func() (uint32, bool) {
		if p+4 > len(body) {
			return 0, false
		}
		v := binary.LittleEndian.Uint32(body[p:])
		p += 4
		return v, true
	}
	getU16 := func() (uint16, bool) {
		if p+2 > len(body) {
			return 0, false
		}
		v := binary.LittleEndian.Uint16(body[p:])
		p += 2
		return v, true
	}
	getF32 := func() (float32, bool) {
		v, ok := getU32()
		return math.Float32frombits(v), ok
	}
	games = make([]Game, ng)
	for g := range games {
		if p >= len(body) {
			return 0, nil, nil, ErrSSG1
		}
		games[g].Result = body[p]
		p++
		npos, ok := getU32()
		if !ok || games[g].Result > 2 {
			return 0, nil, nil, ErrSSG1
		}
		games[g].Pos = make([]Position, npos)
		for i := range games[g].Pos {
			pl := make([]uint64, planes)
			for j := range pl {
				v, ok := getU32()
				if !ok {
					return 0, nil, nil, ErrSSG1
				}
				lo := uint64(v)
				v, ok = getU32()
				if !ok {
					return 0, nil, nil, ErrSSG1
				}
				pl[j] = lo | uint64(v)<<32
			}
			nn, ok := getU16()
			if !ok {
				return 0, nil, nil, ErrSSG1
			}
			ents := make([]Entry, nn)
			for k := range ents {
				idx, ok := getU16()
				if !ok {
					return 0, nil, nil, ErrSSG1
				}
				pv, ok := getF32()
				if !ok {
					return 0, nil, nil, ErrSSG1
				}
				ents[k] = Entry{Idx: idx, P: pv}
			}
			val, ok := getF32()
			if !ok {
				return 0, nil, nil, ErrSSG1
			}
			mv, ok := getU16()
			if !ok {
				return 0, nil, nil, ErrSSG1
			}
			games[g].Pos[i] = Position{Planes: pl, Policy: ents, Value: val, Move: mv}
		}
	}
	if p != len(body) {
		return 0, nil, nil, ErrSSG1
	}
	return planes, meta, games, nil
}
