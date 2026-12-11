package geometry

import (
	"errors"
	"math"
	"testing"
)

func sphereTriangleFixture() SphereTriangleUnprojectionIEEEInput {
	return SphereTriangleUnprojectionIEEEInput{
		Vertices: [3]Vec3{{0, 0, 0}, {10, 0, 0}, {0, 10, 0}}, TriangleNormal: Vec3{0, 0, 1},
		Center: Vec3{2, 2, -1}, Radius: 1, Direction: Vec3{0, 0, -1},
	}
}

func TestSphereTriangleUnprojectionOriginalFaceVertexEdgeLab(t *testing.T) {
	for _, tc := range []struct {
		name    string
		center  Vec3
		wantT   float64
		feature uint32
		point   Vec3
	}{
		{"face", Vec3{2, 2, -1}, 2, 0x40, Vec3{2, 2, -2}},
		{"vertex0", Vec3{-.5, -.5, -1}, 1 + math.Sqrt(.5), 0x80, Vec3{0, 0, -float32(1 + math.Sqrt(.5))}},
		{"vertex1", Vec3{10.5, -.5, -1}, 1 + math.Sqrt(.5), 0x81, Vec3{10, 0, -float32(1 + math.Sqrt(.5))}},
		{"vertex2", Vec3{-.5, 10.5, -1}, 1 + math.Sqrt(.5), 0x82, Vec3{0, 10, -float32(1 + math.Sqrt(.5))}},
		{"edge0", Vec3{5, -.5, -1}, 1 + math.Sqrt(.75), 0xa0, Vec3{5, 0, -float32(1 + math.Sqrt(.75))}},
		{"edge1", Vec3{5.5, 5.5, -1}, 1 + math.Sqrt(.5), 0xa1, Vec3{5, 5, -float32(1 + math.Sqrt(.5))}},
		{"edge2", Vec3{-.5, 5, -1}, 1 + math.Sqrt(.75), 0xa2, Vec3{0, 5, -float32(1 + math.Sqrt(.75))}},
		{"vertex tangent", Vec3{-1, 0, -1}, 1, 0x80, Vec3{0, 0, -1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := sphereTriangleFixture()
			in.Center = tc.center
			before := in
			got, hit, err := UnprojectSphereTriangleIEEELab(in)
			if err != nil || !hit || math.Abs(got.T-tc.wantT) > 1e-14 || got.TriangleFeature != tc.feature || got.SphereFeature != 0x40 || got.Point != tc.point || in != before {
				t.Fatal(got, hit, err)
			}
			// Face normals are passed through; other features retain the raw
			// radius vector instead of normalizing it in this leaf.
			if tc.feature == 0x40 {
				if got.Normal != in.TriangleNormal {
					t.Fatal("normal producer changed", got.Normal)
				}
			} else {
				length := float64(got.Normal.X)*float64(got.Normal.X) + float64(got.Normal.Y)*float64(got.Normal.Y) + float64(got.Normal.Z)*float64(got.Normal.Z)
				if math.Abs(length-1) > 3e-7 {
					t.Fatal("contact radius", length)
				}
			}
		})
	}
}

func TestSphereTriangleUnprojectionTiltedFaceAndRawRadiusVectorLab(t *testing.T) {
	in := sphereTriangleFixture()
	in.Vertices = [3]Vec3{{-10, -10, -10}, {10, -10, 10}, {0, 10, 0}}
	n := float32(math.Sqrt(.5))
	in.TriangleNormal = Vec3{-n, 0, n}
	in.Center = Vec3{0, 0, -1}
	r, hit, err := UnprojectSphereTriangleIEEELab(in)
	if err != nil || !hit || r.TriangleFeature != 0x40 || math.Abs(r.T-(1+math.Sqrt(2))) > 5e-7 || r.Normal != in.TriangleNormal {
		t.Fatal("tilted plane under the declared RNE profile", r, hit, err)
	}
	in = sphereTriangleFixture()
	in.Radius = 2
	in.Center = Vec3{-1, -1, -1}
	r, hit, err = UnprojectSphereTriangleIEEELab(in)
	if err != nil || !hit || r.TriangleFeature != 0x80 || math.Abs(r.T-(1+math.Sqrt(2))) > 1e-14 || r.Normal.X != -1 || r.Normal.Y != -1 || r.Normal.Z < 1.4 {
		t.Fatal("raw radius vector must not be normalized in the leaf", r, hit, err)
	}
}

func TestSphereTriangleUnprojectionOriginalRetainedLowerBoundLab(t *testing.T) {
	in := sphereTriangleFixture()
	for _, tc := range []struct {
		minimum float32
		hit     bool
	}{{0, true}, {math.Nextafter32(2, 0), true}, {2, false}, {math.Nextafter32(2, 3), false}, {3, false}} {
		in.MinDistance = tc.minimum
		got, hit, err := UnprojectSphereTriangleIEEELab(in)
		if err != nil || hit != tc.hit || (hit && got.T != 2) {
			t.Fatal(tc, got, hit, err)
		}
	}
	in = sphereTriangleFixture()
	in.Direction.Z = -2
	if got, hit, err := UnprojectSphereTriangleIEEELab(in); err != nil || !hit || got.T != 1 || got.Point.Z != -2 {
		t.Fatal("explicit direction retained", got, hit, err)
	}
	in = sphereTriangleFixture()
	in.Direction.Z = 1
	if got, hit, err := UnprojectSphereTriangleIEEELab(in); err != nil || hit {
		t.Fatal("moving away became contact", got, hit, err)
	}
	in = sphereTriangleFixture()
	in.Center = Vec3{-2, -2, -1}
	if got, hit, err := UnprojectSphereTriangleIEEELab(in); err != nil || hit {
		t.Fatal("outside every triangle feature", got, hit, err)
	}
	// An existing minimum can select a farther vertex/edge contact rather
	// than inventing a face or treating the minimum as a maximum distance.
	in = sphereTriangleFixture()
	in.Center = Vec3{-.5, -.5, -1}
	in.MinDistance = 1
	if got, hit, err := UnprojectSphereTriangleIEEELab(in); err != nil || !hit || got.T <= 1 || got.TriangleFeature != 0x80 {
		t.Fatal(got, hit, err)
	}
}

func TestSphereTriangleUnprojectionFiniteProfileAndBorrowingLab(t *testing.T) {
	for _, change := range []func(*SphereTriangleUnprojectionIEEEInput){
		func(in *SphereTriangleUnprojectionIEEEInput) { in.Center.X = float32(math.NaN()) },
		func(in *SphereTriangleUnprojectionIEEEInput) { in.TriangleNormal.Z = float32(math.Inf(1)) },
		func(in *SphereTriangleUnprojectionIEEEInput) { in.Radius = float32(math.Inf(1)) },
		func(in *SphereTriangleUnprojectionIEEEInput) { in.Radius = math.MaxFloat32 },
		func(in *SphereTriangleUnprojectionIEEEInput) {
			in.Vertices[0].X = -math.MaxFloat32
			in.Center.X = math.MaxFloat32
		},
	} {
		in := sphereTriangleFixture()
		change(&in)
		if _, _, err := UnprojectSphereTriangleIEEELab(in); !errors.Is(err, ErrSphereTriangleIEEENonfinite) {
			t.Fatal("nonfinite arithmetic must remain unknown", err)
		}
	}
	for _, change := range []func(*SphereTriangleUnprojectionIEEEInput){
		func(in *SphereTriangleUnprojectionIEEEInput) { in.Radius = 0 },
		func(in *SphereTriangleUnprojectionIEEEInput) { in.MinDistance = -1 },
		func(in *SphereTriangleUnprojectionIEEEInput) { in.Direction = Vec3{} },
	} {
		in := sphereTriangleFixture()
		change(&in)
		if _, _, err := UnprojectSphereTriangleIEEELab(in); !errors.Is(err, ErrSphereTriangleIEEEProfile) {
			t.Fatal("unsupported profile", err)
		}
	}
	in := sphereTriangleFixture()
	var result SphereTriangleUnprojectionIEEEResult
	var hit bool
	var err error
	n := testing.AllocsPerRun(100, func() { result, hit, err = UnprojectSphereTriangleIEEELab(in) })
	if n != 0 || err != nil || !hit || result.T != 2 {
		t.Fatal("borrowed input without per-query allocations", n, result, hit, err)
	}
}
