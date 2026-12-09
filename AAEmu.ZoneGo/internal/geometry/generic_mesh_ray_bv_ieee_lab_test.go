package geometry

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

func bvTestRayBitsLab(r PhysicalRayIEEE) [6]uint32 {
	return [6]uint32{math.Float32bits(r.Origin.X), math.Float32bits(r.Origin.Y), math.Float32bits(r.Origin.Z), math.Float32bits(r.Delta.X), math.Float32bits(r.Delta.Y), math.Float32bits(r.Delta.Z)}
}

func TestGenericMeshRayBVOriginalObstacleIndependentGraphLab(t *testing.T) {
	path := os.Getenv("ZONEGO_OBSTACLE_BV_VECTORS")
	if path == "" {
		t.Skip("optional independent original obstacle BV corpus not supplied")
	}
	raw, err := asset.Read(path, os.Getenv("ZONEGO_OBSTACLE_BV_SHA"), 64<<10)
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Schema string     `json:"schema"`
		Frame  [13]uint32 `json:"frame_words"`
		Box    string     `json:"box64_hex"`
		Cases  []struct {
			World   [6]uint32 `json:"World_ray_words"`
			BV      [6]uint32 `json:"relative_BV_ray_words"`
			Overlap bool      `json:"root_overlap"`
		} `json:"cases"`
	}
	if err = json.Unmarshal(raw, &corpus); err != nil || corpus.Schema != "aa10-original-COBB-RayBV-predicate-RNE-v1" || len(corpus.Cases) != 3 {
		t.Fatal(err)
	}
	h, err := LoadCGFPartHierarchyLab(os.Getenv("ZONEGO_OBSTACLE_CGF"), "359c957cfe8c4c5d99bca34b7d8e39b0d5664efc7ef9e5247bc12101d63067f8")
	if err != nil {
		t.Fatal(err)
	}
	_, blob, err := h.Part(0)
	if err != nil {
		t.Fatal(err)
	}
	shape, err := COBBMeshLoadShapeIEEELab(blob)
	if err != nil || hex.EncodeToString(shape.Box64[:]) != corpus.Box {
		t.Fatal("original root primitive", err)
	}
	f := PhysicalFrameIEEE{Position: Vec3{math.Float32frombits(corpus.Frame[0]), math.Float32frombits(corpus.Frame[1]), math.Float32frombits(corpus.Frame[2])}, Scale: math.Float32frombits(corpus.Frame[12])}
	for i := range f.Basis {
		f.Basis[i] = math.Float32frombits(corpus.Frame[3+i])
	}
	for i, c := range corpus.Cases {
		r := PhysicalRayIEEE{Origin: Vec3{math.Float32frombits(c.World[0]), math.Float32frombits(c.World[1]), math.Float32frombits(c.World[2])}, Delta: Vec3{math.Float32frombits(c.World[3]), math.Float32frombits(c.World[4]), math.Float32frombits(c.World[5])}}
		bv, err := GenericWorldRayToMeshBVIEEELab(f, r)
		if err != nil || bvTestRayBitsLab(bv) != c.BV {
			t.Fatal("relative context/forward BV graph", i, bvTestRayBitsLab(bv), c.BV, err)
		}
		yes, err := OverlapCOBBRayBVIEEELab(shape.Box64, bv)
		if err != nil || yes != c.Overlap {
			t.Fatal("original root bbox/ray predicate", i, yes, err)
		}
		control, err := GenericRayTriangleControlIEEELab(shape.Scalar10, 1)
		if err != nil {
			t.Fatal(err)
		}
		contacts := 0
		progress, err := ScanMeshWorldPrimitiveRayIEEELab(blob, f, MeshWorldPrimitiveRayIEEEQuery{Ray: r, Control10: control, TriangleBudget: 1724, UseCOBBRootBVLab: true}, func(MeshWorldPrimitiveRayIEEEContact) bool { contacts++; return true })
		if err != nil || !progress.RootBVChecked || progress.RootBVOverlap != c.Overlap {
			t.Fatal("root BV not wired to actual scanner", i, progress, err)
		}
		if !c.Overlap && (contacts != 0 || progress.Scan.Complete || progress.Scan.TrianglesProcessed != 0) {
			t.Fatal("root cull was disguised as triangle exhaustion", progress)
		}
		if i == 0 && (contacts != 2 || !progress.Scan.Complete) {
			t.Fatal("original positive candidate path changed", contacts, progress)
		}
		if i == 0 {
			shortcut, err := PhysicalFrameRayToLocalIEEELab(f, r)
			if err != nil || bvTestRayBitsLab(shortcut) == c.BV {
				t.Fatal("counterexample must distinguish subtract-first shortcut", shortcut, err)
			}
		}
	}
}

func bvTestIdentityBoxLab() (b [64]byte) {
	for _, at := range []int{0, 16, 32, 52, 56, 60} {
		binary.LittleEndian.PutUint32(b[at:], 0x3f800000)
	}
	binary.LittleEndian.PutUint32(b[36:], 1)
	return
}

func TestGenericMeshRayBVSATStrictTouchCrossAndPointLab(t *testing.T) {
	b := bvTestIdentityBoxLab()
	for _, c := range []struct {
		ray     PhysicalRayIEEE
		overlap bool
	}{
		{PhysicalRayIEEE{Origin: Vec3{2, 2, 0}, Delta: Vec3{-1, -1, 0}}, true},
		{PhysicalRayIEEE{Origin: Vec3{-2, .5, 0}, Delta: Vec3{2.5, 1.5, 0}}, false}, //Slabs overlap; cross-axis separates.
		{PhysicalRayIEEE{}, true},
		{PhysicalRayIEEE{Origin: Vec3{2, 0, 0}}, false},
		{PhysicalRayIEEE{Origin: Vec3{0, 0, 2}, Delta: Vec3{0, 0, -4}}, true},
	} {
		got, err := OverlapCOBBRayBVIEEELab(b, c.ray)
		if err != nil || got != c.overlap {
			t.Fatal(c, got, err)
		}
	}
	f := PhysicalFrameIEEE{Position: Vec3{10, 20, 30}, Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 2}
	r, err := GenericWorldRayToMeshBVIEEELab(f, PhysicalRayIEEE{Origin: Vec3{12, 24, 36}, Delta: Vec3{2, 4, 6}})
	if err != nil || r != (PhysicalRayIEEE{Origin: Vec3{1, 2, 3}, Delta: Vec3{1, 2, 3}}) {
		t.Fatal(r, err)
	}
}

func TestGenericMeshRayBVErrorsAndNoAllocLab(t *testing.T) {
	b := bvTestIdentityBoxLab()
	f := PhysicalFrameIEEE{Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
	for _, off := range []int{0, 40, 52} {
		bad := b
		binary.LittleEndian.PutUint32(bad[off:], 0x7fc01234)
		if got, err := OverlapCOBBRayBVIEEELab(bad, PhysicalRayIEEE{}); err == nil || got {
			t.Fatal("nonfinite input accepted", off, got, err)
		}
	}
	bad := b
	binary.LittleEndian.PutUint32(bad[52:], 0xbf800000)
	if got, err := OverlapCOBBRayBVIEEELab(bad, PhysicalRayIEEE{}); err == nil || got {
		t.Fatal("negative-half profile", got, err)
	}
	bad = b
	binary.LittleEndian.PutUint32(bad[36:], 0)
	if got, err := OverlapCOBBRayBVIEEELab(bad, PhysicalRayIEEE{}); err == nil || got {
		t.Fatal("orientation profile", got, err)
	}
	zero := f
	zero.Scale = 0
	if r, err := GenericWorldRayToMeshBVIEEELab(zero, PhysicalRayIEEE{}); err == nil || r != (PhysicalRayIEEE{}) {
		t.Fatal(r, err)
	}
	if n := testing.AllocsPerRun(100, func() {
		r, err := GenericWorldRayToMeshBVIEEELab(f, PhysicalRayIEEE{})
		if err != nil {
			panic(err)
		}
		if _, err := OverlapCOBBRayBVIEEELab(b, r); err != nil {
			panic(err)
		}
	}); n != 0 {
		t.Fatal("per-query allocations", n)
	}
	mesh := meshRayTestBlob(false, true)
	for _, q := range []MeshWorldPrimitiveRayIEEEQuery{
		{UseCOBBRootBVLab: true, TriangleBudget: 0},
		{UseCOBBRootBVLab: true, TriangleBudget: 3, Control10: float32(math.NaN())},
	} {
		p, err := ScanMeshWorldPrimitiveRayIEEELab(mesh, f, q, func(MeshWorldPrimitiveRayIEEEContact) bool { t.Fatal("invalid query delivered contact"); return true })
		if err == nil || p.Scan.Complete {
			t.Fatal("root opt-in hid query error", p, err)
		}
	}
}
