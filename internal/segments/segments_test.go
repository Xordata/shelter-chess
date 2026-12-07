package segments

import (
	"bytes"
	"math/rand"
	"testing"
)

func mkGame(rng *rand.Rand, npos int) Game {
	g := Game{Result: uint8(rng.Intn(3))}
	for i := 0; i < npos; i++ {
		pl := make([]uint64, 17)
		for j := range pl {
			pl[j] = rng.Uint64()
		}
		ents := make([]Entry, rng.Intn(30))
		for k := range ents {
			ents[k] = Entry{Idx: uint16(rng.Intn(4096)), P: float32(rng.Float64())}
		}
		g.Pos = append(g.Pos, Position{Planes: pl, Policy: ents, Value: float32(rng.Float64()*2 - 1), Move: uint16(rng.Intn(4096))})
	}
	return g
}

func TestRoundtrip(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	games := []Game{mkGame(rng, 5), mkGame(rng, 0), mkGame(rng, 40)}
	meta := []byte(`{"worker":"test","net":"none"}`)
	var buf bytes.Buffer
	if err := Write(&buf, 17, meta, games); err != nil {
		t.Fatal(err)
	}
	planes, metaGot, got, err := Read(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if planes != 17 || string(metaGot) != string(meta) || len(got) != len(games) {
		t.Fatalf("header mismatch: planes=%d meta=%q games=%d", planes, metaGot, len(got))
	}
	for g := range games {
		if got[g].Result != games[g].Result || len(got[g].Pos) != len(games[g].Pos) {
			t.Fatalf("game %d header", g)
		}
		for i := range games[g].Pos {
			a, b := games[g].Pos[i], got[g].Pos[i]
			if a.Value != b.Value || a.Move != b.Move || len(a.Policy) != len(b.Policy) {
				t.Fatalf("game %d pos %d", g, i)
			}
			for j := range a.Planes {
				if a.Planes[j] != b.Planes[j] {
					t.Fatalf("planes bit mismatch g%d p%d w%d", g, i, j)
				}
			}
			for j := range a.Policy {
				if a.Policy[j] != b.Policy[j] {
					t.Fatalf("policy mismatch g%d p%d e%d", g, i, j)
				}
			}
		}
	}
}

func TestCorruptionDetected(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	var buf bytes.Buffer
	if err := Write(&buf, 17, nil, []Game{mkGame(rng, 3)}); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	data[len(data)/2] ^= 0x40 // бит в теле
	if _, _, _, err := Read(data); err != ErrSSG1 {
		t.Fatal("corrupted body must fail CRC")
	}
	data = buf.Bytes()
	data[3] ^= 1 // бит в magic
	if _, _, _, err := Read(data); err != ErrSSG1 {
		t.Fatal("bad magic must fail")
	}
}

func TestPackPlanes(t *testing.T) {
	in := make([]float32, 17*64)
	in[0] = 1
	in[64+5] = 1
	in[16*64+63] = 1
	bits := PackPlanes(in)
	if len(bits) != 17 {
		t.Fatalf("len %d", len(bits))
	}
	if bits[0] != 1 || bits[1] != 1<<5 || bits[16] != 1<<63 {
		t.Fatalf("bits %v", bits)
	}
	back := UnpackPlanes(bits)
	for i := range in {
		if in[i] != back[i] {
			t.Fatalf("unpack mismatch at %d", i)
		}
	}
}
