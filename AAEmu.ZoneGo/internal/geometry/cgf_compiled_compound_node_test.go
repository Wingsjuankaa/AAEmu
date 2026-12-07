package geometry

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func compiledCompoundTestEntries(children int) []cgfbTestEntry {
	a := noGeometryTestEntries()
	cgfbTestPut(a[0].data, 0x58, uint32(children))
	cgfbTestPut(a[5].data, 16, 0)
	clear(a[6].data[16:40])
	cgfbTestPut(a[6].data, 24, 1)
	cgfbTestPut(a[6].data, 28, 12)
	nodeBase, meshBase, physBase := 1000, 100, 2000
	if children >= 100 {
		nodeBase, meshBase, physBase = 200000, 100000, 300000
	}
	for i := 0; i < children; i++ {
		n := append([]byte(nil), a[0].data...)
		clear(n[16:80])
		copy(n[16:80], fmt.Sprintf("ordinary-child-%d", i))
		cgfbTestPut(n, 0x50, uint32(meshBase+i))
		cgfbTestPut(n, 0x54, 15)
		cgfbTestPut(n, 0x58, 0)
		cgfbTestPut(n, 0x9c, 0xc0322000)
		cgfbTestPut(n, 0xd8, 3)
		n = append(n, []byte("box")...)
		m := append([]byte(nil), a[1].data...)
		cgfbTestPut(m, 24, 0)
		cgfbTestPut(m, 28, 0)
		cgfbTestPut(m, 0x6c, uint32(physBase+i))
		a = append(a, cgfbTestEntry{int32(nodeBase + i), 0xcccc000b, 0x823, n}, cgfbTestEntry{int32(meshBase + i), 0xcccc0000, 0x800, m}, cgfbTestEntry{int32(physBase + i), 0xcccc0018, 0x800, make([]byte, 40)})
	}
	return a
}

// Test-only immutable partial source: complete selected metadata/header/dir,
// no visual/physical payload. It does not reconstruct a fake CGF or use Root WIP.
type compoundTestMetadata struct {
	header    CGFHeader
	input     int
	sha       [32]byte
	chunks    []CGFChunk
	raw       [][]byte
	head, dir []byte
}

func compoundTestPartial(c *CGF) *compoundTestMetadata {
	p := &compoundTestMetadata{header: c.Header(), input: c.InputBytes(), sha: c.inputSHA, head: append([]byte(nil), c.noGeometryHeaderBytes()...), dir: append([]byte(nil), c.noGeometryDirectoryBytes()...)}
	for i := 0; i < c.ChunkCount(); i++ {
		ch, _ := c.Chunk(i)
		p.chunks = append(p.chunks, ch)
		var b []byte
		if noGeometryRequired(ch.TypeRaw) {
			r, _ := c.noGeometryBytes(ch)
			b = append([]byte(nil), r...)
		}
		p.raw = append(p.raw, b)
	}
	return p
}
func (p *compoundTestMetadata) Header() CGFHeader { return p.header }
func (p *compoundTestMetadata) InputBytes() int   { return p.input }
func (p *compoundTestMetadata) ChunkCount() int   { return len(p.chunks) }
func (p *compoundTestMetadata) Chunk(i int) (CGFChunk, error) {
	if i < 0 || i >= len(p.chunks) {
		return CGFChunk{}, ErrCGF
	}
	return p.chunks[i], nil
}
func (p *compoundTestMetadata) noGeometryBytes(ch CGFChunk) ([]byte, error) {
	for i, c := range p.chunks {
		if c == ch && p.raw[i] != nil {
			return p.raw[i], nil
		}
	}
	return nil, ErrCGF
}
func (p *compoundTestMetadata) noGeometryHeaderBytes() []byte    { return p.head }
func (p *compoundTestMetadata) noGeometryDirectoryBytes() []byte { return p.dir }
func (p *compoundTestMetadata) hash() [32]byte {
	h := sha256.New()
	h.Write(p.head)
	h.Write(p.dir)
	for _, b := range p.raw {
		h.Write(b)
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}
func compiledCompoundTestInspect(t testing.TB, raw []byte) (*CGF, *CGFCompiledCompoundMetadata) {
	t.Helper()
	c, e := parseCGFOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	v, e := InspectCGFCompiledCompound(c)
	if e != nil {
		t.Fatal(e)
	}
	return c, v
}
func TestCompiledCompoundOriginalAndMetadata(t *testing.T) {
	base := os.Getenv("ZONEGO_COMPOUND_CGF_ROOT")
	if base == "" {
		t.Skip("original selected CGFs supplied by focused proof")
	}
	key := "game/objects/env/01_nuia/001_ndeco/old/illuminator01.cgf"
	c, e := LoadCGF(filepath.Join(base, "extracted", filepath.FromSlash(key)), "639fc9ddb336263df7dedf52633f331a53a01caa0b06d60300cba1079e176e02")
	if e != nil {
		t.Fatal(e)
	}
	v, e := InspectCGFCompiledCompound(c)
	if e != nil {
		t.Fatal(e)
	}
	if v.NodeCount() != 2 || v.NativeEligibility != PhysicalNativeEligibilityUnknown {
		t.Fatal("summary")
	}
	root, e := v.Node(0)
	if e != nil {
		t.Fatal(e)
	}
	child, e := v.Node(1)
	if e != nil {
		t.Fatal(e)
	}
	if root.NodeChunk.ID != 19 || root.ArchivedMeshID != 18 || root.ArchivedSlotIDs != [4]int32{} || root.ArchivedChildCount != 1 || root.ProfilePartRow != 0 {
		t.Fatal("root", root)
	}
	if child.NodeChunk.ID != 28 || child.ArchivedMeshID != 27 || child.ArchivedParentID != 19 || child.ArchivedSlotIDs != [4]int32{26, 0, 0, 0} || child.MatrixRaw34Bits[11] != 0xc0322000 || child.PropertiesRaw != [3]byte{'b', 'o', 'x'} || child.ProfilePartRow != 1 {
		t.Fatal("child", child)
	}
	ev := v.RootNoGeometryEvidence()
	if ev.MeshVertices != 650 || ev.MeshIndices != 1377 || ev.SubsetCount != 3 || ev.MaterialRecordVisits != 4 || ev.ExportFlagsRaw != 0 {
		t.Fatal("scoped evidence", ev)
	}
	for row, want := range []uint32{0xffffffff, 0xffffffff, 0x100} {
		s, e := v.RootSubset(row)
		if e != nil || s.SelectorRaw != want {
			t.Fatal("subset", row, e)
		}
	}
	part, e := CompiledCompoundPartPoseIEEELab(child, math.Float32frombits(0x3f4ccccd))
	if e != nil {
		t.Fatal(e)
	}
	if math.Float32bits(part.Position.Z) != 0xbcb66667 || part.Quaternion != [4]float32{0, 0, 0, 1} || math.Float32bits(part.Scale) != 0x3f4ccccd {
		t.Fatal("part", part)
	}
	partial := compoundTestPartial(c)
	before := partial.hash()
	p, e := inspectCGFCompiledCompoundMetadata(partial, partial.sha)
	if e != nil {
		t.Fatal(e)
	}
	if p.SourceCGFSHA256 != c.inputSHA || p.SourceCGFBytes != uint32(c.InputBytes()) || p.RootNoGeometryEvidence() != ev {
		t.Fatal("partial summary")
	}
	for row := uint32(0); row < v.NodeCount(); row++ {
		a, _ := v.Node(row)
		b, e := p.Node(row)
		if e != nil || a != b {
			t.Fatal("partial evidence", row, e)
		}
	}
	if before != partial.hash() {
		t.Fatal("partial mutated")
	}
	if _, e := InspectCGFCompiledSimpleNode(c); e == nil {
		t.Fatal("singleton API enlarged")
	}
	if _, e := validateNoGeometrySource(c, key); e == nil {
		t.Fatal("global no-geometry enlarged")
	}
}
func TestCompiledCompoundGenericTreeAndScopedRoot(t *testing.T) {
	for _, version := range []uint32{0x744, 0x745} {
		for _, children := range []int{1, 3} {
			a := compiledCompoundTestEntries(children)
			// Add zero-index subset selecting opaque raw100; no geometry is generated.
			cgfbTestPut(a[2].data, 0x9c, 2)
			cgfbTestPut(a[2].data, 0xa4, 6)
			mat := make([]byte, 424)
			copy(mat[24:], "opaque-zero")
			cgfbTestPut(mat, 0x98, 0x100)
			a = append(a, cgfbTestEntry{6, 0xcccc0014, 0x800, mat})
			for i := range a {
				if a[i].kind == 0xcccc0000 {
					cgfbTestPut(a[i].data, 32, 2)
				}
			}
			cgfbTestPut(a[4].data, 20, 2)
			a[4].data = append(a[4].data, make([]byte, 36)...)
			cgfbTestPut(a[4].data, 68+16, 1)
			raw := cgfbTestBuild(a)
			if version == 0x744 {
				raw = noGeometryTest744(a)
			}
			c, v := compiledCompoundTestInspect(t, raw)
			if v.NodeCount() != uint32(children+1) {
				t.Fatal("count")
			}
			subset, e := v.RootSubset(1)
			if e != nil || subset.SelectorRaw != 0x100 || catalogWord(subset.Raw36[:], 4) != 0 {
				t.Fatal("opaque zero")
			}
			previous := uint32(0)
			for row := uint32(1); row < v.NodeCount(); row++ {
				n, e := v.Node(row)
				if e != nil || row > 1 && n.NodeChunk.TableRow <= previous {
					t.Fatal("stable profile order", e)
				}
				previous = n.NodeChunk.TableRow
				if n.RootNodeID != 15 || n.ProfilePartRow != row {
					t.Fatal("IDs")
				}
			}
			partial := compoundTestPartial(c)
			p, e := inspectCGFCompiledCompoundMetadata(partial, c.inputSHA)
			if e != nil {
				t.Fatal(e)
			}
			for row := uint32(0); row < v.NodeCount(); row++ {
				a, _ := v.Node(row)
				b, _ := p.Node(row)
				if a != b {
					t.Fatal("744/745 partial")
				}
			}
		}
	}
}
func TestCompiledCompoundNegativeGates(t *testing.T) {
	if _, e := InspectCGFCompiledCompound(nil); e == nil {
		t.Fatal("nil")
	}
	if _, e := InspectCGFCompiledCompound(&CGF{}); e == nil {
		t.Fatal("zero CGF")
	}
	tests := []struct {
		name   string
		change func([]cgfbTestEntry) []cgfbTestEntry
	}{
		{"parent orphan", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[7].data, 0x54, 777); return a }},
		{"parent cycle", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[7].data, 0x54, 1000); return a }},
		{"root identity", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[0].data, 0x94, 1); return a }},
		{"root negative zero", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[0].data, 0x94, 0x80000000); return a }},
		{"root child count", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[0].data, 0x58, 2); return a }},
		{"child children", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[7].data, 0x58, 1); return a }},
		{"child rotated", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[7].data, 0x64, 0xbf800000); return a }},
		{"child negative zero basis", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[7].data, 0x68, 0x80000000); return a }},
		{"child nonfinite T", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[7].data, 0x9c, 0x7f800000); return a }},
		{"child properties", func(a []cgfbTestEntry) []cgfbTestEntry { copy(a[7].data[220:], "bad"); return a }},
		{"magic main", func(a []cgfbTestEntry) []cgfbTestEntry {
			clear(a[7].data[16:80])
			copy(a[7].data[16:], "main")
			return a
		}},
		{"magic group", func(a []cgfbTestEntry) []cgfbTestEntry { copy(a[7].data[16:], "group"); return a }},
		{"export CommonMaterial", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[5].data, 16, 1); return a }},
		{"root slot", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[1].data, 0x6c, 2000); return a }},
		{"child negative slot", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[8].data, 0x6c, 0xffffffff); return a }},
		{"child no slot", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[8].data, 0x6c, 0); return a }},
		{"child extra slot", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[8].data, 0x70, 2000); return a }},
		{"child dangling subsets", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[8].data, 36, 777); return a }},
		{"child subset count mismatch", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[8].data, 32, 2); return a }},
		{"child material selector out of range", func(a []cgfbTestEntry) []cgfbTestEntry {
			subset := append([]byte(nil), a[4].data...)
			cgfbTestPut(subset, 48, 99)
			a = append(a, cgfbTestEntry{3333, 0xcccc0017, 0x800, subset})
			cgfbTestPut(a[8].data, 36, 3333)
			return a
		}},
		{"child dangling slot", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[8].data, 0x6c, 777); return a }},
		{"Mesh instancing", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[7].data, 0x50, 14); return a }},
		{"physical unreferenced", func(a []cgfbTestEntry) []cgfbTestEntry {
			return append(a, cgfbTestEntry{2222, 0xcccc0018, 0x800, make([]byte, 40)})
		}},
		{"physical bad version", func(a []cgfbTestEntry) []cgfbTestEntry { a[9].version = 0x801; return a }},
		{"root selector1000", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[3].data, 0x98, 0x1000); return a }},
		{"root selector1100", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[3].data, 0x98, 0x1100); return a }},
		{"root subsets range", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[4].data, 36, 6); return a }},
		{"material cycle", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[2].data, 0xa0, 4); return a }},
		{"material replacement", func(a []cgfbTestEntry) []cgfbTestEntry { cgfbTestPut(a[7].data, 0x5c, 5); return a }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, e := parseCGFOwned(cgfbTestBuild(tc.change(compiledCompoundTestEntries(1))))
			if e != nil {
				t.Fatal(e)
			}
			if _, e := InspectCGFCompiledCompound(c); e == nil {
				t.Fatal("accepted")
			}
		})
	}
	c, e := parseCGFOwned(cgfbTestBuild(compiledCompoundTestEntries(MaxCGFCompiledCompoundNodes)))
	if e != nil {
		t.Fatal(e)
	}
	if _, e := InspectCGFCompiledCompound(c); e == nil {
		t.Fatal("node budget")
	}
}
func TestCompiledCompoundPartPoseIEEE(t *testing.T) {
	path := os.Getenv("ZONEGO_COMPOUND_PART_VECTORS")
	if path == "" {
		t.Skip("independent rational vectors supplied by focused proof")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != os.Getenv("ZONEGO_COMPOUND_PART_VECTORS_SHA") {
		t.Fatal("SHA")
	}
	var corpus struct {
		Cases []struct {
			Case                            int
			TranslationRawBits              [3]uint32
			EntityScaleBits, ProfilePartRow uint32
			Expected                        []uint32
			Error                           bool
		}
	}
	if e = json.Unmarshal(b, &corpus); e != nil {
		t.Fatal(e)
	}
	if len(corpus.Cases) != 532 {
		t.Fatal("count")
	}
	for _, v := range corpus.Cases {
		n := CGFCompiledCompoundNodeEvidence{ProfilePartRow: v.ProfilePartRow, MatrixRaw34Bits: [12]uint32{0x3f800000, 0, 0, v.TranslationRawBits[0], 0, 0x3f800000, 0, v.TranslationRawBits[1], 0, 0, 0x3f800000, v.TranslationRawBits[2]}}
		p, e := CompiledCompoundPartPoseIEEELab(n, math.Float32frombits(v.EntityScaleBits))
		if (e != nil) != v.Error {
			t.Fatalf("case%d error%v", v.Case, e)
		}
		if v.Error {
			continue
		}
		got := [8]uint32{math.Float32bits(p.Position.X), math.Float32bits(p.Position.Y), math.Float32bits(p.Position.Z), math.Float32bits(p.Quaternion[0]), math.Float32bits(p.Quaternion[1]), math.Float32bits(p.Quaternion[2]), math.Float32bits(p.Quaternion[3]), math.Float32bits(p.Scale)}
		for i, w := range got {
			if w != v.Expected[i] {
				t.Fatalf("case%d word%d got%x want%x", v.Case, i, w, v.Expected[i])
			}
		}
	}
	n := CGFCompiledCompoundNodeEvidence{}
	if _, e := CompiledCompoundPartPoseIEEELab(n, 1); e == nil {
		t.Fatal("zero basis")
	}
}
func TestCompiledCompoundOwnershipSharingAndAlloc(t *testing.T) {
	c, v := compiledCompoundTestInspect(t, cgfbTestBuild(compiledCompoundTestEntries(1)))
	partial := compoundTestPartial(c)
	p, e := inspectCGFCompiledCompoundMetadata(partial, c.inputSHA)
	if e != nil {
		t.Fatal(e)
	}
	before := partial.hash()
	want, _ := p.Node(1)
	if a := testing.AllocsPerRun(100, func() {
		n, e := p.Node(1)
		if e != nil || n != want {
			panic("value getter")
		}
	}); a != 0 {
		t.Fatal("Node allocations", a)
	}
	if a := testing.AllocsPerRun(100, func() {
		_, e := CompiledCompoundPartPoseIEEELab(want, 0.8)
		if e != nil {
			panic(e)
		}
	}); a != 0 {
		t.Fatal("part allocations", a)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 32; j++ {
				n, e := p.Node(1)
				if e != nil || n != want {
					t.Error("shared")
					return
				}
			}
		}()
	}
	wg.Wait()
	if before != partial.hash() {
		t.Fatal("mutated")
	}
	got, _ := p.Node(1)
	got.MatrixRaw34Bits[11] = 0
	again, _ := p.Node(1)
	if again != want {
		t.Fatal("returned alias")
	}
	if v.NodeCount() != 2 {
		t.Fatal("CGF retained correctly")
	}
	if _, e := p.Node(p.NodeCount()); e == nil {
		t.Fatal("range")
	}
}
func FuzzCompiledCompoundMetadata(f *testing.F) {
	f.Add(cgfbTestBuild(compiledCompoundTestEntries(1)))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 64*1024 {
			return
		}
		c, e := parseCGFOwned(append([]byte(nil), b...))
		if e != nil {
			return
		}
		before := sha256.Sum256(c.data)
		a, e := InspectCGFCompiledCompound(c)
		z, g := InspectCGFCompiledCompound(c)
		if (e == nil) != (g == nil) {
			t.Fatal("determinism")
		}
		if e == nil {
			if a.NodeCount() != z.NodeCount() {
				t.Fatal("count")
			}
			for row := uint32(0); row < a.NodeCount(); row++ {
				x, e := a.Node(row)
				y, g := z.Node(row)
				if e != nil || g != nil || x != y {
					t.Fatal("evidence")
				}
			}
		}
		if before != sha256.Sum256(c.data) {
			t.Fatal("mutated")
		}
	})
}
