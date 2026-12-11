package geometry

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestOriginalAreaCapsuleOriginal411FinalWordsLab(t *testing.T) {
	files, _ := originalFreshRockFilesLab(t)
	sources, err := LoadFreshRockMeshParts1497And1498Lab(files)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := sources[1].Info()
	blob := sources[1].blob
	ids, err := blob.Triangle(411)
	if err != nil {
		t.Fatal(err)
	}
	normal, err := TriangleNormalIEEELab(blob, 411)
	if err != nil {
		t.Fatal(err)
	}
	var vertices [3]Vec3
	for i, id := range ids {
		vertices[i], err = blob.Vertex(int(id))
		if err != nil {
			t.Fatal(err)
		}
	}
	want := [3][3]uint32{{0xbdeef106, 0x400f574d, 0x4041a8a5}, {0x3e72f600, 0x4018d6bc, 0x402d847d}, {0x3c8ce0dc, 0x4020a8dd, 0x4025aa34}}
	for z := 0; z < 2; z++ {
		p, err := PrepareOriginalAreaCapsuleTrianglePairIEEELab(AreaCapsuleTrianglePairIEEEInput{SweepCenter: Vec3{15090.354, 14952.853, float32((float32(144.91234) + float32(z)) + 500)}, Radius: 1.5, HalfHeight: .1, MeshFrame: info.Frame, LocalVertices: vertices, LocalNormal: normal.Normal})
		if err != nil {
			t.Fatal(err)
		}
		for i, v := range p.Leaf.Vertices {
			if [3]uint32{math.Float32bits(v.X), math.Float32bits(v.Y), math.Float32bits(v.Z)} != want[i] {
				t.Fatal("039 definitive triangle", z, i, v)
			}
		}
		c := p.Leaf.Center
		if [3]uint32{math.Float32bits(c.X), math.Float32bits(c.Y), math.Float32bits(c.Z)} != ([3]uint32{0x3de80000, 0x4040d000, [2]uint32{0x3fbeca00, 0x401f6500}[z]}) {
			t.Fatal("039 definitive capsule center", z, c)
		}
		n := p.Leaf.TriangleNormal
		if [3]uint32{math.Float32bits(n.X), math.Float32bits(n.Y), math.Float32bits(n.Z)} != ([3]uint32{0x3e16f088, 0x3f51ffb0, 0x3f0d7740}) {
			t.Fatal("039 definitive normal", n)
		}
	}
	// Native v18 uses the original COBB trailer word as leaf-list capacity.
	trailer, err := blob.TreeTrailer()
	if err != nil {
		t.Fatal(err)
	}
	capacity := binary.LittleEndian.Uint32(trailer[:])
	if capacity != 5 {
		t.Fatal("039 source list capacity", capacity)
	}
	header, err := blob.MeshHeader()
	if err != nil {
		t.Fatal(err)
	}
	max := int32(0)
	for i := uint32(0); i < header.TreeNodeCount; i++ {
		_, count, err := blob.TreeNodeRange(int(i))
		if err != nil || count < 0 || uint32(count) > capacity {
			t.Fatal("source leaf exceeds original capacity", i, count, err)
		}
		if count > max {
			max = count
		}
	}
	// 039's maximum FOUR applies to the selected sweep candidates. Across
	// the entire source tree the maximum is FIVE, matching its trailer.
	if max != int32(capacity) {
		t.Fatal("original full-tree maximum leaf count", max, capacity)
	}
}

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
	travel, selected, err := ReduceCapsuleSweepContactIEEELab(contact, p.CastDirection, p.CastLength, float64(p.CastLength))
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
