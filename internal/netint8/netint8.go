// Package netint8 — интерпретатор CNN формата SCH1 (чистый Go, без внешних зависимостей).
//
// v0: активации float32, веса int8 (девантитизация на лету) — «fake quant»,
// численно совпадает с QAT-обучением в PyTorch. Настоящий int8-путь
// (int32-аккумулятор) — последующая оптимизация, контракт не меняется.
//
// Граф фиксирован геометрией в заголовке:
//
//	input conv3+relu (Planes→Channels)
//	Blocks × [conv3+relu, conv3, skip+relu]
//	policy: conv3+relu (Channels→HeadCh) → GAP → FC(HeadCh→4096)
//	value:  conv3+relu (Channels→HeadCh) → GAP → FC(HeadCh→64)+relu → FC(64→1) → tanh
//
// 4096 = from×to (64×64); превращения в v0 делят логит с базовым from→to.
package netint8

import (
	"encoding/binary"
	"errors"
	"math"
)

// Kind — тип слоя.
type Kind uint8

// Типы слоёв.
const (
	KindConv3 Kind = 1
	KindFC    Kind = 2
)

// ErrSCH1 — файл битый или неподдерживаемой версии.
var ErrSCH1 = errors.New("netint8: bad SCH1")

// Layer — слой: int8-веса, масштаб, bias.
type Layer struct {
	Kind    Kind
	In, Out int
	WScale  float32
	Bias    []float32
	W       []int8 // conv: Out*In*9 (o-major, kr, kc); fc: Out*In
}

// Net — сеть фиксированного графа; слои идут в порядке графа.
type Net struct {
	Planes, Channels, Blocks, HeadCh int
	Layers                           []Layer
}

// PolicySize — размер выхода policy (from×to).
const PolicySize = 4096

func numLayers(blocks int) int { return 1 + 2*blocks + 5 }

// Serialize — байты SCH1 (см. docs/architecture.md).
func (n *Net) Serialize() []byte {
	buf := make([]byte, 0, 1<<20)
	app := func(bs ...[]byte) {
		for _, x := range bs {
			buf = append(buf, x...)
		}
	}
	u32 := func(v int) []byte {
		b := make([]byte, 4)
		binary.LittleEndian.PutUint32(b, uint32(v))
		return b
	}
	f32 := func(v float32) []byte {
		b := make([]byte, 4)
		binary.LittleEndian.PutUint32(b, math.Float32bits(v))
		return b
	}

	app([]byte("SCH1"), u32(1), u32(n.Planes), u32(n.Channels), u32(n.Blocks), u32(n.HeadCh), u32(len(n.Layers)))
	for i := range n.Layers {
		L := &n.Layers[i]
		app([]byte{byte(L.Kind)}, u32(L.In), u32(L.Out), f32(L.WScale))
		for _, b := range L.Bias {
			app(f32(b))
		}
		w := make([]byte, len(L.W))
		for i, v := range L.W {
			w[i] = byte(v)
		}
		app(w)
	}
	return buf
}

// Parse — разбор SCH1 с проверками границ.
func Parse(data []byte) (*Net, error) {
	if len(data) < 28 || string(data[:4]) != "SCH1" {
		return nil, ErrSCH1
	}
	n := &Net{}
	if binary.LittleEndian.Uint32(data[4:]) != 1 {
		return nil, ErrSCH1
	}
	n.Planes = int(binary.LittleEndian.Uint32(data[8:]))
	n.Channels = int(binary.LittleEndian.Uint32(data[12:]))
	n.Blocks = int(binary.LittleEndian.Uint32(data[16:]))
	n.HeadCh = int(binary.LittleEndian.Uint32(data[20:]))
	nl := int(binary.LittleEndian.Uint32(data[24:]))
	if nl != numLayers(n.Blocks) || n.Planes <= 0 || n.Channels <= 0 || n.Blocks < 0 || n.HeadCh <= 0 {
		return nil, ErrSCH1
	}
	p := 28
	need := func(k int) bool {
		if p+k > len(data) {
			return false
		}
		p += k
		return true
	}
	u32 := func() int { v := binary.LittleEndian.Uint32(data[p-4:]); return int(v) }
	f32 := func() float32 { return math.Float32frombits(binary.LittleEndian.Uint32(data[p-4:])) }
	n.Layers = make([]Layer, nl)
	for i := range n.Layers {
		if !need(1) {
			return nil, ErrSCH1
		}
		k := Kind(data[p-1])
		if k != KindConv3 && k != KindFC {
			return nil, ErrSCH1
		}
		if !need(4) {
			return nil, ErrSCH1
		}
		in := u32()
		if !need(4) {
			return nil, ErrSCH1
		}
		out := u32()
		if !need(4) {
			return nil, ErrSCH1
		}
		ws := f32()
		if in <= 0 || out <= 0 || ws <= 0 {
			return nil, ErrSCH1
		}
		if !need(4 * out) {
			return nil, ErrSCH1
		}
		bias := make([]float32, out)
		for o := range bias {
			bias[o] = math.Float32frombits(binary.LittleEndian.Uint32(data[p-4*out+4*o:]))
		}
		nw := in * out
		if k == KindConv3 {
			nw *= 9
		}
		if !need(nw) {
			return nil, ErrSCH1
		}
		w := make([]int8, nw)
		for j := range w {
			w[j] = int8(data[p-nw+j])
		}
		n.Layers[i] = Layer{Kind: k, In: in, Out: out, WScale: ws, Bias: bias, W: w}
	}
	if p != len(data) {
		return nil, ErrSCH1
	}
	return n, nil
}

func relu(v float32) float32 {
	if v < 0 {
		return 0
	}
	return v
}

// conv3 — same-padding 3×3 по 8×8 в конвенции кросс-корреляции (как
// nn.Conv2d: out(R,C)=Σ x(R+kr-1,C+kc-1)·W[kr,kc]), вход [In*64], выход [Out*64].
func conv3(x []float32, L *Layer, reluOut bool) []float32 {
	out := make([]float32, L.Out*64)
	for i := 0; i < L.In; i++ {
		xi := x[i*64 : (i+1)*64]
		for pos := 0; pos < 64; pos++ {
			xv := xi[pos]
			if xv == 0 {
				continue
			}
			r, c := pos/8, pos%8
			for o := 0; o < L.Out; o++ {
				wb := (o*L.In + i) * 9
				ob := out[o*64 : (o+1)*64]
				for kr := 0; kr < 3; kr++ {
					rr := r - kr + 1
					if rr < 0 || rr > 7 {
						continue
					}
					for kc := 0; kc < 3; kc++ {
						cc := c - kc + 1
						if cc < 0 || cc > 7 {
							continue
						}
						ob[rr*8+cc] += xv * float32(L.W[wb+kr*3+kc])
					}
				}
			}
		}
	}
	for o := 0; o < L.Out; o++ {
		b := L.Bias[o]
		for pos := 0; pos < 64; pos++ {
			v := out[o*64+pos]*L.WScale + b
			if reluOut {
				v = relu(v)
			}
			out[o*64+pos] = v
		}
	}
	return out
}

// fcDense — полносвязный: вход [In], выход [Out].
func fcDense(x []float32, L *Layer, reluOut bool) []float32 {
	y := make([]float32, L.Out)
	for o := 0; o < L.Out; o++ {
		var acc float32
		wb := o * L.In
		for i := 0; i < L.In; i++ {
			acc += x[i] * float32(L.W[wb+i])
		}
		v := acc*L.WScale + L.Bias[o]
		if reluOut {
			v = relu(v)
		}
		y[o] = v
	}
	return y
}

// gap — глобальное усреднение: [C*64] → [C].
func gap(x []float32, c int) []float32 {
	y := make([]float32, c)
	for i := 0; i < c; i++ {
		var s float32
		for pos := 0; pos < 64; pos++ {
			s += x[i*64+pos]
		}
		y[i] = s / 64
	}
	return y
}

// Forward — прямой проход. planes: [Planes*64] (0/1).
// Возвращает логиты policy (4096) и value в [-1,1].
func (n *Net) Forward(planes []float32) ([]float64, float64) {
	if len(planes) != n.Planes*64 {
		panic("netint8: wrong input size")
	}
	li := 0
	next := func() *Layer {
		L := &n.Layers[li]
		li++
		return L
	}
	x := conv3(planes, next(), true) // input conv
	for b := 0; b < n.Blocks; b++ {
		prev := x
		a := conv3(x, next(), true)
		c := conv3(a, next(), false)
		x = make([]float32, len(prev))
		for i := range x {
			x[i] = relu(c[i] + prev[i])
		}
	}
	// heads — оба читают ствол
	ph := gap(conv3(x, next(), true), n.HeadCh)
	plogits := fcDense(ph, next(), false)
	policy := make([]float64, PolicySize)
	for i, v := range plogits {
		policy[i] = float64(v)
	}
	vh := gap(conv3(x, next(), true), n.HeadCh)
	vh = fcDense(vh, next(), true)
	vh = fcDense(vh, next(), false)
	return policy, math.Tanh(float64(vh[0]))
}
