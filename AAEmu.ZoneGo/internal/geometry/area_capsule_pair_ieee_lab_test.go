package geometry

import (
	"math"
	"testing"
)

func areaCapsulePairFixture() AreaCapsuleTrianglePairIEEEInput {
	return AreaCapsuleTrianglePairIEEEInput{SweepCenter: Vec3{100, 200, 600}, Radius: 1, HalfHeight: .5,
		MeshFrame:     PhysicalFrameIEEE{Position: Vec3{100, 200, 102}, Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1},
		LocalVertices: [3]Vec3{{-10, -10, 0}, {10, -10, 0}, {0, 10, 0}}, LocalNormal: Vec3{0, 0, 1}}
}

func TestOriginalAreaCapsulePreparedPairToContactLab(t *testing.T) {
	in := areaCapsulePairFixture()
	before := in
	p, err := PrepareOriginalAreaCapsuleTrianglePairIEEELab(in)
	if err != nil || p.Origin != in.MeshFrame.Position || p.Leaf.Center != (Vec3{0, 0, -2}) || p.Leaf.Vertices != in.LocalVertices || p.Leaf.TriangleNormal != in.LocalNormal || p.CastLength != 500 || p.CastDirection != (Vec3{0, 0, -1}) || in != before {
		t.Fatal(p, err)
	}
	if math.Float32bits(p.Leaf.Direction.X) != 0x80000000 || math.Float32bits(p.Leaf.Direction.Y) != 0x80000000 {
		t.Fatal("native negated cast direction", p.Leaf.Direction)
	}
	contact, hit, err := UnprojectCapsuleTriangleParallelIEEELab(p.Leaf)
	if err != nil || !hit || contact.T != 3.5 || contact.Point.Z != 0 {
		t.Fatal(contact, hit, err)
	}
	travel, selected, err := ReduceCapsuleSweepContactIEEELab(contact, p.CastDirection, p.CastLength, 1e10)
	if err != nil || !selected || travel != 496.5 {
		t.Fatal(travel, selected, err)
	}
	// Rotating the mesh does not rotate the independently prepared capsule.
	in.MeshFrame.Basis = [9]float32{0, -1, 0, 1, 0, 0, 0, 0, 1}
	in.MeshFrame.Scale = 2
	p, err = PrepareOriginalAreaCapsuleTrianglePairIEEELab(in)
	if err != nil || p.Leaf.Vertices[0] != (Vec3{20, -20, 0}) || p.Leaf.Center != (Vec3{0, 0, -2}) || p.Leaf.TriangleNormal != (Vec3{0, 0, 1}) || p.Leaf.Radius != 1 {
		t.Fatal("part frame must not scale/rotate capsule", p, err)
	}
}

func TestOriginalAreaCapsuleRecenterPrecedesDisplacementLab(t *testing.T) {
	in := areaCapsulePairFixture()
	in.SweepCenter.Z = 600
	in.MeshFrame.Position.Z = 100.1
	p, err := PrepareOriginalAreaCapsuleTrianglePairIEEELab(in)
	if err != nil {
		t.Fatal(err)
	}
	firstWorld := float32(float32(in.SweepCenter.Z-500) - in.MeshFrame.Position.Z)
	if p.Leaf.Center.Z == firstWorld || math.Float32bits(p.Leaf.Center.Z) != 0xbdccd000 {
		t.Fatal("do not reassociate native recenter/displacement", p.Leaf.Center.Z, firstWorld, math.Float32bits(p.Leaf.Center.Z))
	}
	in.SweepCenter.X = 1 << 24
	in.MeshFrame.Position.X = (1 << 24) - 1
	p, err = PrepareOriginalAreaCapsuleTrianglePairIEEELab(in)
	if err != nil || p.Leaf.Center.X != 1 {
		t.Fatal("common origin without expanded world vertices", p, err)
	}
	var got PreparedAreaCapsuleTrianglePairIEEELab
	if n := testing.AllocsPerRun(100, func() { got, err = PrepareOriginalAreaCapsuleTrianglePairIEEELab(in) }); n != 0 || err != nil || got.Leaf.Center.X != 1 {
		t.Fatal("shared mesh input", n, got, err)
	}
}
