package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"sync"
	"testing"
)

func physicalFrameTestIdentity() PhysicalFrameIEEE {
	return PhysicalFrameIEEE{Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
}
func physicalFrameTestInputs() (PhysicalPoseIEEE, PhysicalPartPoseIEEE) {
	return PhysicalPoseIEEE{Vec3{10, 20, 30}, [4]float32{0, 0, 0, 1}}, PhysicalPartPoseIEEE{Vec3{1, 2, 3}, [4]float32{0, 0, 0, 1}, -2}
}
func physicalFrameTestWords(v Vec3) []uint32 {
	return []uint32{math.Float32bits(v.X), math.Float32bits(v.Y), math.Float32bits(v.Z)}
}
func physicalFrameTestRun(op string, x []uint32) ([]uint32, error) {
	f := func(i int) float32 { return math.Float32frombits(x[i]) }
	v := func(i int) Vec3 { return Vec3{f(i), f(i + 1), f(i + 2)} }
	if op == "compose" {
		if len(x) != 15 {
			panic("compose words")
		}
		e := PhysicalPoseIEEE{v(0), [4]float32{f(3), f(4), f(5), f(6)}}
		p := PhysicalPartPoseIEEE{v(7), [4]float32{f(10), f(11), f(12), f(13)}, f(14)}
		r, err := ComposePhysicalFrameIEEELab(e, p)
		if err != nil {
			return nil, err
		}
		out := make([]uint32, 0, 17)
		for _, w := range r.Quaternion {
			out = append(out, math.Float32bits(w))
		}
		out = append(out, physicalFrameTestWords(r.Frame.Position)...)
		for _, w := range r.Frame.Basis {
			out = append(out, math.Float32bits(w))
		}
		return append(out, math.Float32bits(r.Frame.Scale)), nil
	}
	if len(x) != 19 {
		panic("frame words")
	}
	frame := PhysicalFrameIEEE{Position: v(0), Scale: f(12)}
	for i := range frame.Basis {
		frame.Basis[i] = f(i + 3)
	}
	if op == "contact" {
		r, err := PhysicalFrameContactToWorldIEEELab(frame, PhysicalContactIEEE{v(13), v(16)})
		if err != nil {
			return nil, err
		}
		return append(physicalFrameTestWords(r.Point), physicalFrameTestWords(r.Normal)...), nil
	}
	var r PhysicalRayIEEE
	var err error
	switch op {
	case "world":
		r, err = PhysicalFrameRayToWorldIEEELab(frame, PhysicalRayIEEE{v(13), v(16)})
	case "local":
		r, err = PhysicalFrameRayToLocalIEEELab(frame, PhysicalRayIEEE{v(13), v(16)})
	default:
		panic("operation")
	}
	if err != nil {
		return nil, err
	}
	return append(physicalFrameTestWords(r.Origin), physicalFrameTestWords(r.Delta)...), nil
}

func TestPhysicalFrameIEEEExplicitPoseAndForward(t *testing.T) {
	e, p := physicalFrameTestInputs()
	beforeE, beforeP := e, p
	r, err := ComposePhysicalFrameIEEELab(e, p)
	if err != nil || r.Quaternion != [4]float32{0, 0, 0, 1} || r.Frame.Position != (Vec3{11, 22, 33}) || r.Frame.Basis != physicalFrameTestIdentity().Basis || r.Frame.Scale != -2 {
		t.Fatal(r, err)
	}
	ray := PhysicalRayIEEE{Vec3{1, 2, 3}, Vec3{2, -1, 0}}
	world, err := PhysicalFrameRayToWorldIEEELab(r.Frame, ray)
	if err != nil || world.Origin != (Vec3{9, 18, 27}) || world.Delta != (Vec3{-4, 2, 0}) {
		t.Fatal(world, err)
	}
	local, err := PhysicalFrameRayToLocalIEEELab(r.Frame, world)
	if err != nil || local != ray {
		t.Fatal(local, err)
	}
	hit, err := PhysicalFrameContactToWorldIEEELab(r.Frame, PhysicalContactIEEE{ray.Origin, Vec3{0, 0, 2}})
	if err != nil || hit.Point != world.Origin || hit.Normal != (Vec3{0, 0, 2}) {
		t.Fatal("no scale or normalization of normal", hit, err)
	}
	e.Quaternion = [4]float32{0, 0, 1, 0}
	p.Scale = 2
	r, err = ComposePhysicalFrameIEEELab(e, p)
	if err != nil || r.Frame.Position != (Vec3{9, 18, 33}) || r.Frame.Basis != [9]float32{-1, 0, 0, 0, -1, 0, 0, 0, 1} || r.Frame.Scale != 2 {
		t.Fatal("rotated part position/no duplicated entity scale", r, err)
	}
	rotE, rotP := e, p
	r.Frame.Basis[0] = 999
	r.Quaternion[0] = 999
	if e != rotE || p != rotP {
		t.Fatal("output aliases inputs")
	}
	e, p = beforeE, beforeP
	// The explicit nonorthogonal frame deliberately proves transpose semantics.
	frame := physicalFrameTestIdentity()
	frame.Basis = [9]float32{2, 0, 0, 0, 3, 0, 0, 0, 4}
	frame.Scale = 2
	local, err = PhysicalFrameRayToLocalIEEELab(frame, PhysicalRayIEEE{Vec3{1, 1, 1}, Vec3{1, 1, 1}})
	if err != nil || local.Origin != (Vec3{1, 1.5, 2}) || local.Delta != local.Origin {
		t.Fatal("transpose, not general inverse", local, err)
	}
}

func TestPhysicalFrameIEEEFiniteErrorsAndZeroScale(t *testing.T) {
	e, p := physicalFrameTestInputs()
	negativeZero := math.Float32frombits(0x80000000)
	p.Scale = negativeZero
	r, err := ComposePhysicalFrameIEEELab(e, p)
	if err != nil || math.Float32bits(r.Frame.Scale) != 0x80000000 {
		t.Fatal("scale bits", r, err)
	}
	ray := PhysicalRayIEEE{Vec3{1, 2, 3}, Vec3{1, 2, 3}}
	if _, err = PhysicalFrameRayToWorldIEEELab(r.Frame, ray); err != nil {
		t.Fatal(err)
	}
	if _, err = PhysicalFrameContactToWorldIEEELab(r.Frame, PhysicalContactIEEE{ray.Origin, ray.Delta}); err != nil {
		t.Fatal(err)
	}
	if _, err = PhysicalFrameRayToLocalIEEELab(r.Frame, ray); !errors.Is(err, ErrPhysicalFrameIEEEZeroScale) {
		t.Fatal(err)
	}
	frame := physicalFrameTestIdentity()
	frame.Scale = math.SmallestNonzeroFloat32
	if _, err = PhysicalFrameRayToLocalIEEELab(frame, ray); !errors.Is(err, ErrPhysicalFrameIEEENonFiniteIntermediate) {
		t.Fatal("inverse overflow", err)
	}
	e, p = physicalFrameTestInputs()
	e.Quaternion[0] = float32(math.Inf(1))
	if _, err = ComposePhysicalFrameIEEELab(e, p); !errors.Is(err, ErrPhysicalFrameIEEENonFiniteInput) {
		t.Fatal(err)
	}
	e, p = physicalFrameTestInputs()
	e.Quaternion[0] = math.MaxFloat32
	p.Quaternion[3] = math.MaxFloat32
	if _, err = ComposePhysicalFrameIEEELab(e, p); !errors.Is(err, ErrPhysicalFrameIEEENonFiniteIntermediate) {
		t.Fatal(err)
	}
	frame = physicalFrameTestIdentity()
	frame.Basis[1] = float32(math.NaN())
	if _, err = PhysicalFrameRayToWorldIEEELab(frame, ray); !errors.Is(err, ErrPhysicalFrameIEEENonFiniteInput) {
		t.Fatal(err)
	}
	if _, err = PhysicalFrameRayToLocalIEEELab(frame, ray); !errors.Is(err, ErrPhysicalFrameIEEENonFiniteInput) {
		t.Fatal(err)
	}
	if _, err = PhysicalFrameContactToWorldIEEELab(frame, PhysicalContactIEEE{}); !errors.Is(err, ErrPhysicalFrameIEEENonFiniteInput) {
		t.Fatal(err)
	}
	frame = physicalFrameTestIdentity()
	frame.Basis[0] = 2
	frame.Scale = 0
	ray.Origin.X = math.MaxFloat32
	if _, err = PhysicalFrameRayToWorldIEEELab(frame, ray); !errors.Is(err, ErrPhysicalFrameIEEENonFiniteIntermediate) {
		t.Fatal("intermediate overflow before zero scale", err)
	}
	// Nonunit and zero quaternions are not repaired or rejected by an invented gate.
	e, p = physicalFrameTestInputs()
	e.Quaternion = [4]float32{}
	p.Quaternion = [4]float32{}
	r, err = ComposePhysicalFrameIEEELab(e, p)
	if err != nil || r.Quaternion != [4]float32{} || r.Frame.Basis != physicalFrameTestIdentity().Basis {
		t.Fatal("zero quaternion preserved", r, err)
	}
}

func TestPhysicalFrameIEEESharedZeroAllocation(t *testing.T) {
	e, p := physicalFrameTestInputs()
	beforeE, beforeP := e, p
	run := func() {
		r, err := ComposePhysicalFrameIEEELab(e, p)
		if err != nil {
			panic(err)
		}
		ray := PhysicalRayIEEE{Vec3{1, 2, 3}, Vec3{2, -1, 0}}
		w, err := PhysicalFrameRayToWorldIEEELab(r.Frame, ray)
		if err != nil {
			panic(err)
		}
		if _, err = PhysicalFrameRayToLocalIEEELab(r.Frame, w); err != nil {
			panic(err)
		}
		if _, err = PhysicalFrameContactToWorldIEEELab(r.Frame, PhysicalContactIEEE{ray.Origin, ray.Delta}); err != nil {
			panic(err)
		}
	}
	if a := testing.AllocsPerRun(100, run); a != 0 {
		t.Fatal("per composition+three projections", a)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				run()
			}
		}()
	}
	wg.Wait()
	if e != beforeE || p != beforeP {
		t.Fatal("shared inputs mutated")
	}
}

func TestPhysicalFrameIEEEIndependentInstructionCorpus(t *testing.T) {
	path := os.Getenv("ZONEGO_PHYSICAL_FRAME_VECTORS")
	if path == "" {
		t.Skip("optional exact instruction-derived frame corpus")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	if want := os.Getenv("ZONEGO_PHYSICAL_FRAME_VECTOR_SHA"); want == "" || hex.EncodeToString(digest[:]) != want {
		t.Fatal("required corpus SHA")
	}
	var c struct {
		Schema       int    `json:"schema_version"`
		Method       string `json:"method_sha256"`
		Count        int    `json:"case_count"`
		Mixed        int    `json:"mixed_basis_vs_all_f32_discriminators"`
		Instructions int    `json:"instruction_addresses_covered"`
		Cases        []struct {
			Op, Name, Status string
			Input            []uint32 `json:"input_words"`
			Output           []uint32 `json:"output_words"`
		} `json:"cases"`
	}
	if err = json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if c.Schema != 1 || c.Method != "e1bbc5cdc2bba3b9940d17c6d6b5b159bbcb8eaa4b3f49b33c9ac1f0e1e03682" || c.Count != 1728 || len(c.Cases) != 1728 || c.Mixed != 241 || c.Instructions != 415 {
		t.Fatal("corpus provenance/scope")
	}
	counts := map[string]int{}
	for i, v := range c.Cases {
		got, e := physicalFrameTestRun(v.Op, v.Input)
		counts[v.Status]++
		switch v.Status {
		case "ok":
			if e != nil || !reflect.DeepEqual(got, v.Output) {
				t.Fatalf("case%d %s/%s: got%08x err%v want%08x", i, v.Op, v.Name, got, e, v.Output)
			}
		case "input":
			if !errors.Is(e, ErrPhysicalFrameIEEENonFiniteInput) {
				t.Fatal(i, v.Op, e)
			}
		case "intermediate":
			if !errors.Is(e, ErrPhysicalFrameIEEENonFiniteIntermediate) {
				t.Fatal(i, v.Op, e)
			}
		case "zero_scale":
			if !errors.Is(e, ErrPhysicalFrameIEEEZeroScale) {
				t.Fatal(i, v.Op, e)
			}
		default:
			t.Fatal(v.Status)
		}
	}
	if !reflect.DeepEqual(counts, map[string]int{"ok": 1430, "input": 60, "intermediate": 116, "zero_scale": 122}) {
		t.Fatal(counts)
	}
}

func FuzzPhysicalFrameIEEE(f *testing.F) {
	seed := make([]byte, 76)
	for i := 0; i < 19; i++ {
		binary.LittleEndian.PutUint32(seed[i*4:], math.Float32bits(1))
	}
	f.Add(seed, uint8(0))
	f.Add(make([]byte, 76), uint8(1))
	f.Fuzz(func(t *testing.T, b []byte, which uint8) {
		if len(b) != 76 {
			return
		}
		words := make([]uint32, 19)
		for i := range words {
			words[i] = binary.LittleEndian.Uint32(b[i*4:])
		}
		op := []string{"compose", "world", "local", "contact"}[which%4]
		if op == "compose" {
			words = words[:15]
		}
		got, e := physicalFrameTestRun(op, words)
		if e != nil {
			if !errors.Is(e, ErrPhysicalFrameIEEENonFiniteInput) && !errors.Is(e, ErrPhysicalFrameIEEENonFiniteIntermediate) && !errors.Is(e, ErrPhysicalFrameIEEEZeroScale) {
				t.Fatal(e)
			}
			return
		}
		for _, w := range got {
			if !physicalFrameFinite(math.Float32frombits(w)) {
				t.Fatal(op, got)
			}
		}
	})
}
