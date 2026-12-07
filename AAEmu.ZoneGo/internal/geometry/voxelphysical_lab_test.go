package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"runtime"
	"sync"
	"testing"
)

// Synthetic read-order fixture: reuse committed raw CAABB bytes, remove the
// optional map, and change only the separately admitted raw flags/material tag.
// It is not a native capture or a voxel-world admission fixture.
func voxelPhysicalTestEntries(t testing.TB) []cgfbTestEntry {
	t.Helper()
	stream := physicalTestOmit(physicalTestAABB(0x40), true)
	old, e := parsePhysicalBlobOwned(stream)
	if e != nil {
		t.Fatal(e)
	}
	stream[old.layout.Materials.Offset-1] = 1
	binary.LittleEndian.PutUint32(stream[84:], 0x100040)
	raw := make([]byte, 40+len(stream)+3)
	cgfbTestPut(raw, 16, uint32(len(stream)))
	copy(raw[40:], stream)
	copy(raw[40+len(stream):], []byte{7, 8, 9})
	decoy := bytes.Clone(raw)
	decoy[44] ^= 255
	mesh := make([]byte, 276)
	cgfbTestPut(mesh, 24, 4)
	cgfbTestPut(mesh, 28, 6)
	cgfbTestPut(mesh, 0x6c, 81)
	node := make([]byte, 220)
	copy(node[16:80], "ordinary archive node")
	cgfbTestPut(node, 0x50, 47)
	cgfbTestPut(node, 0x54, 0xffffffff)
	for _, off := range []int{0x64, 0x78, 0x8c} {
		cgfbTestPut(node, off, 0x3f800000)
	}
	return []cgfbTestEntry{{93, 0xcccc000b, 0x823, node}, {2, 0xcccc0018, 0x800, decoy}, {47, 0xcccc0000, 0x800, mesh}, {81, 0xcccc0018, 0x800, raw}, {-7, 0xfedcba98, 1, make([]byte, 16)}}
}
func voxelPhysicalTestCGF(t testing.TB, entries []cgfbTestEntry) (*CGF, int) {
	t.Helper()
	c, e := parseCGFOwned(cgfbTestBuild(entries))
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		if ch.TypeRaw == 0xcccc000b {
			return c, i
		}
	}
	t.Fatal("missing synthetic Node")
	return nil, 0
}
func voxelPhysicalTestCompile(t testing.TB) (*CGF, *VoxelPhysicalMeshLab) {
	t.Helper()
	c, row := voxelPhysicalTestCGF(t, voxelPhysicalTestEntries(t))
	m, e := CompileVoxelPhysicalMeshLab(c, row)
	if e != nil {
		t.Fatal(e)
	}
	return c, m
}
func TestVoxelPhysicalMeshLabReferencesProvenanceAndSingleCompactCopy(t *testing.T) {
	c, m := voxelPhysicalTestCompile(t)
	v := m.Provenance()
	p := m.Physical()
	if v.NodeChunk.ID != 93 || v.NodeChunk.TableRow != 0 || v.NodeChunkRow != 4 || v.MeshChunk.ID != 47 || v.PhysicalChunk.ID != 81 || v.ArchivedSlotIDs != [4]int32{81, 0, 0, 0} || v.ArchivedMaterialID != 0 || v.ArchivedParentID != -1 || v.NativeEligibility != PhysicalNativeEligibilityUnknown {
		t.Fatal("reference order/material/eligibility", v)
	}
	if v.SourceCGFSHA256 != sha256.Sum256(c.data) || v.SourceCGFBytes != uint32(c.InputBytes()) || v.SourceCGFChunkCount != uint32(c.ChunkCount()) || v.SourceHeader != c.Header() || v.MeshVertexCountRaw != 4 || v.MeshIndexCountRaw != 6 || v.MatrixRaw16Bits[15] != 0 {
		t.Fatal("source provenance")
	}
	if v.PhysicalStream != (PhysicalSpan{v.PhysicalChunk.Offset + 40, uint32(p.InputBytes())}) || v.PhysicalChunkSuffixBytes != 3 || v.PhysicalStreamSHA256 != sha256.Sum256(p.data) || v.PhysicalStreamSHA256 != sha256.Sum256(c.data[v.PhysicalStream.Offset:v.PhysicalStream.Offset+v.PhysicalStream.Size]) {
		t.Fatal("stream span/suffix/SHA")
	}
	for _, x := range []struct {
		ch   CGFChunk
		hash [32]byte
	}{{v.NodeChunk, v.NodeSHA256}, {v.MeshChunk, v.MeshSHA256}, {v.PhysicalChunk, v.PhysicalChunkSHA256}} {
		if x.hash != sha256.Sum256(c.data[x.ch.Offset:x.ch.Offset+x.ch.Size]) {
			t.Fatal("complete chunk SHA")
		}
	}
	if m.OwnedBytes() != p.InputBytes() || len(p.data) != cap(p.data) || m.OwnedBytes() >= c.InputBytes() || &p.data[0] == &c.data[v.PhysicalStream.Offset] {
		t.Fatal("not exact detached compact copy")
	}
	if h, e := p.MeshHeader(); e != nil || h.FlagsRaw != 0x100040 || h.HasVertexMapRaw != 0 || h.ExternalSelectorRaw != 0 || h.HasMaterialsRaw != 1 || h.TreeKindRaw != 1 {
		t.Fatal(h, e)
	}
	if _, e := CompileVoxelPhysicalMeshLab(c, int(v.NodeChunk.TableRow)); !errors.Is(e, ErrVoxelPhysicalMesh) {
		t.Fatal("TableRow treated as chunk index", e)
	}
	// Ignored words remain opaque, including NaN/sign-bit patterns: the used
	// identity34 gate does not invent homogeneous last-row semantics.
	entries := voxelPhysicalTestEntries(t)
	for i, off := range []int{0x70, 0x80, 0x90, 0xa0} {
		cgfbTestPut(entries[0].data, off, []uint32{0x7fc12345, 0x80000000, 0x7f800000, 0xff800000}[i])
	}
	q, row := voxelPhysicalTestCGF(t, entries)
	z, e := CompileVoxelPhysicalMeshLab(q, row)
	if e != nil || z.Provenance().MatrixRaw16Bits[3] != 0x7fc12345 || z.Provenance().MatrixRaw16Bits[15] != 0xff800000 {
		t.Fatal("unused matrix words interpreted", e)
	}
}
func TestVoxelPhysicalMeshLabMetadataAndReferenceGates(t *testing.T) {
	mutations := []struct {
		name string
		edit func([]cgfbTestEntry) []cgfbTestEntry
	}{
		{"node version", func(x []cgfbTestEntry) []cgfbTestEntry { x[0].version = 0x824; return x }},
		{"node high version", func(x []cgfbTestEntry) []cgfbTestEntry { x[0].version |= 0x80000000; return x }},
		{"node props", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[0].data, 0xd8, 1); return x }},
		{"children", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[0].data, 0x58, 1); return x }},
		{"parent", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[0].data, 0x54, 1); return x }},
		{"material nonzero", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[0].data, 0x5c, 1); return x }},
		{"dangling mesh", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[0].data, 0x50, 900); return x }},
		{"wrong mesh kind", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[0].data, 0x50, 81); return x }},
		{"translation", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[0].data, 0x94, 1); return x }},
		{"negative zero", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[0].data, 0x74, 0x80000000); return x }},
		{"empty name", func(x []cgfbTestEntry) []cgfbTestEntry { x[0].data[16] = 0; return x }},
		{"unterminated name", func(x []cgfbTestEntry) []cgfbTestEntry {
			copy(x[0].data[16:80], bytes.Repeat([]byte{'a'}, 64))
			return x
		}},
		{"proxy name", func(x []cgfbTestEntry) []cgfbTestEntry { copy(x[0].data[16:80], "PhysicsProxy"); return x }},
		{"mesh version", func(x []cgfbTestEntry) []cgfbTestEntry { x[2].version = 0x801; return x }},
		{"mesh flags", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[2].data, 16, 1); return x }},
		{"mesh zero count", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[2].data, 24, 0); return x }},
		{"mesh index alignment", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[2].data, 28, 5); return x }},
		{"mesh huge count", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[2].data, 28, 0xffffffff); return x }},
		{"slot0 zero", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[2].data, 0x6c, 0); return x }},
		{"slot0 negative", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[2].data, 0x6c, 0xffffffff); return x }},
		{"slot0 dangling", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[2].data, 0x6c, 800); return x }},
		{"slot1 negative", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[2].data, 0x70, 0xffffffff); return x }},
		{"slot3 positive", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[2].data, 0x78, 2); return x }},
		{"physical version", func(x []cgfbTestEntry) []cgfbTestEntry { x[3].version = 0x801; return x }},
		{"physical negative size", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[3].data, 16, 0xffffffff); return x }},
		{"physical zero size", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[3].data, 16, 0); return x }},
		{"physical size overflow", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[3].data, 16, 0x7fffffff); return x }},
		{"flags masked", func(x []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(x[3].data, 40+84, 0x40); return x }},
		{"stream EOF", func(x []cgfbTestEntry) []cgfbTestEntry {
			cgfbTestPut(x[3].data, 16, binary.LittleEndian.Uint32(x[3].data[16:])+1)
			return x
		}},
		{"material chunk", func(x []cgfbTestEntry) []cgfbTestEntry {
			return append(x, cgfbTestEntry{8, 0xcccc0014, 0x800, make([]byte, 424)})
		}},
		{"second node", func(x []cgfbTestEntry) []cgfbTestEntry {
			return append(x, cgfbTestEntry{94, 0xcccc000b, 0x823, bytes.Clone(x[0].data)})
		}},
		{"second mesh", func(x []cgfbTestEntry) []cgfbTestEntry {
			return append(x, cgfbTestEntry{48, 0xcccc0000, 0x800, bytes.Clone(x[2].data)})
		}},
	}
	for _, tt := range mutations {
		t.Run(tt.name, func(t *testing.T) {
			c, row := voxelPhysicalTestCGF(t, tt.edit(voxelPhysicalTestEntries(t)))
			m, e := CompileVoxelPhysicalMeshLab(c, row)
			if m != nil || !errors.Is(e, ErrVoxelPhysicalMesh) {
				t.Fatal("gate accepted or partial", e)
			}
		})
	}
	for _, c := range []*CGF{nil, {}, {data: make([]byte, 24)}} {
		if m, e := CompileVoxelPhysicalMeshLab(c, 0); m != nil || !errors.Is(e, ErrVoxelPhysicalMesh) {
			t.Fatal("unverified/zero input", e)
		}
	}
	c, _ := voxelPhysicalTestCompile(t)
	for _, row := range []int{-1, c.ChunkCount(), 1000000} {
		if m, e := CompileVoxelPhysicalMeshLab(c, row); m != nil || !errors.Is(e, ErrVoxelPhysicalMesh) {
			t.Fatal("row bounds", e)
		}
	}
}
func TestVoxelPhysicalMeshLabTruncationHeaderAndRawPayload(t *testing.T) {
	raw := cgfbTestBuild(voxelPhysicalTestEntries(t))
	for n := 0; n < len(raw); n++ {
		c, e := parseCGFOwned(bytes.Clone(raw[:n]))
		if e != nil {
			continue
		}
		for row := 0; row < c.ChunkCount(); row++ {
			if m, e := CompileVoxelPhysicalMeshLab(c, row); m != nil || e == nil {
				t.Fatalf("truncation %d accepted", n)
			}
		}
	}
	for _, edit := range []func([]byte){func(b []byte) { cgfbTestPut(b, 8, 0xffff0001) }, func(b []byte) { _, off := cgfbTestLocate(b, 81); cgfbTestPut(b, off+8, 0) }, func(b []byte) { _, off := cgfbTestLocate(b, 93); cgfbTestPut(b, off+12, 99) }} {
		b := bytes.Clone(raw)
		edit(b)
		c, e := parseCGFOwned(b)
		if e != nil {
			continue
		}
		row := 0
		for i := 0; i < c.ChunkCount(); i++ {
			x, _ := c.Chunk(i)
			if x.TypeRaw == 0xcccc000b {
				row = i
			}
		}
		if m, e := CompileVoxelPhysicalMeshLab(c, row); m != nil || !errors.Is(e, ErrVoxelPhysicalMesh) {
			t.Fatal("header mismatch", e)
		}
	}
	// Physical finite-query policy stays separate from archive import.
	entries := voxelPhysicalTestEntries(t)
	cgfbTestPut(entries[3].data, 40+90, 0x7fc12345)
	c, row := voxelPhysicalTestCGF(t, entries)
	m, e := CompileVoxelPhysicalMeshLab(c, row)
	if e != nil {
		t.Fatal(e)
	}
	v, e := m.Physical().VertexBits(0)
	if e != nil || v[0] != 0x7fc12345 {
		t.Fatal("raw NaN canonicalized/rejected", v, e)
	}
}

var voxelPhysicalTestSink VoxelPhysicalMeshProvenance

func TestVoxelPhysicalMeshLabOwnershipSharingAndZeroAllocationAccessors(t *testing.T) {
	c, m := voxelPhysicalTestCompile(t)
	v := m.Provenance()
	p := m.Physical()
	want := p.inputSHA
	if n := testing.AllocsPerRun(100, func() {
		voxelPhysicalTestSink = m.Provenance()
		_ = m.Physical()
		_ = m.OwnedBytes()
		_, _ = p.VertexBits(0)
		_, _ = p.Triangle(0)
	}); n != 0 {
		t.Fatal("accessor allocation", n)
	}
	copyOfProv := m.Provenance()
	copyOfProv.NameRaw[0] ^= 255
	copyOfProv.PhysicalHeader40Raw[0] ^= 255
	if m.Provenance() != v {
		t.Fatal("provenance aliases")
	}
	for i := range c.data {
		c.data[i] ^= 255
	}
	c = nil
	runtime.GC()
	if sha256.Sum256(p.data) != want || m.Provenance() != v || len(p.data) != cap(p.data) {
		t.Fatal("retained/mutated CGF input")
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				if m.Provenance() != v || sha256.Sum256(m.Physical().data) != want {
					t.Error("shared immutable result")
				}
			}
		}()
	}
	wg.Wait()
	var nilm *VoxelPhysicalMeshLab
	if nilm.Physical() != nil || nilm.OwnedBytes() != 0 || nilm.Provenance() != (VoxelPhysicalMeshProvenance{}) {
		t.Fatal("nil accessors")
	}
}
func FuzzVoxelPhysicalMeshLab(f *testing.F) {
	seed := cgfbTestBuild(voxelPhysicalTestEntries(f))
	f.Add(seed)
	f.Add([]byte{})
	f.Add([]byte("CryTek"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 16384 {
			t.Skip()
		}
		c, e := parseCGFOwned(bytes.Clone(b))
		if e != nil {
			return
		}
		for row := 0; row < c.ChunkCount(); row++ {
			ch, _ := c.Chunk(row)
			if ch.TypeRaw != 0xcccc000b {
				continue
			}
			before := sha256.Sum256(c.data)
			m, e := CompileVoxelPhysicalMeshLab(c, row)
			if sha256.Sum256(c.data) != before {
				t.Fatal("input mutation")
			}
			if e != nil {
				if m != nil || !errors.Is(e, ErrVoxelPhysicalMesh) {
					t.Fatal("partial/classification", e)
				}
				continue
			}
			v := m.Provenance()
			p := m.Physical()
			if p == nil || v.NativeEligibility != PhysicalNativeEligibilityUnknown || p.inputSHA != sha256.Sum256(p.data) || len(p.data) != cap(p.data) || m.OwnedBytes() != p.InputBytes() || &p.data[0] == &c.data[v.PhysicalStream.Offset] {
				t.Fatal("ownership/provenance")
			}
		}
	})
}
