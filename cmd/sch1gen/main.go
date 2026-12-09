// Command sch1gen — генерирует тестовую сеть SCH1 + вход + (через Python-референс)
// ожидаемый выход. Использование: go run ./cmd/sch1gen
package main

import (
	"encoding/binary"
	"math"
	"math/rand"
	"os"

	"github.com/Xordata/shelter-chess/internal/netint8"
)

func main() {
	const planes, channels, blocks, headch = 17, 8, 2, 4
	rng := rand.New(rand.NewSource(20261207))
	mk := func(kind netint8.Kind, in, out int, scale float32) netint8.Layer {
		nw := in * out
		if kind == netint8.KindConv3 {
			nw *= 9
		}
		L := netint8.Layer{Kind: kind, In: in, Out: out, WScale: scale,
			Bias: make([]float32, out), W: make([]int8, nw)}
		for i := range L.W {
			L.W[i] = int8(rng.Intn(255) - 127)
		}
		for i := range L.Bias {
			L.Bias[i] = float32(rng.Float64()*0.1 - 0.05)
		}
		return L
	}
	n := &netint8.Net{Planes: planes, Channels: channels, Blocks: blocks, HeadCh: headch}
	n.Layers = append(n.Layers, mk(netint8.KindConv3, planes, channels, 0.003))
	for b := 0; b < blocks; b++ {
		n.Layers = append(n.Layers, mk(netint8.KindConv3, channels, channels, 0.003))
		n.Layers = append(n.Layers, mk(netint8.KindConv3, channels, channels, 0.003))
	}
	n.Layers = append(n.Layers,
		mk(netint8.KindConv3, channels, headch, 0.003),
		mk(netint8.KindFC, headch, netint8.PolicySize, 0.003),
		mk(netint8.KindConv3, channels, headch, 0.003),
		mk(netint8.KindFC, headch, 64, 0.003),
		mk(netint8.KindFC, 64, 1, 0.003),
	)
	if err := os.MkdirAll("internal/netint8/testdata", 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile("internal/netint8/testdata/net_small.sch1", n.Serialize(), 0o644); err != nil {
		panic(err)
	}
	// v2-фикстура: тот же conv-граф + один attn-блок после ствола (heads=2).
	const heads = 2
	na := &netint8.Net{Version: 2, Planes: planes, Channels: channels, Blocks: blocks, HeadCh: headch}
	mkAttn := func(c, h int) netint8.Layer {
		L := netint8.Layer{Kind: netint8.KindAttn, In: c, Out: c, Heads: h,
			WScale: 0.003, OScale: 0.004, PosScale: 0.005,
			Gamma: make([]float32, c), Beta: make([]float32, c),
			WQKV: make([]int8, 3*c*c), WO: make([]int8, c*c), WPos: make([]int8, 64*c)}
		for i := range L.WQKV {
			L.WQKV[i] = int8(rng.Intn(255) - 127)
		}
		for i := range L.WO {
			L.WO[i] = int8(rng.Intn(255) - 127)
		}
		for i := range L.WPos {
			L.WPos[i] = int8(rng.Intn(255) - 127)
		}
		for i := range L.Gamma {
			L.Gamma[i] = float32(1 + rng.Float64()*0.1 - 0.05)
		}
		for i := range L.Beta {
			L.Beta[i] = float32(rng.Float64()*0.1 - 0.05)
		}
		return L
	}
	na.Layers = append(na.Layers, n.Layers[:1+2*blocks]...) // input conv + ствол
	na.Layers = append(na.Layers, mkAttn(channels, heads))
	na.Layers = append(na.Layers, n.Layers[1+2*blocks:]...) // головы
	if err := os.WriteFile("internal/netint8/testdata/net_attn.sch1", na.Serialize(), 0o644); err != nil {
		panic(err)
	}
	in := make([]float32, planes*64)
	for i := range in {
		in[i] = float32(rng.Float64())
	}
	raw := make([]byte, len(in)*4)
	for i, v := range in {
		binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(v))
	}
	if err := os.WriteFile("internal/netint8/testdata/input.bin", raw, 0o644); err != nil {
		panic(err)
	}
}
