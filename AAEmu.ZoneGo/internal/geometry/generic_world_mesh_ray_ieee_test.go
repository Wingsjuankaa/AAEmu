package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

func TestGenericRayTriangleControlOriginalFloatBarriersLab(t *testing.T) {
	for _, tc := range []struct{ a, b, expected float32 }{
		{1, 1, 1}, {.25, 1, .0625}, {1, .25, .0625},
		{0x1p26, 1, 0}, //f32 sum/difference lose1; min(a,b)^2 would return1.
		{-2, 1, 4},
	} {
		got, err := GenericRayTriangleControlIEEELab(tc.a, tc.b)
		if err != nil || got != tc.expected {
			t.Fatal(tc, got, err)
		}
	}
	for _, pair := range [][2]float32{{float32(math.NaN()), 1}, {1, float32(math.Inf(1))}, {math.MaxFloat32, math.MaxFloat32}} {
		if _, err := GenericRayTriangleControlIEEELab(pair[0], pair[1]); err == nil {
			t.Fatal("invalid executed control arithmetic became a usable scalar", pair)
		}
	}
}

func TestGenericWorldRayDistanceOriginalWordsAndSimpleDifferenceLab(t *testing.T) {
	distance, err := GenericWorldRayDistanceIEEELab(Vec3{}, Vec3{X: 1}, Vec3{X: .1})
	if err != nil || math.Float64bits(distance) != 0x3fb99999a0000000 {
		t.Fatal("f32 dot before double store", distance, err)
	}
	distance, err = GenericWorldRayDistanceIEEELab(Vec3{}, Vec3{1, 1, 1}, Vec3{16777216, 1, -16777216})
	if err != nil || distance != 0 {
		t.Fatal("Y+X thenZ reduction barrier", distance, err)
	}
	frame := physicalFrameTestIdentity()
	frame.Position.X, frame.Scale = 16777216, .5
	world, err := PhysicalFrameContactToWorldIEEELab(frame, PhysicalContactIEEE{Point: Vec3{X: 1}})
	if err != nil {
		t.Fatal(err)
	}
	distance, err = GenericWorldRayDistanceIEEELab(frame.Position, Vec3{X: 1}, world.Point)
	if err != nil || distance != 0 {
		t.Fatal("generic distance must use rounded World point", distance, err)
	}
	simple, err := TriMeshSimpleRayDistanceIEEELab(frame, Vec3{}, Vec3{X: 1}, Vec3{X: 1})
	if err != nil || simple != .5 {
		t.Fatal("simple path incorrectly replaced by generic World distance", simple, err)
	}
	if _, err := GenericWorldRayDistanceIEEELab(Vec3{X: -math.MaxFloat32}, Vec3{X: 1}, Vec3{X: math.MaxFloat32}); !errors.Is(err, ErrPhysicalFrameIEEENonFiniteIntermediate) {
		t.Fatal(err)
	}
	if _, err := GenericWorldRayDistanceIEEELab(Vec3{}, Vec3{X: float32(math.NaN())}, Vec3{}); !errors.Is(err, ErrPhysicalFrameIEEENonFiniteInput) {
		t.Fatal(err)
	}
}

func TestMeshWorldPrimitiveRayComposesLeafDistanceAndFacingLab(t *testing.T) {
	blob := meshRayTestBlob(false, true)
	before := sha256.Sum256(blob.data)
	control, err := GenericRayTriangleControlIEEELab(.001, 1)
	if err != nil || control <= 0 {
		t.Fatal(control, err)
	}
	for _, scale := range []float32{2, -2} {
		frame, old := framedMeshTestFrame(scale), framedMeshTestQuery(scale)
		q := MeshWorldPrimitiveRayIEEEQuery{Ray: old.Ray, Control10: control, TriangleBudget: 3}
		direction, _ := NormalizePhysicsWorldRayIEEELab(q.Ray.Delta)
		count := 0
		progress, err := ScanMeshWorldPrimitiveRayIEEELab(blob, frame, q, func(c MeshWorldPrimitiveRayIEEEContact) bool {
			if c.Candidate.Triangle != count || c.Distance64 != float64(6-2*count) || !c.Candidate.MaterialPresent {
				t.Fatal("World primitive contact/provenance", c, count)
			}
			// Flags remain a controlled input here, not a claim of installation.
			gate, err := EvaluateSkillRayGatesIEEELab(SkillRayGatesIEEEInputLab{
				RayFlags: 0x2048f, CurrentPartFlagsKnown: true, CurrentPartFlags: 2,
				NativeContactDistance64: c.Distance64, RetainedContactDistance32: 8,
				NativeContactNormal: c.Candidate.Leaf.Normal, NativeTransformedRayDirection: direction,
			})
			if err != nil || !gate.PartSelected || !gate.ContactCloser || gate.PassesPartAndFacing != (scale > 0) {
				t.Fatal("normal was scaled/recomputed or pair normal flipped once", gate, err)
			}
			count++
			return true
		})
		if err != nil || !progress.Scan.Complete || count != 3 || progress.ContactsDelivered != 3 {
			t.Fatal(progress, count, err)
		}
	}
	if sha256.Sum256(blob.data) != before {
		t.Fatal("query changed shared geometry")
	}
}

func TestMeshWorldPrimitiveRayPartialAndLateFailureLab(t *testing.T) {
	blob := meshRayTestBlob(false, true)
	frame, old := framedMeshTestFrame(2), framedMeshTestQuery(2)
	q := MeshWorldPrimitiveRayIEEEQuery{Ray: old.Ray, TriangleBudget: 1}
	count := 0
	progress, err := ScanMeshWorldPrimitiveRayIEEELab(blob, frame, q, func(MeshWorldPrimitiveRayIEEEContact) bool { count++; return true })
	if !errors.Is(err, ErrMeshRayIEEEBudget) || progress.Scan.Complete || progress.Scan.TrianglesProcessed != 1 || count != 1 {
		t.Fatal(progress, count, err)
	}
	q.TriangleBudget = 3
	// Corrupt only a newly constructed synthetic fixture's last triangle.
	// Earlier delivered candidates must remain explicitly incomplete.
	binary.LittleEndian.PutUint32(blob.data[blob.layout.Vertices.Offset+6*12:], 0x7fc00000)
	count = 0
	progress, err = ScanMeshWorldPrimitiveRayIEEELab(blob, frame, q, func(MeshWorldPrimitiveRayIEEEContact) bool { count++; return true })
	if err == nil || progress.Scan.Complete || progress.Scan.TrianglesProcessed != 2 || count != 2 || progress.ContactsDelivered != 2 {
		t.Fatal(progress, count, err)
	}
	frame.Scale = float32(math.Inf(1))
	progress, err = ScanMeshWorldPrimitiveRayIEEELab(meshRayTestBlob(false, true), frame, q, func(MeshWorldPrimitiveRayIEEEContact) bool {
		t.Fatal("nonfinite frame delivered a contact")
		return true
	})
	if !errors.Is(err, ErrPhysicalFrameIEEENonFiniteInput) || progress.Scan.Complete {
		t.Fatal(progress, err)
	}
}

func TestMeshWorldPrimitiveRayNoRetainedOrAllocatedInstanceDataLab(t *testing.T) {
	blob := meshRayTestBlob(false, true)
	frame, old := framedMeshTestFrame(2), framedMeshTestQuery(2)
	q := MeshWorldPrimitiveRayIEEEQuery{Ray: old.Ray, TriangleBudget: 3}
	visit := func(MeshWorldPrimitiveRayIEEEContact) bool { return true }
	if n := testing.AllocsPerRun(50, func() {
		progress, err := ScanMeshWorldPrimitiveRayIEEELab(blob, frame, q, visit)
		if err != nil || !progress.Scan.Complete {
			panic("World primitive scan failed")
		}
	}); n != 0 {
		t.Fatal("per-instance/triangle copies", n)
	}
}
