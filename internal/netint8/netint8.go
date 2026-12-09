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
	KindAttn  Kind = 3 // v2: pre-LN MHSA с остатком, после residual-ствола
)

// ErrSCH1 — файл битый или неподдерживаемой версии.
var ErrSCH1 = errors.New("netint8: bad SCH1")

// Layer — слой: int8-веса, масштаб, bias.
// Для KindAttn (v2): WScale — масштаб wqkv; Bias не используется (LN в Gamma/Beta);
// поля Heads/OScale/PosScale/Gamma/Beta/WQKV/WO/WPos заполнены, W — nil.
type Layer struct {
	Kind    Kind
	In, Out int
	WScale  float32
	Bias    []float32
	W       []int8 // conv: Out*In*9 (o-major, kr, kc); fc: Out*In

	Heads    int       // attn: число голов (C % Heads == 0)
	OScale   float32   // attn: масштаб wo
	PosScale float32   // attn: масштаб pos-emb
	Gamma    []float32 // attn: LN gamma (не квантуется)
	Beta     []float32 // attn: LN beta
	WQKV     []int8    // attn: [3C*C] o-major
	WO       []int8    // attn: [C*C] o-major
	WPos     []int8    // attn: [64*C] (sq-major)
}

// Net — сеть фиксированного графа; слои идут в порядке графа.
// Version 0 трактуется как 1 (совместимость конструкторов).
type Net struct {
	Version                          int
	Planes, Channels, Blocks, HeadCh int
	Layers                           []Layer
}

// PolicySize — размер выхода policy (from×to).
const PolicySize = 4096

func numLayers(version, blocks int) int {
	if version == 2 {
		return 1 + 2*blocks + 6 // +1 attn после ствола
	}
	return 1 + 2*blocks + 5
}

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

	ver := n.Version
	if ver == 0 {
		ver = 1
	}
	app([]byte("SCH1"), u32(ver), u32(n.Planes), u32(n.Channels), u32(n.Blocks), u32(n.HeadCh), u32(len(n.Layers)))
	i8 := func(v []int8) []byte {
		b := make([]byte, len(v))
		for i, x := range v {
			b[i] = byte(x)
		}
		return b
	}
	for i := range n.Layers {
		L := &n.Layers[i]
		app([]byte{byte(L.Kind)}, u32(L.In), u32(L.Out))
		if L.Kind == KindAttn {
			app([]byte{byte(L.Heads)}, f32(L.WScale), f32(L.OScale), f32(L.PosScale))
			for _, g := range L.Gamma {
				app(f32(g))
			}
			for _, b := range L.Beta {
				app(f32(b))
			}
			app(i8(L.WQKV), i8(L.WO), i8(L.WPos))
			continue
		}
		app(f32(L.WScale))
		for _, b := range L.Bias {
			app(f32(b))
		}
		app(i8(L.W))
	}
	return buf
}

// Parse — разбор SCH1 с проверками границ.
func Parse(data []byte) (*Net, error) {
	if len(data) < 28 || string(data[:4]) != "SCH1" {
		return nil, ErrSCH1
	}
	n := &Net{}
	ver := int(binary.LittleEndian.Uint32(data[4:]))
	if ver != 1 && ver != 2 {
		return nil, ErrSCH1
	}
	n.Version = ver
	n.Planes = int(binary.LittleEndian.Uint32(data[8:]))
	n.Channels = int(binary.LittleEndian.Uint32(data[12:]))
	n.Blocks = int(binary.LittleEndian.Uint32(data[16:]))
	n.HeadCh = int(binary.LittleEndian.Uint32(data[20:]))
	nl := int(binary.LittleEndian.Uint32(data[24:]))
	if nl != numLayers(ver, n.Blocks) || n.Planes <= 0 || n.Channels <= 0 || n.Blocks < 0 || n.HeadCh <= 0 {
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
	readI8 := func(nw int) []int8 {
		w := make([]int8, nw)
		for j := range w {
			w[j] = int8(data[p-nw+j])
		}
		return w
	}
	n.Layers = make([]Layer, nl)
	for i := range n.Layers {
		if !need(1) {
			return nil, ErrSCH1
		}
		k := Kind(data[p-1])
		if k != KindConv3 && k != KindFC && k != KindAttn {
			return nil, ErrSCH1
		}
		if k == KindAttn && ver != 2 {
			return nil, ErrSCH1 // attn — только формат v2
		}
		if !need(4) {
			return nil, ErrSCH1
		}
		in := u32()
		if !need(4) {
			return nil, ErrSCH1
		}
		out := u32()
		if in <= 0 || out <= 0 {
			return nil, ErrSCH1
		}
		if k == KindAttn {
			if in != out || !need(1) {
				return nil, ErrSCH1
			}
			heads := int(data[p-1])
			if heads <= 0 || heads > in || in%heads != 0 {
				return nil, ErrSCH1
			}
			if !need(12) {
				return nil, ErrSCH1
			}
			qs := math.Float32frombits(binary.LittleEndian.Uint32(data[p-12:]))
			os := math.Float32frombits(binary.LittleEndian.Uint32(data[p-8:]))
			ps := math.Float32frombits(binary.LittleEndian.Uint32(data[p-4:]))
			if qs <= 0 || os <= 0 || ps <= 0 {
				return nil, ErrSCH1
			}
			if !need(4 * in) {
				return nil, ErrSCH1
			}
			gamma := make([]float32, in)
			for c := range gamma {
				gamma[c] = math.Float32frombits(binary.LittleEndian.Uint32(data[p-4*in+4*c:]))
			}
			if !need(4 * in) {
				return nil, ErrSCH1
			}
			beta := make([]float32, in)
			for c := range beta {
				beta[c] = math.Float32frombits(binary.LittleEndian.Uint32(data[p-4*in+4*c:]))
			}
			if !need(3 * in * out) {
				return nil, ErrSCH1
			}
			wqkv := readI8(3 * in * out)
			if !need(in * out) {
				return nil, ErrSCH1
			}
			wo := readI8(in * out)
			if !need(64 * in) {
				return nil, ErrSCH1
			}
			wpos := readI8(64 * in)
			n.Layers[i] = Layer{Kind: k, In: in, Out: out, WScale: qs,
				Heads: heads, OScale: os, PosScale: ps,
				Gamma: gamma, Beta: beta, WQKV: wqkv, WO: wo, WPos: wpos}
			continue
		}
		if !need(4) {
			return nil, ErrSCH1
		}
		ws := f32()
		if ws <= 0 {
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
		n.Layers[i] = Layer{Kind: k, In: in, Out: out, WScale: ws, Bias: bias, W: readI8(nw)}
	}
	if ver == 2 && n.Layers[1+2*n.Blocks].Kind != KindAttn {
		return nil, ErrSCH1 // attn в v2 строго один, после residual-ствола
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

// attnBlock — v2 pre-LN MHSA с остатком: y = x + Wo·MHA(LN(x)+pos).
// Вход/выход [C*64] channel-major; токены — 64 клетки. LN: mean/var по каналам
// на клетке (смещённая дисперсия, eps=1e-5) — совпадает с nn.LayerNorm.
// Softmax: вычитание максимума строки. Масштабы: WScale—wqkv, OScale—wo, PosScale—pos.
func attnBlock(x []float32, L *Layer) []float32 {
	const eps = 1e-5
	C, H := L.In, L.Heads
	d := C / H
	h := make([]float32, 64*C) // token-major [sq][c]
	for s := 0; s < 64; s++ {
		var mean float32
		for c := 0; c < C; c++ {
			mean += x[c*64+s]
		}
		mean /= float32(C)
		var varSum float32
		for c := 0; c < C; c++ {
			dv := x[c*64+s] - mean
			varSum += dv * dv
		}
		invStd := float32(1 / math.Sqrt(float64(varSum)/float64(C)+eps))
		for c := 0; c < C; c++ {
			h[s*C+c] = L.Gamma[c]*((x[c*64+s]-mean)*invStd) + L.Beta[c] +
				float32(L.WPos[s*C+c])*L.PosScale
		}
	}
	// qkv: u[s][o] = WScale * Σ_c h[s][c]·WQKV[o*C+c]
	qkv := make([]float32, 64*3*C)
	for s := 0; s < 64; s++ {
		hs := h[s*C : (s+1)*C]
		us := qkv[s*3*C : (s+1)*3*C]
		for o := 0; o < 3*C; o++ {
			w := L.WQKV[o*C : (o+1)*C]
			var acc float32
			for c := 0; c < C; c++ {
				acc += hs[c] * float32(w[c])
			}
			us[o] = acc * L.WScale
		}
	}
	// многоголовое внимание поверх 64 токенов
	ctx := make([]float32, 64*C)
	qScale := float32(1 / math.Sqrt(float64(d)))
	probs := make([]float64, 64)
	for hd := 0; hd < H; hd++ {
		off := hd * d
		for i := 0; i < 64; i++ {
			qi := qkv[i*3*C+off : i*3*C+off+d]
			mx := float32(math.Inf(-1))
			for j := 0; j < 64; j++ {
				kj := qkv[j*3*C+C+off : j*3*C+C+off+d]
				var dot float32
				for t := 0; t < d; t++ {
					dot += qi[t] * kj[t]
				}
				sc := dot * qScale
				probs[j] = float64(sc)
				if sc > mx {
					mx = sc
				}
			}
			var sum float64
			for j := range probs {
				probs[j] = math.Exp(probs[j] - float64(mx))
				sum += probs[j]
			}
			inv := 1 / sum
			for t := 0; t < d; t++ {
				var acc float32
				for j := 0; j < 64; j++ {
					acc += float32(probs[j]*inv) * qkv[j*3*C+2*C+off+t]
				}
				ctx[i*C+off+t] = acc
			}
		}
	}
	// выходная проекция + остаток
	y := make([]float32, C*64)
	copy(y, x)
	for s := 0; s < 64; s++ {
		cs := ctx[s*C : (s+1)*C]
		for o := 0; o < C; o++ {
			w := L.WO[o*C : (o+1)*C]
			var acc float32
			for c := 0; c < C; c++ {
				acc += cs[c] * float32(w[c])
			}
			y[o*64+s] += acc * L.OScale
		}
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
	if n.Layers[li].Kind == KindAttn {
		x = attnBlock(x, next()) // v2: единственный attn после ствола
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
