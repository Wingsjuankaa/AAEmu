package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"
)

func compiledSimpleNodeFixture(props string, version uint32) ([]byte, [3]int) {
	width := 16
	if version == 0x745 {
		width = 20
	}
	sizes := [3]int{220 + len(props), 276, 424}
	offsets := [3]int{24 + 3*width, 24 + 3*width + sizes[0], 24 + 3*width + sizes[0] + sizes[1]}
	raw := make([]byte, offsets[2]+sizes[2])
	copy(raw, "CryTek\x00\x00")
	put := func(at int, w uint32) { binary.LittleEndian.PutUint32(raw[at:], w) }
	put(8, 0xffff0000)
	put(12, version)
	put(16, 20)
	put(20, 3)
	ids := [3]uint32{31, 47, 59}
	kinds := [3]uint32{0xcccc000b, 0xcccc0000, 0xcccc0014}
	vers := [3]uint32{0x823, 0x800, 0x800}
	for i := 0; i < 3; i++ {
		table := 24 + i*width
		off := offsets[i]
		for j, w := range []uint32{kinds[i], vers[i], uint32(off), ids[i]} {
			put(table+4*j, w)
			put(off+4*j, w)
		}
		if width == 20 {
			put(table+16, uint32(sizes[i]))
		}
	}
	n, m := offsets[0], offsets[1]
	copy(raw[n+16:n+80], "ordinary_node")
	put(n+0x50, ids[1])
	put(n+0x54, 0xffffffff)
	put(n+0x5c, ids[2])
	put(n+0xd8, uint32(len(props)))
	offs := [12]int{0x64, 0x74, 0x84, 0x94, 0x68, 0x78, 0x88, 0x98, 0x6c, 0x7c, 0x8c, 0x9c}
	mat := [12]uint32{0x3f999999, 0, 0, 0x80000000, 0, 0x3f999999, 0, 0xc04fab6f, 0, 0, 0x3f999999, 1}
	for i, o := range offs {
		put(n+o, mat[i])
	}
	copy(raw[n+220:], props)
	// Slots are raw references only: missing positive and negative IDs remain data.
	put(m+0x6c, 0)
	put(m+0x70, 42)
	put(m+0x74, 0xfffffffe)
	put(m+0x78, 0x7fffffff)
	put(m+24, 23)
	put(m+28, 60)
	return raw, offsets
}
func compiledSimpleNodeParse(t testing.TB, raw []byte) *CGF {
	t.Helper()
	c, e := parseCGFOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func TestCGFCompiledSimpleNodeOriginalEvidence(t *testing.T) {
	path := os.Getenv("ZONEGO_SIMPLE_NODE_VECTORS")
	base := os.Getenv("ZONEGO_SIMPLE_NODE_CGF_ROOT")
	if path == "" || base == "" {
		t.Skip("original selected corpus supplied by focused proof")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != os.Getenv("ZONEGO_SIMPLE_NODE_VECTORS_SHA") {
		t.Fatal("vector SHA")
	}
	var fixture struct {
		Cases []struct {
			Key, Relative, SHA256 string
			Accept                bool
			Expected              CGFCompiledSimpleNodeEvidence
		}
	}
	if e = json.Unmarshal(raw, &fixture); e != nil {
		t.Fatal(e)
	}
	if len(fixture.Cases) != 4 {
		t.Fatal("original corpus count")
	}
	accepted := 0
	for _, v := range fixture.Cases {
		c, e := LoadCGF(filepath.Join(base, filepath.FromSlash(v.Relative)), v.SHA256)
		if e != nil {
			t.Fatalf("%s %v", v.Key, e)
		}
		before := sha256.Sum256(c.data)
		got, e := InspectCGFCompiledSimpleNode(c)
		if v.Accept {
			accepted++
			if e != nil {
				t.Fatalf("%s %v", v.Key, e)
			}
			metadataSource := compiledSimpleNodeMetadataOnly(t, c, got)
			metadataGot, metadataErr := inspectCGFCompiledSimpleNodeMetadata(metadataSource, c.inputSHA)
			if metadataErr != nil || metadataGot != got {
				t.Fatalf("%s metadata-only source differs: %v", v.Key, metadataErr)
			}
			for _, ch := range metadataSource.directory {
				if ch.TypeRaw != 0xcccc000b && ch.TypeRaw != 0xcccc0000 && ch.ID != got.ArchivedMaterialID {
					if _, e := metadataSource.noGeometryBytes(ch); e == nil {
						t.Fatal("unretained visual/physical payload fabricated")
					}
					break
				}
			}
			if got != v.Expected {
				t.Fatalf("%s detached evidence differs\ngot%+v\nwant%+v", v.Key, got, v.Expected)
			}
			if got.NativeEligibility != PhysicalNativeEligibilityUnknown || got.TransformPolicy != NodeTransformIgnoredOnlyInCompiledSimpleProfile {
				t.Fatal("policy")
			}
			if _, e := BindCGFPhysics(c); e == nil {
				t.Fatal("existing identity binder unexpectedly relaxed")
			}
		} else if !errors.Is(e, ErrCGFCompiledSimpleNodeProfile) {
			t.Fatalf("%s expected rejected compound: %v", v.Key, e)
		}
		if sha256.Sum256(c.data) != before {
			t.Fatal("input mutated")
		}
	}
	if accepted != 3 {
		t.Fatal(accepted)
	}
	t.Logf("three original single roots and one rejected compound compared")
}
func TestCGFCompiledSimpleNodeMetadataAndFraming(t *testing.T) {
	for _, version := range []uint32{0x744, 0x745} {
		for _, props := range []string{"", "LastPose = undefined\r\n", "LASTPOSE = UNDEFINED\r\n"} {
			raw, off := compiledSimpleNodeFixture(props, version)
			c := compiledSimpleNodeParse(t, raw)
			got, e := InspectCGFCompiledSimpleNode(c)
			if e != nil {
				t.Fatal(e)
			}
			if got.SourceHeader.Version != version || got.SourceCGFBytes != uint32(len(raw)) || got.SourceCGFSHA256 != sha256.Sum256(raw) {
				t.Fatal("source")
			}
			if got.MatrixRaw34Bits[0] != 0x3f999999 || got.MatrixRaw34Bits[7] != 0xc04fab6f || got.MatrixRaw34Bits[3] != 0x80000000 || got.MatrixRaw34Bits[11] != 1 {
				t.Fatal("raw matrix changed")
			}
			if got.ArchivedSlotIDs != [4]int32{0, 42, -2, 0x7fffffff} {
				t.Fatal("slot interpretation")
			}
			if got.PropertiesBytes != uint32(len(props)) || string(got.PropertiesRaw[:len(props)]) != props {
				t.Fatal("raw properties")
			}
			if got.PropertiesPolicy == CGFCompiledSimpleNodePropertiesEmpty && props != "" {
				t.Fatal("property policy")
			}
			if got.NodeSHA256 != sha256.Sum256(raw[off[0]:off[1]]) || got.MeshSHA256 != sha256.Sum256(raw[off[1]:off[2]]) || got.MaterialSHA256 != sha256.Sum256(raw[off[2]:]) {
				t.Fatal("whole chunk hashes")
			}
			if got.MeshHeaderRaw[0] != 0 || binary.LittleEndian.Uint32(got.MeshHeaderRaw[0x70:]) != 42 {
				t.Fatal("complete Mesh800 raw preservation")
			}
		}
	}
	// Signed Node IDs are generic; parent<=0 is the demonstrated no-link domain.
	for _, parent := range []uint32{0, 0xffffffff, 0xfffffffb} {
		raw, off := compiledSimpleNodeFixture("", 0x745)
		binary.LittleEndian.PutUint32(raw[24+12:], 0xffffffe0)
		binary.LittleEndian.PutUint32(raw[off[0]+12:], 0xffffffe0)
		binary.LittleEndian.PutUint32(raw[off[0]+0x54:], parent)
		c := compiledSimpleNodeParse(t, raw)
		got, e := InspectCGFCompiledSimpleNode(c)
		if e != nil || got.NodeChunk.ID != -32 || uint32(got.ArchivedParentID) != parent {
			t.Fatal("signed IDs", e)
		}
	}
}
func TestCGFCompiledSimpleNodeRejectsUnsupported(t *testing.T) {
	if _, e := InspectCGFCompiledSimpleNode(nil); !errors.Is(e, ErrCGFCompiledSimpleNodeProfile) {
		t.Fatal(e)
	}
	if _, e := InspectCGFCompiledSimpleNode(&CGF{}); !errors.Is(e, ErrCGFCompiledSimpleNodeProfile) {
		t.Fatal("zero value", e)
	}
	type mutation struct {
		name string
		fn   func([]byte, [3]int)
	}
	set := func(b []byte, at int, v uint32) { binary.LittleEndian.PutUint32(b[at:], v) }
	changeType := func(b []byte, o [3]int, row int, v uint32) { set(b, 24+20*row, v); set(b, o[row], v) }
	mutations := []mutation{
		{"filetype", func(b []byte, o [3]int) { set(b, 8, 0xffff0001) }},
		{"zero Nodes", func(b []byte, o [3]int) { changeType(b, o, 0, 0xcccc000e) }},
		{"two Nodes", func(b []byte, o [3]int) { changeType(b, o, 2, 0xcccc000b) }},
		{"zero Meshes", func(b []byte, o [3]int) { changeType(b, o, 1, 0xcccc000e) }},
		{"two Meshes", func(b []byte, o [3]int) { changeType(b, o, 2, 0xcccc0000) }},
		{"Node version", func(b []byte, o [3]int) { set(b, 28, 0x824); set(b, o[0]+4, 0x824) }},
		{"Node high bit", func(b []byte, o [3]int) { set(b, 28, 0x80000823); set(b, o[0]+4, 0x80000823) }},
		{"Mesh high bit", func(b []byte, o [3]int) { set(b, 48, 0x80000800); set(b, o[1]+4, 0x80000800) }},
		{"material type", func(b []byte, o [3]int) { changeType(b, o, 2, 0xcccc000e) }},
		{"empty name", func(b []byte, o [3]int) { b[o[0]+16] = 0 }},
		{"unterminated name", func(b []byte, o [3]int) {
			for i := 0; i < 64; i++ {
				b[o[0]+16+i] = 'x'
			}
		}},
		{"helper name", func(b []byte, o [3]int) { b[o[0]+16] = '$' }},
		{"proxy marker", func(b []byte, o [3]int) { clear(b[o[0]+16 : o[0]+80]); copy(b[o[0]+16:], "myPhYsIcSpRoXy") }},
		{"parent", func(b []byte, o [3]int) { set(b, o[0]+0x54, 31) }},
		{"children", func(b []byte, o [3]int) { set(b, o[0]+0x58, 1) }},
		{"zero MeshID", func(b []byte, o [3]int) { set(b, o[0]+0x50, 0) }},
		{"missing MeshID", func(b []byte, o [3]int) { set(b, o[0]+0x50, 71) }},
		{"negative MaterialID", func(b []byte, o [3]int) { set(b, o[0]+0x5c, 0xffffffff) }},
		{"missing MaterialID", func(b []byte, o [3]int) { set(b, o[0]+0x5c, 72) }},
		{"properties negative", func(b []byte, o [3]int) { set(b, o[0]+0xd8, 0xffffffff) }},
		{"properties huge", func(b []byte, o [3]int) { set(b, o[0]+0xd8, 0x7fffffff) }},
		{"properties truncated", func(b []byte, o [3]int) { set(b, o[0]+0xd8, 22) }},
		{"embedded header", func(b []byte, o [3]int) { set(b, o[0]+8, 0) }},
		{"Mesh size", func(b []byte, o [3]int) { set(b, 24+20+16, 275) }},
		{"material size", func(b []byte, o [3]int) { set(b, 24+40+16, 423) }},
	}
	for _, m := range mutations {
		t.Run(m.name, func(t *testing.T) {
			raw, off := compiledSimpleNodeFixture("", 0x745)
			m.fn(raw, off)
			c, e := parseCGFOwned(raw)
			if e != nil {
				return
			}
			if _, e := InspectCGFCompiledSimpleNode(c); !errors.Is(e, ErrCGFCompiledSimpleNodeProfile) {
				t.Fatal(e)
			}
		})
	}
	for _, props := range []string{"mass = 1", "density = 1", "deformable", "lastpose = something\r\n", "lastpose = undefined\n", " lastpose=undefined \r\n", "lastpose = undefined\x00\n"} {
		raw, _ := compiledSimpleNodeFixture(props, 0x745)
		if _, e := InspectCGFCompiledSimpleNode(compiledSimpleNodeParse(t, raw)); !errors.Is(e, ErrCGFCompiledSimpleNodeProfile) {
			t.Fatalf("props%q %v", props, e)
		}
	}
	offsets := [12]int{0x64, 0x74, 0x84, 0x94, 0x68, 0x78, 0x88, 0x98, 0x6c, 0x7c, 0x8c, 0x9c}
	for _, at := range offsets {
		for _, w := range []uint32{0x7f800000, 0xff800000, 0x7fc12345} {
			raw, o := compiledSimpleNodeFixture("", 0x745)
			set(raw, o[0]+at, w)
			if _, e := InspectCGFCompiledSimpleNode(compiledSimpleNodeParse(t, raw)); !errors.Is(e, ErrCGFCompiledSimpleNodeProfile) {
				t.Fatal("finite lab gate", e)
			}
		}
	}
}
func TestCGFCompiledSimpleNodeDetachedNoAllocShare(t *testing.T) {
	raw, _ := compiledSimpleNodeFixture("LastPose = undefined\r\n", 0x745)
	c := compiledSimpleNodeParse(t, raw)
	want, e := InspectCGFCompiledSimpleNode(c)
	if e != nil {
		t.Fatal(e)
	}
	if n := testing.AllocsPerRun(100, func() { _, _ = InspectCGFCompiledSimpleNode(c) }); n != 0 {
		t.Fatalf("allocs%v", n)
	}
	var inspectType func(reflect.Type)
	inspectType = func(typ reflect.Type) {
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Map, reflect.String, reflect.Interface, reflect.Chan, reflect.Func, reflect.UnsafePointer:
			t.Fatalf("evidence retains %v", typ)
		case reflect.Array:
			inspectType(typ.Elem())
		case reflect.Struct:
			for i := 0; i < typ.NumField(); i++ {
				inspectType(typ.Field(i).Type)
			}
		}
	}
	inspectType(reflect.TypeOf(want))
	copyResult := want
	copyResult.MeshHeaderRaw[0] ^= 255
	copyResult.PropertiesRaw[0] ^= 255
	got, e := InspectCGFCompiledSimpleNode(c)
	if e != nil || got != want {
		t.Fatal("result alias", e)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 32; j++ {
				got, e := InspectCGFCompiledSimpleNode(c)
				if e != nil || got != want {
					t.Error("shared evidence", e)
					return
				}
			}
		}()
	}
	wg.Wait()
	path := filepath.Join(t.TempDir(), "node.cgf")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(raw)
	owned, e := LoadCGF(path, hex.EncodeToString(h[:]))
	if e != nil {
		t.Fatal(e)
	}
	detached, e := InspectCGFCompiledSimpleNode(owned)
	if e != nil {
		t.Fatal(e)
	}
	owned = nil
	runtime.GC()
	if e := os.WriteFile(path, []byte{0}, 0600); e != nil {
		t.Fatal(e)
	}
	if detached != want {
		t.Fatal("detached source provenance")
	}
}
func FuzzCGFCompiledSimpleNode(f *testing.F) {
	for _, props := range []string{"", "LastPose = undefined\r\n"} {
		raw, _ := compiledSimpleNodeFixture(props, 0x745)
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 4096 {
			return
		}
		raw := append([]byte(nil), b...)
		c, e := parseCGFOwned(raw)
		if e != nil {
			return
		}
		before := sha256.Sum256(c.data)
		a, e := InspectCGFCompiledSimpleNode(c)
		z, g := InspectCGFCompiledSimpleNode(c)
		if (e == nil) != (g == nil) || e == nil && a != z || before != sha256.Sum256(c.data) {
			t.Fatal("determinism or mutation")
		}
	})
}

// This test source has a complete validated directory and only three selected
// raw payloads. It has no CGF pointer or reconstructed full input buffer.
type compiledSimpleNodeMetadataOnlySource struct {
	header       CGFHeader
	bytes        int
	directory    []CGFChunk
	headerRaw    [20]byte
	directoryRaw []byte
	selected     [3]CGFChunk
	raw          [3][]byte
}

func (s *compiledSimpleNodeMetadataOnlySource) Header() CGFHeader { return s.header }
func (s *compiledSimpleNodeMetadataOnlySource) InputBytes() int   { return s.bytes }
func (s *compiledSimpleNodeMetadataOnlySource) ChunkCount() int   { return len(s.directory) }
func (s *compiledSimpleNodeMetadataOnlySource) Chunk(i int) (CGFChunk, error) {
	if i < 0 || i >= len(s.directory) {
		return CGFChunk{}, ErrCGF
	}
	return s.directory[i], nil
}
func (s *compiledSimpleNodeMetadataOnlySource) noGeometryBytes(ch CGFChunk) ([]byte, error) {
	for i, c := range s.selected {
		if c == ch {
			return s.raw[i], nil
		}
	}
	return nil, ErrCGFBinding
}
func (s *compiledSimpleNodeMetadataOnlySource) noGeometryHeaderBytes() []byte { return s.headerRaw[:] }
func (s *compiledSimpleNodeMetadataOnlySource) noGeometryDirectoryBytes() []byte {
	return s.directoryRaw
}
func compiledSimpleNodeMetadataOnly(t testing.TB, c *CGF, ev CGFCompiledSimpleNodeEvidence) *compiledSimpleNodeMetadataOnlySource {
	t.Helper()
	s := &compiledSimpleNodeMetadataOnlySource{header: c.Header(), bytes: c.InputBytes(), directory: make([]CGFChunk, c.ChunkCount()), selected: [3]CGFChunk{ev.NodeChunk, ev.MeshChunk, ev.MaterialChunk}}
	copy(s.headerRaw[:], c.noGeometryHeaderBytes())
	s.directoryRaw = append([]byte(nil), c.noGeometryDirectoryBytes()...)
	for i := range s.directory {
		ch, e := c.Chunk(i)
		if e != nil {
			t.Fatal(e)
		}
		s.directory[i] = ch
	}
	for i, ch := range s.selected {
		b, e := c.noGeometryBytes(ch)
		if e != nil {
			t.Fatal(e)
		}
		s.raw[i] = append([]byte(nil), b...)
	}
	return s
}
func TestCGFCompiledSimpleNodeMetadataSourceSamePredicate(t *testing.T) {
	for _, props := range []string{"", "LastPose = undefined\r\n"} {
		raw, _ := compiledSimpleNodeFixture(props, 0x745)
		c := compiledSimpleNodeParse(t, raw)
		want, e := InspectCGFCompiledSimpleNode(c)
		if e != nil {
			t.Fatal(e)
		}
		source := compiledSimpleNodeMetadataOnly(t, c, want)
		sha := c.inputSHA
		c = nil
		raw = nil
		runtime.GC()
		got, e := inspectCGFCompiledSimpleNodeMetadata(source, sha)
		if e != nil || got != want {
			t.Fatal("partial source predicate differs", e)
		}
		if n := testing.AllocsPerRun(100, func() { _, _ = inspectCGFCompiledSimpleNodeMetadata(source, sha) }); n != 0 {
			t.Fatal("metadata source allocations", n)
		}
		before := source.raw[0][0]
		got.MeshHeaderRaw[0] ^= 255
		if source.raw[0][0] != before {
			t.Fatal("output alias")
		}
		// Corrupt only the retained raw Node, without inventing a full CGF.
		binary.LittleEndian.PutUint32(source.raw[0][0x58:], 1)
		if _, e := inspectCGFCompiledSimpleNodeMetadata(source, sha); !errors.Is(e, ErrCGFCompiledSimpleNodeProfile) {
			t.Fatal("shared child gate", e)
		}
		binary.LittleEndian.PutUint32(source.raw[0][0x58:], 0)
		source.raw[1] = source.raw[1][:275]
		if _, e := inspectCGFCompiledSimpleNodeMetadata(source, sha); !errors.Is(e, ErrCGFCompiledSimpleNodeProfile) {
			t.Fatal("shared raw extent gate", e)
		}
	}
	if _, e := inspectCGFCompiledSimpleNodeMetadata(nil, [32]byte{}); !errors.Is(e, ErrCGFCompiledSimpleNodeProfile) {
		t.Fatal(e)
	}
}
