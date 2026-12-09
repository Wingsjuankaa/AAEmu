package geometry

import (
	"crypto/sha256"
	"errors"
	"math"
	"testing"
)

func TestPhysicsWorldRayNormalizationOriginalWordsLab(t *testing.T) {
	for _, tc := range []struct {
		delta Vec3
		words [3]uint32
	}{
		{Vec3{3, 4, 0}, [3]uint32{0x3f19999a, 0x3f4ccccd, 0}},
		{Vec3{0, 0, -4}, [3]uint32{0, 0, 0xbf800000}},
		{Vec3{}, [3]uint32{0, 0, 0x3f800000}},
		{Vec3{1e-11, 0, 0}, [3]uint32{0, 0, 0x3f800000}},
		{Vec3{1e-9, 0, 0}, [3]uint32{0x3f800000, 0, 0}},
	} {
		got, err := NormalizePhysicsWorldRayIEEELab(tc.delta)
		if err != nil || ([3]uint32{math.Float32bits(got.X), math.Float32bits(got.Y), math.Float32bits(got.Z)}) != tc.words {
			t.Fatal(tc, got, err)
		}
	}
	for _, delta := range []Vec3{{X: float32(math.NaN())}, {Y: float32(math.Inf(1))}, {X: 0x1p100}} {
		if _, err := NormalizePhysicsWorldRayIEEELab(delta); err == nil {
			t.Fatal("invalid normalization silently supplied direction", delta)
		}
	}
}

func TestTriMeshSimpleRayDistanceRoundingAndLocalOriginLab(t *testing.T) {
	frame := physicalFrameTestIdentity()
	frame.Scale = .1
	d, err := TriMeshSimpleRayDistanceIEEELab(frame, Vec3{}, Vec3{X: 1}, Vec3{X: 1})
	if err != nil || math.Float64bits(d) != 0x3fb99999a0000000 {
		t.Fatal("MULSS before CVTPS2PD", d, err)
	}
	frame.Scale, frame.Position.X = .5, 16777216
	point := Vec3{X: 1}
	world, err := PhysicalFrameContactToWorldIEEELab(frame, PhysicalContactIEEE{Point: point, Normal: Vec3{X: 1}})
	if err != nil || world.Point.X != frame.Position.X {
		t.Fatal(world, err)
	}
	d, err = TriMeshSimpleRayDistanceIEEELab(frame, Vec3{}, point, Vec3{X: 1})
	if err != nil || d != .5 {
		t.Fatal("distance lost in rounded World point", d, err)
	}
	// Finite numerical controls deliberately separate each original f32
	// reduction from an all-double/FMA alternative; not retail frame samples.
	frame = physicalFrameTestIdentity()
	d, err = TriMeshSimpleRayDistanceIEEELab(frame, Vec3{}, Vec3{16777216, 1, -16777216}, Vec3{1, 1, 1})
	if err != nil || math.Float64bits(d) != 0 {
		t.Fatal("Y+X thenZ dot barrier", d, err)
	}
	frame.Basis[1], frame.Basis[2] = 1, 1
	d, err = TriMeshSimpleRayDistanceIEEELab(frame, Vec3{}, Vec3{16777216, 1, -16777216}, Vec3{X: 1})
	if err != nil || math.Float64bits(d) != 0 {
		t.Fatal("basis projection f32 barrier", d, err)
	}
}

func TestTriMeshSimpleRayDistanceRejectsExecutedInvalidDataLab(t *testing.T) {
	for _, mutate := range []func(*PhysicalFrameIEEE, *Vec3, *Vec3, *Vec3){
		func(f *PhysicalFrameIEEE, _, _, _ *Vec3) { f.Scale = float32(math.Inf(1)) },
		func(f *PhysicalFrameIEEE, _, _, _ *Vec3) { f.Basis[0] = float32(math.NaN()) },
		func(_ *PhysicalFrameIEEE, o, _, _ *Vec3) { o.X = float32(math.NaN()) },
		func(_ *PhysicalFrameIEEE, _, p, _ *Vec3) { p.Y = float32(math.Inf(-1)) },
		func(_ *PhysicalFrameIEEE, _, _, d *Vec3) { d.Z = float32(math.NaN()) },
		func(_ *PhysicalFrameIEEE, o, p, _ *Vec3) { o.X, p.X = -math.MaxFloat32, math.MaxFloat32 },
		func(_ *PhysicalFrameIEEE, _, p, d *Vec3) { p.X, d.X = math.MaxFloat32, 2 },
	} {
		frame, origin, point, direction := physicalFrameTestIdentity(), Vec3{}, Vec3{X: 1}, Vec3{X: 1}
		mutate(&frame, &origin, &point, &direction)
		if _, err := TriMeshSimpleRayDistanceIEEELab(frame, origin, point, direction); err == nil {
			t.Fatal("invalid contact distance accepted")
		}
	}
}

func TestFramedMeshRaySimpleDistanceFlowsToOriginalGatesLab(t *testing.T) {
	blob := meshRayTestBlob(false, true)
	before := sha256.Sum256(blob.data)
	for _, scale := range []float32{2, -2} {
		frame, q := framedMeshTestFrame(scale), framedMeshTestQuery(scale)
		q.ProjectSimpleDistance = true
		direction, err := NormalizePhysicsWorldRayIEEELab(q.Ray.Delta)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		progress, err := ScanFramedMeshRayIEEELab(blob, frame, q, func(c FramedMeshRayIEEEContact) bool {
			if !c.SimpleDistancePresent || c.SimpleDistance64 != float64(6-2*n) || c.Local.Triangle != n {
				t.Fatal("contact distance is not a fraction", n, c)
			}
			// Controlled current flags, solely to test the101 gate composition.
			// This is not actual World registration or a collision acceptance.
			gate, err := EvaluateSkillRayGatesIEEELab(SkillRayGatesIEEEInputLab{
				RayFlags: 0x2048f, CurrentPartFlagsKnown: true, CurrentPartFlags: 2,
				NativeContactDistance64: c.SimpleDistance64, RetainedContactDistance32: 8,
				NativeContactNormal: c.World.Normal, NativeTransformedRayDirection: direction,
			})
			if err != nil || !gate.PartSelected || !gate.ContactCloser || gate.PassesPartAndFacing != (scale > 0) {
				t.Fatal("original facing gate", scale, gate, err)
			}
			n++
			return true
		})
		if err != nil || !progress.Mesh.Complete || n != 3 || progress.WorldHitsDelivered != 3 {
			t.Fatal(progress, n, err)
		}
	}
	if sha256.Sum256(blob.data) != before {
		t.Fatal("query mutated shared geometry")
	}
	q := framedMeshTestQuery(2)
	_, err := ScanFramedMeshRayIEEELab(blob, framedMeshTestFrame(2), q, func(c FramedMeshRayIEEEContact) bool {
		if c.SimpleDistancePresent {
			t.Fatal("default profile silently extended")
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFramedMeshRaySimpleDistanceProfileAndPartialWorkLab(t *testing.T) {
	blob := meshRayTestBlob(false, true)
	frame, q := framedMeshTestFrame(2), framedMeshTestQuery(2)
	q.ProjectSimpleDistance = true
	for _, control := range []float32{math.Float32frombits(0x80000000), 1} {
		q.LocalControl10 = control
		_, err := ScanFramedMeshRayIEEELab(blob, frame, q, func(FramedMeshRayIEEEContact) bool {
			t.Fatal("unqualified control delivered contact")
			return true
		})
		if !errors.Is(err, ErrFramedMeshRayIEEEProfile) {
			t.Fatal(err)
		}
	}
	q.LocalControl10, q.TriangleBudget = 0, 1
	count := 0
	progress, err := ScanFramedMeshRayIEEELab(blob, frame, q, func(c FramedMeshRayIEEEContact) bool {
		count++
		return c.SimpleDistancePresent
	})
	if !errors.Is(err, ErrMeshRayIEEEBudget) || progress.Mesh.Complete || count != 1 || progress.WorldHitsDelivered != 1 {
		t.Fatal("budget became completed World query", progress, count, err)
	}
	q = framedMeshTestQuery(2)
	q.ProjectSimpleDistance, q.Ray.Delta.X = true, 0x1p100
	progress, err = ScanFramedMeshRayIEEELab(blob, frame, q, func(FramedMeshRayIEEEContact) bool {
		t.Fatal("invalid direction delivered contact")
		return true
	})
	if !errors.Is(err, ErrPhysicalFrameIEEENonFiniteIntermediate) || progress != (FramedMeshRayIEEEProgress{}) {
		t.Fatal(progress, err)
	}
}
