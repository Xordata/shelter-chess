package netint8

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

// mkNet — сеть из готовых слоёв (геометрия согласована с порядком графа).
func mkNet(planes, channels, blocks, headch int, layers []Layer) *Net {
	return &Net{Planes: planes, Channels: channels, Blocks: blocks, HeadCh: headch, Layers: layers}
}

func convLayer(in, out int, ws float32, bias []float32, w []int8) Layer {
	return Layer{Kind: KindConv3, In: in, Out: out, WScale: ws, Bias: bias, W: w}
}

// Identity: 1→1 conv с центральным отводом 1 — выход равен входу.
// Policy FC нулевой (bias 0) → все логиты 0; value: bias 0.5 → tanh(0.5).
func TestIdentityNet(t *testing.T) {
	idw := make([]int8, 9)
	idw[4] = 1 // kr=1,kc=1
	z := make([]int8, 9)
	pfc := make([]int8, PolicySize)
	vfc1 := make([]int8, 64)
	n := mkNet(1, 1, 0, 1, []Layer{
		convLayer(1, 1, 1, []float32{0}, idw),
		convLayer(1, 1, 1, []float32{0}, z), // policy conv (нули)
		{Kind: KindFC, In: 1, Out: PolicySize, WScale: 1, Bias: make([]float32, PolicySize), W: pfc},
		convLayer(1, 1, 1, []float32{0}, z), // value conv
		{Kind: KindFC, In: 1, Out: 64, WScale: 1, Bias: make([]float32, 64), W: vfc1},
		{Kind: KindFC, In: 64, Out: 1, WScale: 1, Bias: []float32{0.5}, W: make([]int8, 64)},
	})
	in := make([]float32, 64)
	in[36] = 1 // e4
	in[8] = 1  // a2
	pol, val := n.Forward(in)
	if len(pol) != PolicySize {
		t.Fatalf("policy size %d", len(pol))
	}
	for _, v := range pol {
		if v != 0 {
			t.Fatalf("policy not zero: %v", v)
		}
	}
	if math.Abs(val-math.Tanh(0.5)) > 1e-9 {
		t.Fatalf("value %v want %v", val, math.Tanh(0.5))
	}
	// GAP напрямую: две единицы из 64.
	g := gap(in, 1)
	if math.Abs(float64(g[0])-2.0/64) > 1e-9 {
		t.Fatalf("gap %v", g[0])
	}
}

func TestParseRoundtrip(t *testing.T) {
	idw := make([]int8, 9)
	idw[4] = 1
	z := make([]int8, 9)
	n := mkNet(1, 1, 0, 1, []Layer{
		convLayer(1, 1, 0.5, []float32{0.25}, idw),
		convLayer(1, 1, 1, []float32{0}, z),
		{Kind: KindFC, In: 1, Out: PolicySize, WScale: 1, Bias: make([]float32, PolicySize), W: make([]int8, PolicySize)},
		convLayer(1, 1, 1, []float32{0}, z),
		{Kind: KindFC, In: 1, Out: 64, WScale: 1, Bias: make([]float32, 64), W: make([]int8, 64)},
		{Kind: KindFC, In: 64, Out: 1, WScale: 1, Bias: []float32{0}, W: make([]int8, 64)},
	})
	data := n.Serialize()
	got, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Layers[0].WScale != 0.5 || got.Layers[0].Bias[0] != 0.25 || got.Layers[0].W[4] != 1 {
		t.Fatalf("roundtrip mismatch: %+v", got.Layers[0])
	}
	if _, err := Parse(data[:len(data)-3]); err != ErrSCH1 {
		t.Fatal("truncated file must fail")
	}
	if _, err := Parse([]byte("XXXX....")); err != ErrSCH1 {
		t.Fatal("bad magic must fail")
	}
}

type expected struct {
	Value  float64   `json:"value"`
	Policy []float64 `json:"policy"`
}

// attn с нулевым wo: y = x + 0 — тождество (остаток без проекции).
func TestAttnZeroIdentity(t *testing.T) {
	const C = 4
	L := &Layer{Kind: KindAttn, In: C, Out: C, Heads: 2,
		WScale: 1, OScale: 1, PosScale: 1,
		Gamma: ones(C), Beta: make([]float32, C),
		WQKV: make([]int8, 3*C*C), WO: make([]int8, C*C), WPos: make([]int8, 64*C)}
	x := make([]float32, C*64)
	rng := rand.New(rand.NewSource(1))
	for i := range x {
		x[i] = float32(rng.Float64()*2 - 1)
	}
	y := attnBlock(x, L)
	for i := range x {
		if y[i] != x[i] {
			t.Fatalf("zero-wo attn must be identity at %d: %v vs %v", i, y[i], x[i])
		}
	}
}

func ones(n int) []float32 {
	v := make([]float32, n)
	for i := range v {
		v[i] = 1
	}
	return v
}

// v2-сеть с attn: serialize→parse без потерь; v1-байты с attn-kind'ом отвергаются.
func TestParseRoundtripV2(t *testing.T) {
	const C = 4
	mk := func(n int) []int8 {
		w := make([]int8, n)
		for i := range w {
			w[i] = int8(i%255 - 127)
		}
		return w
	}
	layers := []Layer{
		convLayer(1, C, 0.5, make([]float32, C), mk(9*C)),
		{Kind: KindAttn, In: C, Out: C, Heads: 2, WScale: 0.003, OScale: 0.004, PosScale: 0.005,
			Gamma: ones(C), Beta: make([]float32, C),
			WQKV: mk(3 * C * C), WO: mk(C * C), WPos: mk(64 * C)},
		convLayer(C, 1, 0.5, []float32{0}, mk(9*C)),
		{Kind: KindFC, In: 1, Out: PolicySize, WScale: 1, Bias: make([]float32, PolicySize), W: make([]int8, PolicySize)},
		convLayer(C, 1, 0.5, []float32{0}, mk(9*C)),
		{Kind: KindFC, In: 1, Out: 64, WScale: 1, Bias: make([]float32, 64), W: make([]int8, 64)},
		{Kind: KindFC, In: 64, Out: 1, WScale: 1, Bias: []float32{0}, W: make([]int8, 64)},
	}
	n := &Net{Version: 2, Planes: 1, Channels: C, Blocks: 0, HeadCh: 1, Layers: layers}
	data := n.Serialize()
	got, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 2 || got.Layers[1].Kind != KindAttn || got.Layers[1].Heads != 2 ||
		got.Layers[1].OScale != 0.004 || got.Layers[1].WPos[7] != n.Layers[1].WPos[7] {
		t.Fatalf("v2 roundtrip mismatch: %+v", got.Layers[1])
	}
	// подмена версии у attn-слоя (v1 с attn) должна ловиться
	bad := make([]byte, len(data))
	copy(bad, data)
	binary.LittleEndian.PutUint32(bad[4:], 1)
	if _, err := Parse(bad); err != ErrSCH1 {
		t.Fatal("v1 with attn layer must fail")
	}
}

// fixtureVsPython — сеть из фикстуры против независимого Python-референса.
func fixtureVsPython(t *testing.T, netFile, expFile string) {
	t.Helper()
	dir := filepath.Join("testdata")
	data, err := os.ReadFile(filepath.Join(dir, netFile))
	if err != nil {
		t.Skip("run cmd/sch1gen + training/ref_forward.py first")
	}
	n, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "input.bin"))
	if err != nil {
		t.Fatal(err)
	}
	in := make([]float32, len(raw)/4)
	for i := range in {
		in[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	expRaw, err := os.ReadFile(filepath.Join(dir, expFile))
	if err != nil {
		t.Fatal(err)
	}
	var exp expected
	if err := json.Unmarshal(expRaw, &exp); err != nil {
		t.Fatal(err)
	}
	pol, val := n.Forward(in)
	if math.Abs(val-exp.Value) > 1e-4*math.Max(1, math.Abs(exp.Value)) {
		t.Fatalf("value %v want %v", val, exp.Value)
	}
	maxd := 0.0
	for i, v := range pol {
		d := math.Abs(v - exp.Policy[i])
		rel := d / math.Max(1, math.Abs(exp.Policy[i]))
		if rel > maxd {
			maxd = rel
		}
	}
	if maxd > 1e-4 {
		t.Fatalf("policy max rel diff %v", maxd)
	}
}

// Фикстура: сеть со случайными весами против независимого Python-референса.
func TestFixtureVsPython(t *testing.T) {
	fixtureVsPython(t, "net_small.sch1", "expected.json")
}

// Фикстура v2: attn-сеть против независимого Python-референса.
func TestAttnFixtureVsPython(t *testing.T) {
	fixtureVsPython(t, "net_attn.sch1", "expected_attn.json")
}
