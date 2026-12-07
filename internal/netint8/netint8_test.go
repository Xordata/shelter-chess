package netint8

import (
	"encoding/binary"
	"encoding/json"
	"math"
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

// Фикстура: сеть со случайными весами против независимого Python-референса.
func TestFixtureVsPython(t *testing.T) {
	dir := filepath.Join("testdata")
	data, err := os.ReadFile(filepath.Join(dir, "net_small.sch1"))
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
	expRaw, err := os.ReadFile(filepath.Join(dir, "expected.json"))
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
