package geometry

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

// Derive only the explicitly admitted layout from existing synthetic fixtures.
// This is not a captured voxel stream or a native runtime-admission fixture.
func physicalVoxelMeshFixture(t testing.TB) []byte {
	t.Helper()
	b := physicalTestOmit(physicalTestAABB(0x40), true)
	p, e := parsePhysicalBlobOwned(b)
	if e != nil {
		t.Fatal(e)
	}
	b[p.layout.Materials.Offset-1] = 1
	binary.LittleEndian.PutUint32(b[84:], PhysicalVoxelArchivedMeshFlags)
	return b
}

func physicalVoxelMeshParse(t testing.TB, b []byte) *PhysicalBlob {
	t.Helper()
	p, e := parsePhysicalVoxelMeshOwned(b)
	if e != nil || p == nil {
		t.Fatal("explicit synthetic profile", e)
	}
	return p
}

func TestPhysicalVoxelMeshExplicitProfileAndLegacySeparation(t *testing.T) {
	b := physicalVoxelMeshFixture(t)
	p := physicalVoxelMeshParse(t, b)
	h, e := p.MeshHeader()
	if e != nil || p.Kind() != PhysicalTriMesh || h.FlagsRaw != 0x100040 || h.VertexCount != 4 || h.TriangleCount != 2 || h.FieldA8Raw != 0xffffffff || h.HasVertexMapRaw != 0 || h.ExternalSelectorRaw != 0 || h.HasMaterialsRaw != 1 || h.ModeRaw != 0 || h.TreeKindRaw != 1 || h.TreeNodeCount != 3 {
		t.Fatal(h, e)
	}
	if p.InputSHA256() != physicalTestSHA(b) || p.InputBytes() != len(b) || p.IndexBytes() != 0 || p.HasVertexMap() || !p.HasMaterials() {
		t.Fatal("identity/index/profile metadata")
	}
	for row, want := range [][3]uint32{{0, 1, 2}, {2, 3, 1}} {
		got, e := p.Triangle(row)
		a, ae := p.ArchivedTriangle(row)
		if e != nil || ae != nil || got != want || a != [3]uint16{uint16(want[0]), uint16(want[1]), uint16(want[2])} {
			t.Fatal("invented second map or compaction", row, got, a, e, ae)
		}
	}
	if _, e := parsePhysicalBlobOwned(b); !errors.Is(e, ErrPhysicalBlobProfile) {
		t.Fatal("old reader broadened to flags100040", e)
	}
	for _, old := range [][]byte{physicalTestMesh(), physicalTestAABB(0x20), physicalTestAABB(0x40), physicalTestBox()} {
		if _, e := parsePhysicalBlobOwned(old); e != nil {
			t.Fatal("old20/40/kind0 profile regressed", e)
		}
		if p, e := parsePhysicalVoxelMeshOwned(old); p != nil || !errors.Is(e, ErrPhysicalBlobProfile) {
			t.Fatal("new profile accepted old or box stream", e)
		}
	}
	// The same map0/material1/raw-AABB bytes are valid legacy data when flags
	// are20/40, but only100040 is admitted through the new entry point.
	for _, flags := range []uint32{0, 0x20, 0x40, 0x100000, 0x100020, 0x100041, 0x100060, 0xffffffff} {
		c := bytes.Clone(b)
		binary.LittleEndian.PutUint32(c[84:], flags)
		if p, e := parsePhysicalVoxelMeshOwned(c); p != nil || !errors.Is(e, ErrPhysicalBlobProfile) {
			t.Fatal("masked/unknown flags accepted", flags, e)
		}
		if flags == 0x20 || flags == 0x40 {
			if _, e := parsePhysicalBlobOwned(c); e != nil {
				t.Fatal("legacy exact flag changed", flags, e)
			}
		}
	}
}

func TestPhysicalVoxelMeshGatesRangesAndExactEOF(t *testing.T) {
	b := physicalVoxelMeshFixture(t)
	p := physicalVoxelMeshParse(t, b)
	l := p.Layout()
	a, _ := p.AABBLayout()
	for n := 0; n < len(b); n++ {
		if p, e := parsePhysicalVoxelMeshOwned(b[:n]); p != nil || !errors.Is(e, ErrPhysicalBlob) {
			t.Fatalf("truncation %d/%d accepted or partial: %v", n, len(b), e)
		}
	}
	if p, e := parsePhysicalVoxelMeshOwned(append(bytes.Clone(b), 0)); p != nil || !errors.Is(e, ErrPhysicalBlob) {
		t.Fatal("trailing byte accepted", e)
	}
	cases := []struct {
		name string
		off  uint32
		word bool
		v    uint32
	}{
		{"marker", 0, true, 2}, {"box", 68, true, 0}, {"other kind", 68, true, 4},
		{"map1", 88, false, 1}, {"map255", 88, false, 255},
		{"external1", 89, false, 1}, {"external255", 89, false, 255},
		{"material0", l.Materials.Offset - 1, false, 0}, {"material2", l.Materials.Offset - 1, false, 2}, {"material255", l.Materials.Offset - 1, false, 255},
		{"mode1", l.Skipped16.Offset + 16, true, 1}, {"mode negative", l.Skipped16.Offset + 16, true, 0xffffffff},
		{"COBB", a.Header.Offset - 4, true, 0}, {"other tree", a.Header.Offset - 4, true, 2},
		{"tag0", a.Header.Offset, true, 0}, {"tag negative2", a.Header.Offset, true, 0xfffffffe},
	}
	for _, v := range cases {
		t.Run(v.name, func(t *testing.T) {
			c := bytes.Clone(b)
			if v.word {
				binary.LittleEndian.PutUint32(c[v.off:], v.v)
			} else {
				c[v.off] = byte(v.v)
			}
			if p, e := parsePhysicalVoxelMeshOwned(c); p != nil || !errors.Is(e, ErrPhysicalBlobProfile) || !errors.Is(e, ErrPhysicalBlob) {
				t.Fatal("schema gate classification/atomic result", e)
			}
		})
	}
	for _, v := range []struct{ off, value uint32 }{
		{72, 0}, {72, MaxPhysicalVertices + 1}, {72, 0xffffffff},
		{76, 0}, {76, MaxPhysicalTriangles + 1}, {76, 0xffffffff},
		{a.Header.Offset + 4, 0}, {a.Header.Offset + 4, MaxPhysicalTreeNodes + 1}, {a.Header.Offset + 4, 0xffffffff},
	} {
		c := bytes.Clone(b)
		binary.LittleEndian.PutUint32(c[v.off:], v.value)
		if p, e := parsePhysicalVoxelMeshOwned(c); p != nil || !errors.Is(e, ErrPhysicalBlob) {
			t.Fatal("count budget or negative-as-u32", v, e)
		}
	}
	for _, bad := range []uint16{4, 0xffff} {
		c := bytes.Clone(b)
		binary.LittleEndian.PutUint16(c[l.Indices.Offset:], bad)
		if p, e := parsePhysicalVoxelMeshOwned(c); p != nil || !errors.Is(e, ErrPhysicalBlob) {
			t.Fatal("triangle index outside vertices", bad, e)
		}
	}
	for _, first := range []uint32{2, 0xffffffff} {
		c := bytes.Clone(b)
		binary.LittleEndian.PutUint32(c[a.Nodes.Offset:], first)
		c[a.Nodes.Offset+10] = 1
		if p, e := parsePhysicalVoxelMeshOwned(c); p != nil || !errors.Is(e, ErrPhysicalBlob) {
			t.Fatal("positive CAABB range or overflow", first, e)
		}
	}
	// Zero count leaves a raw first word without inventing leaf semantics.
	c := bytes.Clone(b)
	binary.LittleEndian.PutUint32(c[a.Nodes.Offset:], 0xffffffff)
	c[a.Nodes.Offset+10] = 0
	q := physicalVoxelMeshParse(t, c)
	first, count, e := q.AABBNodeRange(0)
	if e != nil || first != 0xffffffff || count != 0 {
		t.Fatal(first, count, e)
	}
}

func TestPhysicalVoxelMeshRawFloatsAndFiniteQuerySeparation(t *testing.T) {
	b := physicalVoxelMeshFixture(t)
	p := physicalVoxelMeshParse(t, b)
	l := p.Layout()
	for _, bits := range []uint32{0x80000000, 1, 0x7fc12345, 0x7fa54321, 0x7f800000, 0xff800000} {
		c := bytes.Clone(b)
		binary.LittleEndian.PutUint32(c[l.Vertices.Offset+4:], bits)
		q := physicalVoxelMeshParse(t, c)
		got, e := q.VertexBits(0)
		v, ve := q.Vertex(0)
		if e != nil || ve != nil || got[1] != bits || math.Float32bits(v.Y) != bits || q.InputSHA256() != physicalTestSHA(c) {
			t.Fatal("archived float bits normalized/rejected", bits, got, e, ve)
		}
		if bits&0x7f800000 == 0x7f800000 {
			called := false
			r, e := ScanMeshRayIEEELab(q, MeshRayIEEEQuery{Origin: Vec3{0, 0, 1}, Delta: Vec3{0, 0, -1}, TriangleBudget: 2}, func(MeshRayIEEEContact) bool { called = true; return true })
			if !errors.Is(e, ErrTriangleNormalIEEENonFiniteInput) || r.Complete || r.TrianglesProcessed != 0 || called {
				t.Fatal("raw nonfinite promoted to completed query/miss", bits, r, e)
			}
		}
	}
	// Metadata, material and tree frame are archived bytes, not newly named
	// float fields or resolved surfaces. Copies may be changed independently.
	a, _ := p.AABBLayout()
	c := bytes.Clone(b)
	binary.LittleEndian.PutUint32(c[4:], 0x7fc99999)
	binary.LittleEndian.PutUint32(c[a.Frame.Offset:], 0x7f800000)
	c[l.Materials.Offset] = 255
	q := physicalVoxelMeshParse(t, c)
	metadata, _ := q.AABBFrame60()
	opaque := q.Metadata64()
	mat, present, e := q.Material(0)
	if e != nil || !present || mat != 255 || binary.LittleEndian.Uint32(metadata[:]) != 0x7f800000 || binary.LittleEndian.Uint32(opaque[:4]) != 0x7fc99999 {
		t.Fatal("opaque archived fields changed", mat, present, e)
	}
}

func TestPhysicalVoxelMeshVerifiedOwnerAndSharedValueViews(t *testing.T) {
	b := physicalVoxelMeshFixture(t)
	path := filepath.Join(t.TempDir(), "voxel-mesh.raw")
	if e := os.WriteFile(path, b, 0600); e != nil {
		t.Fatal(e)
	}
	p, e := LoadPhysicalVoxelMeshBlobLab(path, physicalTestSHA(b))
	if e != nil {
		t.Fatal(e)
	}
	if q, e := LoadPhysicalVoxelMeshBlobLab(path, physicalTestSHA(nil)); q != nil || !errors.Is(e, ErrPhysicalBlob) {
		t.Fatal("unverified input accepted", e)
	}
	if e := os.WriteFile(path, []byte{0}, 0600); e != nil {
		t.Fatal(e)
	}
	runtime.GC()
	got := make([]byte, len(b))
	if n, e := p.ReadAt(got, 0); n != len(b) || e != nil || !bytes.Equal(got, b) {
		t.Fatal("public loader retained file dependency", n, e)
	}
	got[0] ^= 255
	if n, e := p.ReadAt(got[:1], 0); n != 1 || e != nil || got[0] != b[0] {
		t.Fatal("ReadAt returned mutable backing alias")
	}
	if n, e := p.ReadAt(nil, int64(len(b))); n != 0 || e != nil {
		t.Fatal("empty exact EOF", n, e)
	}
	if n, e := p.ReadAt(got[:1], int64(len(b))); n != 0 || e != io.EOF {
		t.Fatal("nonempty exact EOF", n, e)
	}
	if n, e := p.ReadAt(got[:1], -1); n != 0 || !errors.Is(e, ErrPhysicalBlob) {
		t.Fatal("negative ReadAt", n, e)
	}
	for _, row := range []int{-1, 4, int(^uint(0) >> 1)} {
		if _, e := p.VertexBits(row); e == nil {
			t.Fatal("invalid vertex row", row)
		}
		if _, e := p.Triangle(row); e == nil {
			t.Fatal("invalid triangle row", row)
		}
		if _, _, e := p.Material(row); e == nil {
			t.Fatal("invalid material row", row)
		}
		if _, e := p.AABBNodeRaw(row); e == nil {
			t.Fatal("invalid AABB row", row)
		}
	}
	if _, e := p.TreeNode(0); e == nil {
		t.Fatal("COBB accessor accepted CAABB")
	}
	if _, e := p.Box64(); e == nil {
		t.Fatal("Box64 accessor accepted mesh")
	}
	check := func() bool {
		v, ve := p.VertexBits(0)
		tri, te := p.Triangle(0)
		mat, present, me := p.Material(1)
		node, ne := p.AABBNodeRaw(0)
		frame, fe := p.AABBFrame60()
		v[0] = 99
		node[0] = 99
		frame[0] = 99
		return ve == nil && te == nil && me == nil && ne == nil && fe == nil && tri == [3]uint32{0, 1, 2} && mat == 9 && present
	}
	if !check() {
		t.Fatal("value views")
	}
	if n := testing.AllocsPerRun(100, func() {
		if !check() {
			panic("value views changed")
		}
	}); n != 0 {
		t.Fatal("per-access allocation", n)
	}
	var wg sync.WaitGroup
	for n := 0; n < 4; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				if !check() {
					t.Error("shared values")
					return
				}
			}
		}()
	}
	wg.Wait()
	if p.InputSHA256() != physicalTestSHA(b) {
		t.Fatal("immutable owner metadata changed")
	}
}

func FuzzPhysicalVoxelMeshBlobLab(f *testing.F) {
	f.Add(physicalVoxelMeshFixture(f))
	f.Add(physicalTestAABB(0x40))
	f.Add(physicalTestBox())
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 4096 {
			return
		}
		p, e := parsePhysicalVoxelMeshOwned(bytes.Clone(raw))
		if e != nil {
			if p != nil || !errors.Is(e, ErrPhysicalBlob) {
				t.Fatal("partial/unclassified error", e)
			}
			return
		}
		h, e := p.MeshHeader()
		if e != nil || h.FlagsRaw != 0x100040 || h.HasVertexMapRaw != 0 || h.ExternalSelectorRaw != 0 || h.HasMaterialsRaw != 1 || h.ModeRaw != 0 || h.TreeKindRaw != 1 || p.InputSHA256() != physicalTestSHA(raw) {
			t.Fatal("accepted stream escaped explicit profile", h, e)
		}
		if tag, e := p.AABBEncodingTag(); e != nil || tag != -1 {
			t.Fatal("tree encoding", tag, e)
		}
		if _, e := parsePhysicalBlobOwned(raw); !errors.Is(e, ErrPhysicalBlobProfile) {
			t.Fatal("legacy reader accepted new flags", e)
		}
		for i := 0; i < int(h.TriangleCount); i++ {
			tri, e := p.Triangle(i)
			_, present, me := p.Material(i)
			if e != nil || me != nil || !present {
				t.Fatal("accepted triangle/material inaccessible", i, e, me)
			}
			for _, v := range tri {
				if v >= h.VertexCount {
					t.Fatal("unvalidated index")
				}
				if _, e := p.VertexBits(int(v)); e != nil {
					t.Fatal(e)
				}
			}
		}
	})
}
