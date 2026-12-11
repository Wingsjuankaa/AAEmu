package geometry

import (
	"errors"
	"math"
	"testing"
)

func capsuleTriangleFixture() CapsuleTriangleParallelIEEEInput {
	s := sphereTriangleFixture()
	return CapsuleTriangleParallelIEEEInput{Vertices: s.Vertices, TriangleNormal: s.TriangleNormal, Center: s.Center, Radius: s.Radius, HalfHeight: .5, Direction: s.Direction}
}

func TestCapsuleParallelOriginalCylinderCandidateGatesLab(t *testing.T) {
	// Independent evaluation of351716d0's two retained-candidate gates.
	// Production specializes these away; this test retains the source
	// discriminants and f32 SIGN tests, including signed-zero directions.
	requested := uint32(0x43)
	flag := uint32(-int32(int32((requested-0x44)^(requested-0x43))>>31)) ^ 1
	if flag != 0 {
		t.Fatal("original0x43 must bypass35171f7b..351744fe")
	}
	negativeZero := math.Float32frombits(0x80000000)
	centers := []Vec3{{2, 2, -1}, {15090.354, 14952.853, 644.91235}, {-1e20, 1e20, -1e20}}
	triangles := [][3]Vec3{{{0, 0, 0}, {10, 0, 0}, {0, 10, 0}}, {{15090, 14950, 145}, {15092, 14951, 146}, {15091, 14953, 147}}}
	for _, zero := range []float32{0, negativeZero} {
		for _, z := range []float32{-500, -2, -1, 1, 2, 500} {
			d := Vec3{zero, zero, z}
			axis := Vec3{0, 0, 1}
			cross := Vec3{float32(d.Y*axis.Z - d.Z*axis.Y), float32(d.Z*axis.X - d.X*axis.Z), float32(d.X*axis.Y - d.Y*axis.X)}
			a := float64(cross.Y)*float64(cross.Y) + float64(cross.X)*float64(cross.X) + float64(cross.Z)*float64(cross.Z)
			for _, center := range centers {
				for _, triangle := range triangles {
					for i, p := range triangle {
						rx, ry, rz := float64(float32(p.X-center.X)), float64(float32(p.Y-center.Y)), float64(float32(p.Z-center.Z))
						vx := float64(axis.Z)*ry - float64(axis.Y)*rz
						vy := rz*float64(axis.X) - float64(axis.Z)*rx
						vz := float64(axis.Y)*rx - ry*float64(axis.X)
						b := float64(cross.Y)*vy + float64(cross.X)*vx + float64(cross.Z)*vz
						disc := b*b - ((vy*vy+vx*vx+vz*vz)-2.25)*a
						root := math.Sqrt(disc) - b
						if disc < 0 || math.Float32bits(float32(0*a-1*root))>>31 != 0 {
							t.Fatal("original vertex candidate selected", d, center, p, a, b, disc, root)
						}
						q := triangle[(i+1)%3]
						ex, ey, ez := float64(float32(q.X-p.X)), float64(float32(q.Y-p.Y)), float64(float32(q.Z-p.Z))
						sx := float64(axis.Z)*ey - float64(axis.Y)*ez
						sy := ez*float64(axis.X) - float64(axis.Z)*ex
						sz := float64(axis.Y)*ex - ey*float64(axis.X)
						den := sy*sy + sx*sx + sz*sz
						rangeProjection := sy*ry + sx*rx + sz*rz
						line := float64(float32(float32(d.Y*float32(sy)+d.X*float32(sx)) + d.Z*float32(sz)))
						linear := rangeProjection * line
						quadratic := line * line
						disc = linear*linear - (rangeProjection*rangeProjection-den*2.25)*quadratic
						root = math.Sqrt(disc) - linear
						if disc < 0 || math.Float32bits(float32(0*quadratic-1*root))>>31 != 0 {
							t.Fatal("original edge candidate selected", d, center, p, quadratic, linear, disc, root)
						}
					}
				}
			}
		}
	}
}

func TestCapsuleParallelOriginalEndpointOrderAndRetainedBoundLab(t *testing.T) {
	in := capsuleTriangleFixture()
	before := in
	r, hit, err := UnprojectTriangleCapsuleParallelIEEELab(in)
	if err != nil || !hit || r.T != 2.5 || r.CapsuleFeature != 0x41 || r.TriangleFeature != 0x40 || r.Point != (Vec3{2, 2, -2.5}) || in != before {
		t.Fatal(r, hit, err)
	}
	in.HalfHeight = 0
	r, hit, err = UnprojectTriangleCapsuleParallelIEEELab(in)
	if err != nil || !hit || r.T != 2 || r.CapsuleFeature != 0x41 {
		t.Fatal("equal endpoints retain first original feature", r, hit, err)
	}
	in = capsuleTriangleFixture()
	in.Center.Z = 2
	in.Direction.Z = 1
	r, hit, err = UnprojectTriangleCapsuleParallelIEEELab(in)
	if err != nil || !hit || r.T != 1.5 || r.CapsuleFeature != 0x42 || r.Point.Z != 1.5 {
		t.Fatal("second endpoint can replace first", r, hit, err)
	}
	in = capsuleTriangleFixture()
	in.MinDistance = 2
	r, hit, err = UnprojectTriangleCapsuleParallelIEEELab(in)
	if err != nil || !hit || r.T != 2.5 {
		t.Fatal("minimum is a lower bound", r, hit, err)
	}
	in.MinDistance = 2.5
	if r, hit, err = UnprojectTriangleCapsuleParallelIEEELab(in); err != nil || hit {
		t.Fatal("exact equality excluded", r, hit, err)
	}
	// The retail bear has original radius1.5 and halfheight.1, not Ground's
	// scaled locomotion dimensions. Endpoint subtraction rounds in f32 first.
	in = capsuleTriangleFixture()
	in.Radius = 1.5
	in.HalfHeight = .1
	r, hit, err = UnprojectTriangleCapsuleParallelIEEELab(in)
	want := -float64(math.Float32frombits(0x40266666))
	if err != nil || !hit || r.T != -want || r.Point.Z != float32(want) {
		t.Fatal("original unscaled bear capsule", r, hit, err, want)
	}
}

func TestCapsuleParallelOriginalReverseWrapperLab(t *testing.T) {
	in := capsuleTriangleFixture()
	in.Direction.Z = 1
	before := in
	r, hit, err := UnprojectCapsuleTriangleParallelIEEELab(in)
	if err != nil || !hit || r.T != 2.5 || r.Point != (Vec3{2, 2, 0}) || r.Normal != (Vec3{0, 0, -1}) || r.CapsuleFeature != 0x41 || r.TriangleFeature != 0x40 || in != before {
		t.Fatal(r, hit, err)
	}
	if math.Float32bits(r.Normal.X) != 0x80000000 || math.Float32bits(r.Normal.Y) != 0x80000000 {
		t.Fatal("original sign-bit inversion", r.Normal)
	}
	in.Center = Vec3{5, -.5, -1}
	r, hit, err = UnprojectCapsuleTriangleParallelIEEELab(in)
	if err != nil || !hit || r.TriangleFeature != 0xa0 || r.CapsuleFeature != 0x41 || r.Point.Z != 0 {
		t.Fatal("edge identity in reversed order", r, hit, err)
	}
}

func TestCapsuleParallelProfileAndNoQueryAllocationLab(t *testing.T) {
	for _, change := range []func(*CapsuleTriangleParallelIEEEInput){
		func(in *CapsuleTriangleParallelIEEEInput) { in.Direction.X = .01 },
		func(in *CapsuleTriangleParallelIEEEInput) { in.Direction.Y = .01 },
		func(in *CapsuleTriangleParallelIEEEInput) { in.Direction.Z = 0 },
		func(in *CapsuleTriangleParallelIEEEInput) { in.HalfHeight = -.01 },
	} {
		in := capsuleTriangleFixture()
		change(&in)
		if _, _, err := UnprojectTriangleCapsuleParallelIEEELab(in); !errors.Is(err, ErrSphereTriangleIEEEProfile) {
			t.Fatal("unsupported axis profile", err)
		}
	}
	in := capsuleTriangleFixture()
	in.HalfHeight = float32(math.Inf(1))
	if _, _, err := UnprojectTriangleCapsuleParallelIEEELab(in); !errors.Is(err, ErrSphereTriangleIEEENonfinite) {
		t.Fatal(err)
	}
	in = capsuleTriangleFixture()
	in.Direction.Z = 1
	var r CapsuleTriangleParallelIEEEResult
	var hit bool
	var err error
	if n := testing.AllocsPerRun(100, func() { r, hit, err = UnprojectCapsuleTriangleParallelIEEELab(in) }); n != 0 || !hit || err != nil || r.T != 2.5 {
		t.Fatal(n, r, hit, err)
	}
}
