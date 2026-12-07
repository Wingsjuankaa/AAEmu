package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

func framedBoxIEEEFixture(t testing.TB, words []uint32) *PhysicalBlob {
	t.Helper()
	raw := make([]byte, 204)
	binary.LittleEndian.PutUint32(raw, 1)
	for i, w := range words {
		binary.LittleEndian.PutUint32(raw[72+4*i:], w)
	}
	p, e := parsePhysicalBlobOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func framedBoxIEEEIdentity() PhysicalFrameIEEE {
	return PhysicalFrameIEEE{Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
}
func framedBoxIEEEWords() []uint32 {
	return []uint32{0x3f800000, 0, 0, 0, 0x3f800000, 0, 0, 0, 0x3f800000, 1, 0, 0, 0, 0x3f800000, 0x3f800000, 0x3f800000}
}
func framedBoxIEEEFloat(w uint32) float32 { return math.Float32frombits(w) }
func framedBoxIEEEFrame(w []uint32) PhysicalFrameIEEE {
	f := PhysicalFrameIEEE{Position: Vec3{framedBoxIEEEFloat(w[0]), framedBoxIEEEFloat(w[1]), framedBoxIEEEFloat(w[2])}, Scale: framedBoxIEEEFloat(w[12])}
	for i := range f.Basis {
		f.Basis[i] = framedBoxIEEEFloat(w[i+3])
	}
	return f
}
func framedBoxIEEERay(w []uint32) PhysicalRayIEEE {
	return PhysicalRayIEEE{Vec3{framedBoxIEEEFloat(w[0]), framedBoxIEEEFloat(w[1]), framedBoxIEEEFloat(w[2])}, Vec3{framedBoxIEEEFloat(w[3]), framedBoxIEEEFloat(w[4]), framedBoxIEEEFloat(w[5])}}
}
func framedBoxIEEERayWords(r PhysicalRayIEEE) []uint32 {
	return []uint32{math.Float32bits(r.Origin.X), math.Float32bits(r.Origin.Y), math.Float32bits(r.Origin.Z), math.Float32bits(r.Delta.X), math.Float32bits(r.Delta.Y), math.Float32bits(r.Delta.Z)}
}
func TestFramedBoxRayIEEEDerivedInstructions(t *testing.T) {
	path := os.Getenv("ZONEGO_FRAMED_BOX_VECTORS")
	if path == "" {
		t.Skip("instruction corpus supplied by focused proof")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(raw)
	if hex.EncodeToString(h[:]) != os.Getenv("ZONEGO_FRAMED_BOX_VECTORS_SHA") {
		t.Fatal("corpus SHA")
	}
	var corpus struct {
		Cases []struct {
			Name            string
			Box             []uint32 `json:"box_words"`
			Frame           []uint32 `json:"frame_words"`
			Ray             []uint32 `json:"ray_words"`
			Status          string
			WorldBox        []uint32 `json:"world_box_words"`
			WorldRay        []uint32 `json:"world_ray_words"`
			LeafStatus      string   `json:"leaf_status"`
			LeafOutput      []uint32 `json:"leaf_output"`
			DerivedFraction *uint32  `json:"derived_fraction"`
		}
	}
	if e = json.Unmarshal(raw, &corpus); e != nil {
		t.Fatal(e)
	}
	if len(corpus.Cases) < 900 {
		t.Fatal("incomplete corpus")
	}
	hits := 0
	for _, c := range corpus.Cases {
		p := framedBoxIEEEFixture(t, c.Box)
		before := append([]byte(nil), p.data...)
		out, hit, err := IntersectFramedBoxRayIEEELab(p, framedBoxIEEEFrame(c.Frame), framedBoxIEEERay(c.Ray))
		switch c.Status {
		case "input":
			if !errors.Is(err, ErrFramedBoxRayIEEENonFiniteInput) {
				t.Fatalf("%s: %v", c.Name, err)
			}
		case "intermediate":
			if !errors.Is(err, ErrFramedBoxRayIEEENonFiniteIntermediate) {
				t.Fatalf("%s: %v", c.Name, err)
			}
		case "ok":
			if err != nil {
				t.Fatalf("%s: %v", c.Name, err)
			}
			wb := make([]uint32, 16)
			for i := range wb {
				wb[i] = binary.LittleEndian.Uint32(out.WorldBox64[4*i:])
			}
			if !reflect.DeepEqual(wb, c.WorldBox) || !reflect.DeepEqual(framedBoxIEEERayWords(out.WorldRay), c.WorldRay) {
				t.Fatalf("%s materialization\nbox got%08x want%08x\nray got%08x want%08x", c.Name, wb, c.WorldBox, framedBoxIEEERayWords(out.WorldRay), c.WorldRay)
			}
			if hit != (c.LeafStatus == "hit") {
				t.Fatalf("%s hit%v want%s", c.Name, hit, c.LeafStatus)
			}
			if hit {
				hits++
				if c.DerivedFraction == nil || math.Float32bits(out.NativeLeaf.DerivedFraction) != *c.DerivedFraction || !out.NativeLeaf.FractionDerived {
					t.Fatalf("%s derived fraction", c.Name)
				}
				got := out.NativeLeaf.RawOutputWords()
				if !reflect.DeepEqual(got[:], c.LeafOutput) {
					t.Fatalf("%s leaf got%08x want%08x", c.Name, got, c.LeafOutput)
				}
			}
		default:
			t.Fatal(c.Status)
		}
		if !reflect.DeepEqual(before, p.data) {
			t.Fatal("blob mutated")
		}
	}
	if hits < 30 {
		t.Fatal("insufficient hits")
	}
	t.Logf("compared %d instruction-derived cases; %d hits", len(corpus.Cases), hits)
}
func TestFramedBoxRayIEEEBoundariesOwnership(t *testing.T) {
	words := framedBoxIEEEWords()
	p := framedBoxIEEEFixture(t, words)
	frame := framedBoxIEEEIdentity()
	for i, r := range []PhysicalRayIEEE{{Vec3{-2, 0, 0}, Vec3{4, 0, 0}}, {Vec3{0, 0, 0}, Vec3{2, 0, 0}}, {Vec3{-2, 1, 1}, Vec3{1, 0, 0}}, {Vec3{-2, 0, 0}, Vec3{1, 0, 0}}} {
		out, hit, e := IntersectFramedBoxRayIEEELab(p, frame, r)
		if e != nil || hit != (i != 2) {
			t.Fatalf("boundary %v hit%v err%v", r, hit, e)
		}
		if out.NativeLeaf.Points[0].X != out.NativeLeaf.Points[1].X {
			t.Fatal("point repetition")
		}
	}
	if _, _, e := IntersectFramedBoxRayIEEELab(nil, frame, PhysicalRayIEEE{}); !errors.Is(e, ErrFramedBoxRayIEEEProfile) {
		t.Fatal(e)
	}
	if _, _, e := IntersectFramedBoxRayIEEELab(&PhysicalBlob{kind: PhysicalTriMesh}, frame, PhysicalRayIEEE{}); !errors.Is(e, ErrFramedBoxRayIEEEProfile) {
		t.Fatal(e)
	}
	// Orientation zero ignores even nonfinite archived basis, as the branch does.
	words[9] = 0
	for i := 0; i < 9; i++ {
		words[i] = 0x7fc12345
	}
	unused := framedBoxIEEEFixture(t, words)
	if _, _, e := IntersectFramedBoxRayIEEELab(unused, frame, PhysicalRayIEEE{Vec3{-2, 0, 0}, Vec3{4, 0, 0}}); e != nil {
		t.Fatal(e)
	}
	words[9] = 1
	consumed := framedBoxIEEEFixture(t, words)
	if _, _, e := IntersectFramedBoxRayIEEELab(consumed, frame, PhysicalRayIEEE{}); !errors.Is(e, ErrFramedBoxRayIEEENonFiniteInput) {
		t.Fatal(e)
	}
	// Default identity-ray operations turn the all-negative-zero origin into +0.
	z := math.Float32frombits(0x80000000)
	out, _, e := IntersectFramedBoxRayIEEELab(p, frame, PhysicalRayIEEE{Vec3{z, z, z}, Vec3{z, z, z}})
	if e != nil || math.Float32bits(out.WorldRay.Origin.X) != 0 {
		t.Fatalf("identity ray signed zero %v %v", out.WorldRay, e)
	}
	for _, sc := range []float32{0, z, -1} {
		f := frame
		f.Scale = sc
		if _, _, e := IntersectFramedBoxRayIEEELab(p, f, PhysicalRayIEEE{}); e != nil {
			t.Fatal(e)
		}
	}
	// Public SHA-verified load owns its input, and detached results cannot mutate it.
	path := filepath.Join(t.TempDir(), "box.bin")
	if e := os.WriteFile(path, p.data, 0600); e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(p.data)
	owned, e := LoadPhysicalBlob(path, hex.EncodeToString(sum[:]))
	if e != nil {
		t.Fatal(e)
	}
	want, hit, e := IntersectFramedBoxRayIEEELab(owned, frame, PhysicalRayIEEE{Vec3{-2, 0, 0}, Vec3{4, 0, 0}})
	if e != nil || !hit {
		t.Fatal(e)
	}
	detached := want
	detached.WorldBox64[0] ^= 255
	if e := os.WriteFile(path, []byte{0}, 0600); e != nil {
		t.Fatal(e)
	}
	got, _, e := IntersectFramedBoxRayIEEELab(owned, frame, PhysicalRayIEEE{Vec3{-2, 0, 0}, Vec3{4, 0, 0}})
	if e != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("ownership", e)
	}
}
func TestFramedBoxRayIEEENoAllocShare(t *testing.T) {
	p := framedBoxIEEEFixture(t, framedBoxIEEEWords())
	f := framedBoxIEEEIdentity()
	r := PhysicalRayIEEE{Vec3{-2, 0, 0}, Vec3{4, 0, 0}}
	want, hit, err := IntersectFramedBoxRayIEEELab(p, f, r)
	if err != nil || !hit {
		t.Fatal(err)
	}
	if n := testing.AllocsPerRun(100, func() { _, _, _ = IntersectFramedBoxRayIEEELab(p, f, r) }); n != 0 {
		t.Fatalf("allocs %v", n)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 64; j++ {
				got, ok, e := IntersectFramedBoxRayIEEELab(p, f, r)
				if e != nil || !ok || !reflect.DeepEqual(got, want) {
					t.Error("shared query", e)
					return
				}
			}
		}()
	}
	wg.Wait()
}
func FuzzFramedBoxRayIEEE(f *testing.F) {
	f.Add([]byte{0, 0, 128, 63, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) < 4 {
			return
		}
		w := framedBoxIEEEWords()
		frame := framedBoxIEEEIdentity()
		ray := PhysicalRayIEEE{Vec3{-2, 0, 0}, Vec3{4, 0, 0}}
		for i := 0; i+4 <= len(b) && i/4 < 35; i += 4 {
			v := binary.LittleEndian.Uint32(b[i:])
			k := i / 4
			if k < 16 {
				w[k] = v
			} else if k < 25 {
				frame.Basis[k-16] = math.Float32frombits(v)
			} else if k == 25 {
				frame.Scale = math.Float32frombits(v)
			} else if k < 29 {
				p := []*float32{&frame.Position.X, &frame.Position.Y, &frame.Position.Z}
				*p[k-26] = math.Float32frombits(v)
			} else {
				p := []*float32{&ray.Origin.X, &ray.Origin.Y, &ray.Origin.Z, &ray.Delta.X, &ray.Delta.Y, &ray.Delta.Z}
				*p[k-29] = math.Float32frombits(v)
			}
		}
		p := framedBoxIEEEFixture(t, w)
		before := append([]byte(nil), p.data...)
		a, h, e := IntersectFramedBoxRayIEEELab(p, frame, ray)
		c, k, g := IntersectFramedBoxRayIEEELab(p, frame, ray)
		if (e == nil) != (g == nil) || h != k || (e == nil && !reflect.DeepEqual(a, c)) || !reflect.DeepEqual(before, p.data) {
			t.Fatal("determinism/immutability")
		}
	})
}

// A zero-value exported type is publicly constructible but has no verified stream.
func TestFramedBoxRayIEEERejectZeroValueBlob(t *testing.T) {
	p := &PhysicalBlob{}
	if _, hit, err := IntersectFramedBoxRayIEEELab(p, framedBoxIEEEIdentity(), PhysicalRayIEEE{}); hit || !errors.Is(err, ErrFramedBoxRayIEEEProfile) {
		t.Fatalf("zero-value unverified blob: hit=%v err=%v", hit, err)
	}
}
