package geometry

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

func TestSweptBoxBVBoundaryAndUnknownLab(t *testing.T) {
	id := [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	a := sweptBVPut(id, [3]float32{}, [3]float32{1, 1, 1}, 1)
	for _, tc := range []struct {
		x   float32
		hit bool
	}{{0, true}, {2, true}, {math.Nextafter32(2, 0), true}, {math.Nextafter32(2, 3), false}, {3, false}} {
		b := sweptBVPut(id, [3]float32{tc.x, 0, 0}, [3]float32{1, 1, 1}, 11)
		got, err := OverlapOrientedBoxBVIEEELab(a, b)
		if err != nil || got != tc.hit {
			t.Fatal(tc, got, err)
		}
	}
	bad := a
	binary.LittleEndian.PutUint32(bad[36:], 0)
	if _, err := OverlapOrientedBoxBVIEEELab(a, bad); !errors.Is(err, ErrSweptBoxBVLab) {
		t.Fatal(err)
	}
	for _, bits := range []uint32{0x7fc00000, 0x7f800000, 0xff800000} {
		bad = a
		binary.LittleEndian.PutUint32(bad[40:], bits)
		if _, err := OverlapOrientedBoxBVIEEELab(a, bad); !errors.Is(err, ErrSweptBoxBVLab) {
			t.Fatal(err)
		}
	}
	// Finite inputs can still overflow an executed subtraction. Unknown must
	// never become a successful geometric miss.
	a = sweptBVPut(id, [3]float32{-math.MaxFloat32, 0, 0}, [3]float32{1, 1, 1}, 1)
	b := sweptBVPut(id, [3]float32{math.MaxFloat32, 0, 0}, [3]float32{1, 1, 1}, 1)
	if _, err := OverlapOrientedBoxBVIEEELab(a, b); !errors.Is(err, ErrSweptBoxBVLab) {
		t.Fatal(err)
	}
}

func TestSweptBoxBVMaterializerAndRelativeLab(t *testing.T) {
	id := [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	box := sweptBVPut(id, [3]float32{10, 20, 30}, [3]float32{1, 2, 3}, 1)
	got, err := MaterializeSweptBoxBVIEEELab(box, Vec3{0, 0, -1}, 500)
	if err != nil {
		t.Fatal(err)
	}
	// Derived directly from 35135490, selecting row1 (largest projected
	// weight): U=(Y,X,-Z), center Z=30-250, half=(2,1,253).
	m, c, h, ok := sweptBVRead(got)
	if !ok || m != ([9]float32{0, 1, 0, 1, 0, 0, 0, 0, -1}) || c != ([3]float32{10, 20, -220}) || h != ([3]float32{2, 1, 253}) {
		t.Fatal(m, c, h, ok)
	}
	if _, err = MaterializeSweptBoxBVIEEELab(box, Vec3{0, 0, -1}, float32(math.Inf(1))); err == nil {
		t.Fatal("non-finite length accepted")
	}
	// Nonnormalized direction is consumed literally, not silently repaired.
	other, err := MaterializeSweptBoxBVIEEELab(box, Vec3{0, 0, -2}, 500)
	if err != nil || other == got {
		t.Fatal(err, "invented normalization")
	}
	a := PhysicalFrameIEEE{Basis: id, Scale: 2, Position: Vec3{1, 2, 3}}
	b := PhysicalFrameIEEE{Basis: id, Scale: -4, Position: Vec3{5, 8, 11}}
	r, err := RelativeSweptMeshFrameIEEELab(a, b)
	if err != nil || r.Basis != id || r.Position != (Vec3{2, 3, 4}) || r.Scale != -2 {
		t.Fatal(r, err)
	}
	a.Scale = 0
	if _, err = RelativeSweptMeshFrameIEEELab(a, b); err == nil {
		t.Fatal("zero inverse accepted")
	}
}

func TestSweptBoxBVHistoricalSelectorDisagreementLab(t *testing.T) {
	// Independent arithmetic boundary derived from 034/035: p=sqrt(.5)
	// rounded to f32. SIMD radius (p+0)+(p+.2)=3fce9e8c;
	// scalar ((p+p)+0)+.2=3fce9e8d. At the latter value, only the scalar
	// path admits the first face. Identity axes/tangencies do not expose it.
	p := math.Float32frombits(0x3f3504f3)
	a := sweptBVPut([9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, [3]float32{}, [3]float32{.2, 5, 5}, 1)
	b := sweptBVPut([9]float32{p, p, 0, -p, p, 0, 0, 0, 1}, [3]float32{math.Float32frombits(0x3fce9e8d), 0, 0}, [3]float32{1, 1, 1}, 1)
	fast, ef := overlapOrientedBoxBVBranch(a, b, true)
	slow, es := overlapOrientedBoxBVBranch(a, b, false)
	if ef != nil || es != nil || fast || !slow {
		t.Fatal(fast, slow, ef, es)
	}
	if _, err := OverlapOrientedBoxBVIEEELab(a, b); !errors.Is(err, ErrBoxBVSelectorUnknownLab) {
		t.Fatal("invented selector", err)
	}
}

func TestSweptBoxBVOriginalRockRootAndChildrenLab(t *testing.T) {
	files, _ := originalFreshRockFilesLab(t)
	sources, err := LoadFreshRockMeshParts1497And1498Lab(files)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := sources[1].Info()
	// Independent Native-derived034 words, conditional on this explicit
	// frameA (not a claim about World's actual primitive frame producer).
	id := [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	wantBasis := [9]uint32{0xbf4d4f30, 0xbe941dbf, 0xbf05c9f4, 0xbed48b83, 0x3f66263a, 0x3e0ebde3, 0x3edbe93f, 0x3ea85143, 0xbf575224}
	centers := [2][3]uint32{{0xbda0daec, 0xc03e7c18, 0xbfc27427}, {0xbda0daec, 0xc03e7c18, 0xc0213a13}}
	translations := [2][3]uint32{{0xbde80000, 0xc040d000, 0xbfbec980}, {0xbde80000, 0xc040d000, 0xc01f64c0}}
	for z := range centers {
		r, err := RelativeSweptMeshFrameIEEELab(PhysicalFrameIEEE{Basis: id, Scale: 1, Position: Vec3{15090.354, 14952.853, float32(144.91234) + float32(z)}}, info.Frame)
		if err != nil {
			t.Fatal(err)
		}
		for i, v := range [3]float32{r.Position.X, r.Position.Y, r.Position.Z} {
			if math.Float32bits(v) != translations[z][i] {
				t.Fatalf("T[%d,%d]=%08x", z, i, math.Float32bits(v))
			}
		}
		root, err := MaterializeCOBBRootBVIEEELab(sources[1].blob, r)
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range wantBasis {
			if got := binary.LittleEndian.Uint32(root.Box64[i*4:]); got != want {
				t.Fatalf("basis[%d]=%08x want%08x", i, got, want)
			}
		}
		for i, want := range centers[z] {
			if got := binary.LittleEndian.Uint32(root.Box64[40+i*4:]); got != want {
				t.Fatalf("center[%d,%d]=%08x want%08x", z, i, got, want)
			}
		}
		for i, want := range [3]uint32{0x4068f63e, 0x402883f4, 0x403c099e} {
			if got := binary.LittleEndian.Uint32(root.Box64[52+i*4:]); got != want {
				t.Fatalf("half[%d]=%08x", i, got)
			}
		}
		children, err := MaterializeCOBBChildrenBVIEEELab(sources[1].blob, 0, r)
		if err != nil || children[0].Node != 2 || children[1].Node != 3 || binary.LittleEndian.Uint32(children[0].Box64[36:]) != 3 || binary.LittleEndian.Uint32(children[1].Box64[36:]) != 4 {
			t.Fatal(children, err)
		}
		original := children[1]
		children[0].Box64[0] ^= 0xff
		if children[1] != original {
			t.Fatal("children alias native pool")
		}
		if _, err := MaterializeCOBBChildrenBVIEEELab(sources[1].blob, 522, r); err == nil {
			t.Fatal("leaf expanded as an internal node")
		}
	}
}
