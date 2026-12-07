package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"
)

func physicalTestSHA(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func physicalTestBox() []byte {
	b := make([]byte, 204)
	binary.LittleEndian.PutUint32(b, 1)
	for i := 4; i < 68; i++ {
		b[i] = byte(i * 17)
	}
	for i := 72; i < 200; i++ {
		b[i] = byte(i * 31)
	}
	binary.LittleEndian.PutUint32(b[200:], 0x80000000)
	return b
}
func physicalTestMesh() []byte {
	var b bytes.Buffer
	w := func(x any) {
		if e := binary.Write(&b, binary.LittleEndian, x); e != nil {
			panic(e)
		}
	}
	w(uint32(1))
	b.Write(make([]byte, 64))
	w(uint32(1))
	w([4]uint32{4, 2, 0xffffffff, 0x20})
	w(byte(255))
	w([4]uint16{2, 0, 2, 1})
	w(byte(0))
	w([12]uint32{0x80000000, 0x7fc12345, 0x3f800000, 0, 1, 2, 3, 4, 5, 6, 7, 8})
	w([6]uint16{0, 1, 2, 2, 3, 1})
	w(byte(7))
	w([2]byte{5, 9})
	w([16]byte{0xff, 1, 2, 3})
	w(uint32(0))
	w([8]uint32{0, 0xffffffff, 0x80000000, 3, 4, 5, 6, 7})
	w(uint32(0))
	w(uint32(3))
	for i := 0; i < 3; i++ {
		var node [72]byte
		for j := range node {
			node[j] = byte(i + j)
		}
		first, count := uint32(i), uint32(1)
		if i == 2 {
			first = 0x80000000
			count = 0
		}
		binary.LittleEndian.PutUint32(node[64:], first)
		binary.LittleEndian.PutUint32(node[68:], count)
		w(node)
	}
	w([4]uint32{0xffffffff, 0x80000000, 0, 123})
	return b.Bytes()
}

func physicalTestAABB(flags uint32) []byte {
	raw := physicalTestMesh()
	p, e := parsePhysicalBlobOwned(raw)
	if e != nil {
		panic(e)
	}
	b := append([]byte(nil), raw[:p.layout.TreeNodes.Offset-8]...)
	binary.LittleEndian.PutUint32(b[84:], flags)
	put := func(v uint32) { var word [4]byte; binary.LittleEndian.PutUint32(word[:], v); b = append(b, word[:]...) }
	put(1)
	put(0xffffffff)
	put(3)
	for row := 0; row < 3; row++ {
		var node [12]byte
		binary.LittleEndian.PutUint32(node[:], uint32(row))
		for i := 4; i < 10; i++ {
			node[i] = byte(row + i)
		}
		node[10] = 1
		if row == 2 {
			binary.LittleEndian.PutUint32(node[:], 0xffffffff)
			node[10] = 0
		}
		b = append(b, node[:]...)
	}
	for i := 0; i < 15; i++ {
		put(0x80000000 + uint32(i))
	}
	for _, v := range []uint32{0xffffffff, 0x80000000, 0, 123} {
		put(v)
	}
	return b
}
func physicalTestParse(t *testing.T, b []byte) *PhysicalBlob {
	t.Helper()
	p, e := parsePhysicalBlobOwned(append([]byte(nil), b...))
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestPhysicalBlobRawFieldsRemapAndUnknowns(t *testing.T) {
	raw := physicalTestMesh()
	p := physicalTestParse(t, raw)
	h, e := p.MeshHeader()
	if e != nil || h.VertexCount != 4 || h.TriangleCount != 2 || h.TreeNodeCount != 3 || h.FlagsRaw != 0x20 || h.FieldA8Raw != 0xffffffff || h.HasVertexMapRaw != 255 || h.HasMaterialsRaw != 7 {
		t.Fatalf("%+v %v", h, e)
	}
	if p.InputBytes() != len(raw) || p.InputSHA256() != physicalTestSHA(raw) || p.IndexBytes() != 0 {
		t.Fatal("input ownership metadata")
	}
	a, _ := p.Triangle(0)
	z, _ := p.Triangle(1)
	if a != [3]uint32{2, 0, 2} || z != [3]uint32{2, 1, 0} {
		t.Fatalf("remap %v %v", a, z)
	}
	archived, _ := p.ArchivedTriangle(0)
	if archived != [3]uint16{0, 1, 2} {
		t.Fatal(archived)
	}
	v, _ := p.VertexBits(0)
	if v != [3]uint32{0x80000000, 0x7fc12345, 0x3f800000} {
		t.Fatal("float bits changed", v)
	}
	f, _ := p.Vertex(0)
	if math.Float32bits(f.X) != v[0] || math.Float32bits(f.Y) != v[1] {
		t.Fatal("value access normalized bits")
	}
	for i, want := range []byte{5, 9} {
		got, present, _ := p.Material(i)
		if !present || got != want {
			t.Fatal(got)
		}
	}
	first, count, e := p.TreeNodeRange(2)
	if e != nil || first != (-1<<31) || count != 0 {
		t.Fatal(first, count, e)
	}
	pairs, _ := p.ParameterPairs()
	if pairs[1] != 0xffffffff || pairs[2] != 0x80000000 {
		t.Fatal("opaque pairs")
	}
	trailer, _ := p.TreeTrailer()
	if binary.LittleEndian.Uint32(trailer[:]) != 0xffffffff {
		t.Fatal("trailer")
	}
	skip, _ := p.Skipped16()
	if skip[0] != 255 {
		t.Fatal("skipped bytes")
	}
	// Neither node/triangle ratio nor overlap/coverage is inferred as a format rule.
	layout := p.Layout()
	overlap := append([]byte(nil), raw...)
	for i := uint32(0); i < 2; i++ {
		binary.LittleEndian.PutUint32(overlap[layout.TreeNodes.Offset+i*72+64:], 0)
		binary.LittleEndian.PutUint32(overlap[layout.TreeNodes.Offset+i*72+68:], 2)
	}
	if _, e = parsePhysicalBlobOwned(overlap); e != nil {
		t.Fatal("invented leaf partition rule", e)
	}
	if p.Kind().String() != "CTriMesh" || PhysicalKind(99).String() != "UNKNOWN" {
		t.Fatal("kind")
	}
}
func TestPhysicalBlobAllTruncationsProfilesAndRanges(t *testing.T) {
	for _, raw := range [][]byte{physicalTestBox(), physicalTestMesh(), physicalTestAABB(0x40), physicalTestOmit(physicalTestMesh(), true), physicalTestOmit(physicalTestMesh(), false), physicalTestOmit(physicalTestOmit(physicalTestMesh(), true), false)} {
		for n := 0; n < len(raw); n++ {
			if _, e := parsePhysicalBlobOwned(raw[:n]); !errors.Is(e, ErrPhysicalBlob) {
				t.Fatalf("accepted truncation %d/%d: %v", n, len(raw), e)
			}
		}
		if _, e := parsePhysicalBlobOwned(append(append([]byte(nil), raw...), 0)); e == nil {
			t.Fatal("accepted suffix")
		}
	}
	raw := physicalTestMesh()
	p := physicalTestParse(t, raw)
	l := p.Layout()
	cases := []struct {
		name  string
		at    uint32
		value uint32
		word  bool
	}{
		{"marker", 0, 2, true}, {"kind", 68, 4, true}, {"negative vertices", 72, 0xffffffff, true},
		{"vertices budget", 72, MaxPhysicalVertices + 1, true}, {"triangles budget", 76, MaxPhysicalTriangles + 1, true},
		{"external selector", l.Vertices.Offset - 1, 1, false},
		{"generated mode", l.Skipped16.Offset + 16, 1, true},
		{"other tree", l.TreeNodes.Offset - 8, 1, true},
		{"tree budget", l.TreeNodes.Offset - 4, MaxPhysicalTreeNodes + 1, true},
		{"negative leaf first", l.TreeNodes.Offset + 64, 0xffffffff, true},
		{"leaf count overflow", l.TreeNodes.Offset + 68, 0x7fffffff, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := append([]byte(nil), raw...)
			if c.word {
				binary.LittleEndian.PutUint32(b[c.at:], c.value)
			} else {
				b[c.at] = byte(c.value)
			}
			if _, e := parsePhysicalBlobOwned(b); !errors.Is(e, ErrPhysicalBlob) {
				t.Fatal("accepted invalid/unsupported input", e)
			}
		})
	}
	for _, off := range []uint32{l.VertexMap.Offset, l.Indices.Offset} {
		b := append([]byte(nil), raw...)
		binary.LittleEndian.PutUint16(b[off:], 4)
		if _, e := parsePhysicalBlobOwned(b); e == nil {
			t.Fatal("range accepted", off)
		}
	}
	for _, kind := range []uint32{2, 3, 4, 5, 6, 0xffffffff} {
		b := physicalTestBox()
		binary.LittleEndian.PutUint32(b[68:], kind)
		if _, e := parsePhysicalBlobOwned(b); !errors.Is(e, ErrPhysicalBlobProfile) {
			t.Fatal(kind, e)
		}
	}
}
func TestPhysicalBlobVerifiedLoadCopiesAndConcurrentSharing(t *testing.T) {
	raw := physicalTestBox()
	path := filepath.Join(t.TempDir(), "box.blob")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := LoadPhysicalBlob(path, ""); e == nil {
		t.Fatal("missing SHA")
	}
	if _, e := LoadPhysicalBlob(path, physicalTestSHA([]byte("wrong"))); e == nil {
		t.Fatal("bad SHA")
	}
	box, e := LoadPhysicalBlob(path, physicalTestSHA(raw))
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, bytes.Repeat([]byte{0}, len(raw)), 0600); e != nil {
		t.Fatal(e)
	}
	meta := box.Metadata64()
	meta[0] ^= 255
	if box.Metadata64()[0] == meta[0] {
		t.Fatal("metadata alias")
	}
	v, _ := box.Box64()
	v[0] ^= 255
	again, _ := box.Box64()
	if v == again {
		t.Fatal("box alias")
	}
	tree, word, _ := box.SingleBoxTree()
	if word != (-1 << 31) {
		t.Fatal("unknown tree word coerced")
	}
	tree[0] ^= 255
	tree2, _, _ := box.SingleBoxTree()
	if tree == tree2 {
		t.Fatal("tree alias")
	}
	dst := make([]byte, 5)
	if n, e := box.ReadAt(dst, 0); n != 5 || e != nil {
		t.Fatal(n, e)
	}
	dst[0] = 99
	if n, e := box.ReadAt(dst, int64(box.InputBytes()-2)); n != 2 || !errors.Is(e, io.EOF) {
		t.Fatal(n, e)
	}
	if _, e := box.ReadAt(dst, -1); e == nil {
		t.Fatal("negative read")
	}
	if _, e := box.SpanSHA256(PhysicalSpan{(^uint32(0)), (^uint32(0))}); e == nil {
		t.Fatal("span overflow")
	}
	mesh := physicalTestParse(t, physicalTestMesh())
	want, _ := mesh.MappedIndicesSHA256()
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				if got, e := mesh.MappedIndicesSHA256(); e != nil || got != want {
					t.Error("shared read changed")
				}
				n, _ := mesh.TreeNode(0)
				n[0] ^= 255
				_, _ = mesh.Vertex(j % 4)
				_, _, _ = mesh.Material(j % 2)
			}
		}()
	}
	wg.Wait()
	if box.InputSHA256() != physicalTestSHA(raw) {
		t.Fatal("file mutation affected verified buffer")
	}
	for _, i := range []int{-1, 4, int(^uint(0) >> 1)} {
		if _, e := mesh.Vertex(i); e == nil {
			t.Fatal("vertex bounds", i)
		}
	}
	for _, i := range []int{-1, 2, int(^uint(0) >> 1)} {
		if _, e := mesh.Triangle(i); e == nil {
			t.Fatal("triangle bounds", i)
		}
	}
	if _, e := box.MeshHeader(); e == nil {
		t.Fatal("box mesh header")
	}
	if _, e := mesh.Box64(); e == nil {
		t.Fatal("mesh box")
	}
	if a := testing.AllocsPerRun(100, func() { _, _ = mesh.Triangle(0); _, _ = mesh.VertexBits(0); _, _ = mesh.TreeNode(0) }); a != 0 {
		t.Fatal("element access allocated", a)
	}
	typ := reflect.TypeOf(PhysicalBlob{})
	slices := 0
	for i := 0; i < typ.NumField(); i++ {
		if typ.Field(i).Type.Kind() == reflect.Slice {
			slices++
		}
	}
	if slices != 1 {
		t.Fatal("expected one retained byte buffer", slices)
	}
}
func FuzzPhysicalBlob(f *testing.F) {
	f.Add(physicalTestBox())
	f.Add(physicalTestMesh())
	f.Add(physicalTestAABB(0x40))
	f.Add([]byte{1})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1024*1024 {
			return
		} // fuzz execution budget, not a format bound
		p, e := parsePhysicalBlobOwned(b)
		if e != nil {
			return
		}
		if p.InputSHA256() != physicalTestSHA(b) || p.InputBytes() != len(b) {
			t.Fatal("accepted input identity")
		}
		if p.kind == PhysicalBox {
			_, _ = p.Box64()
			_, _, _ = p.SingleBoxTree()
		} else {
			for _, i := range []int{0, int(p.mesh.VertexCount) - 1} {
				if _, e := p.VertexBits(i); e != nil {
					t.Fatal(e)
				}
			}
			for _, i := range []int{0, int(p.mesh.TriangleCount) - 1} {
				if _, e := p.Triangle(i); e != nil {
					t.Fatal(e)
				}
			}
			if p.mesh.TreeKindRaw == 0 {
				_, _ = p.TreeNode(int(p.mesh.TreeNodeCount) - 1)
			} else {
				if _, e := p.AABBNodeRaw(int(p.mesh.TreeNodeCount) - 1); e != nil {
					t.Fatal(e)
				}
				_, _ = p.AABBFrame60()
				_, _ = p.AABBEncodingTag()
			}
		}
	})
}

// Integration uses previously extracted immutable assets and frozen Python
// vectors. File offsets are fixture provenance, not a CGF/Node/Mesh importer.
func TestPhysicalBlobFrozenPythonVectors(t *testing.T) {
	assets, vectors := os.Getenv("ZONEGO_PHYSICAL_ASSETS"), os.Getenv("ZONEGO_PHYSICAL_VECTORS")
	if assets == "" || vectors == "" {
		t.Skip("set both physical asset/vector paths for evidence integration")
	}
	type trace struct {
		Offset, Bytes uint32
		Label, SHA256 string
	}
	type sample struct {
		Path      string
		CGFSHA    string `json:"cgf_sha256"`
		BlobSHA   string `json:"blob_sha256"`
		BlobBytes int    `json:"blob_bytes"`
		Metadata  string `json:"descriptor_metadata64_hex"`
		Kind      uint32 `json:"geometry_kind"`
		Reads     []trace
		Mesh      struct {
			Vertices     uint32    `json:"vertex_count"`
			Triangles    uint32    `json:"triangle_count"`
			VerticesSHA  string    `json:"vertices_sha256"`
			IndicesSHA   string    `json:"mapped_indices_u32_sha256"`
			MaterialsSHA string    `json:"materials_sha256"`
			Skipped      string    `json:"skipped16_hex"`
			Pairs        [8]uint32 `json:"parameter_pairs_words"`
		}
		Tree struct {
			Nodes    uint32 `json:"node_count"`
			NodesSHA string `json:"raw_nodes_sha256"`
			Trailer  string `json:"trailer4words_hex"`
			Box      string `json:"box64_hex"`
			Word     int32  `json:"field50"`
		}
	}
	var v struct{ Samples []sample }
	b, e := os.ReadFile(vectors)
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	offsets := map[string]int{"game/objects/env/01_nuia/001_ncom/proxy_box.cgf": 1260, "game/objects/env/08_dungeon/arena_1on1/arena_proxy.cgf": 1352, "game/objects/env/08_dungeon/arena_1on1/arena_wall_a.cgf": 63428}
	if len(v.Samples) != 3 {
		t.Fatal("expected three frozen fixtures")
	}
	for _, s := range v.Samples {
		t.Run(filepath.Base(s.Path), func(t *testing.T) {
			cgf, e := os.ReadFile(filepath.Join(assets, filepath.FromSlash(s.Path)))
			if e != nil {
				t.Fatal(e)
			}
			if physicalTestSHA(cgf) != s.CGFSHA {
				t.Fatal("source CGF identity")
			}
			off, ok := offsets[s.Path]
			if !ok || off+s.BlobBytes > len(cgf) {
				t.Fatal("fixture range")
			}
			blob := cgf[off : off+s.BlobBytes]
			path := filepath.Join(t.TempDir(), "stream.blob")
			if e = os.WriteFile(path, blob, 0600); e != nil {
				t.Fatal(e)
			}
			p, e := LoadPhysicalBlob(path, s.BlobSHA)
			if e != nil {
				t.Fatal(e)
			}
			meta := p.Metadata64()
			if p.Kind() != PhysicalKind(s.Kind) || p.InputBytes() != s.BlobBytes || hex.EncodeToString(meta[:]) != s.Metadata {
				t.Fatal("header/metadata")
			}
			// Every Python read span is compared, including all opaque bytes and headers.
			covered := uint32(0)
			for _, r := range s.Reads {
				if r.Offset != covered {
					t.Fatal("non-integral oracle trace")
				}
				covered += r.Bytes
				got, e := p.SpanSHA256(PhysicalSpan{r.Offset, r.Bytes})
				if e != nil || got != r.SHA256 {
					t.Fatalf("read %s %v", r.Label, e)
				}
			}
			if int(covered) != p.InputBytes() {
				t.Fatal("oracle EOF")
			}
			if p.Kind() == PhysicalBox {
				raw, _ := p.Box64()
				tree, word, _ := p.SingleBoxTree()
				if !bytes.Equal(raw[:], blob[72:136]) || hex.EncodeToString(tree[:]) != s.Tree.Box || word != s.Tree.Word {
					t.Fatal("box/tree fields")
				}
				return
			}
			h, _ := p.MeshHeader()
			if h.VertexCount != s.Mesh.Vertices || h.TriangleCount != s.Mesh.Triangles || h.TreeNodeCount != s.Tree.Nodes {
				t.Fatal("counts")
			}
			vh, mh, nh := sha256.New(), sha256.New(), sha256.New()
			var vb [12]byte
			for i := uint32(0); i < h.VertexCount; i++ {
				bits, e := p.VertexBits(int(i))
				if e != nil {
					t.Fatal(e)
				}
				for j := range bits {
					binary.LittleEndian.PutUint32(vb[j*4:], bits[j])
				}
				vh.Write(vb[:])
			}
			for i := uint32(0); i < h.TriangleCount; i++ {
				m, present, e := p.Material(int(i))
				if e != nil {
					t.Fatal(e)
				}
				if !present {
					t.Fatal("fixture materials unexpectedly absent")
				}
				mh.Write([]byte{m})
			}
			for i := uint32(0); i < h.TreeNodeCount; i++ {
				n, e := p.TreeNode(int(i))
				if e != nil {
					t.Fatal(e)
				}
				nh.Write(n[:])
			}
			ih, _ := p.MappedIndicesSHA256()
			if fmt.Sprintf("%x", vh.Sum(nil)) != s.Mesh.VerticesSHA || ih != s.Mesh.IndicesSHA || fmt.Sprintf("%x", mh.Sum(nil)) != s.Mesh.MaterialsSHA || fmt.Sprintf("%x", nh.Sum(nil)) != s.Tree.NodesSHA {
				t.Fatal("complete geometry arrays differ from Python")
			}
			skip, _ := p.Skipped16()
			pairs, _ := p.ParameterPairs()
			trailer, _ := p.TreeTrailer()
			if hex.EncodeToString(skip[:]) != s.Mesh.Skipped || pairs != s.Mesh.Pairs || hex.EncodeToString(trailer[:]) != s.Tree.Trailer {
				t.Fatal("opaque tail fields")
			}
		})
	}
}

// Remove optional payload and its presence byte without fabricating a different
// native read order. Caller input remains unchanged.
func physicalTestOmit(raw []byte, vertexMap bool) []byte {
	p, e := parsePhysicalBlobOwned(raw)
	if e != nil {
		panic(e)
	}
	span := p.layout.Materials
	if vertexMap {
		span = p.layout.VertexMap
	}
	b := append([]byte(nil), raw...)
	b[span.Offset-1] = 0
	return append(b[:span.Offset], b[span.Offset+span.Size:]...)
}
func TestPhysicalBlobAbsentMapAndMaterials(t *testing.T) {
	for _, maps := range []bool{false, true} {
		for _, mats := range []bool{false, true} {
			raw := physicalTestMesh()
			if !maps {
				raw = physicalTestOmit(raw, true)
			}
			if !mats {
				raw = physicalTestOmit(raw, false)
			}
			p := physicalTestParse(t, raw)
			h, _ := p.MeshHeader()
			if p.HasVertexMap() != maps || p.HasMaterials() != mats || (h.HasVertexMapRaw != 0) != maps || (h.HasMaterialsRaw != 0) != mats {
				t.Fatal("presence lost")
			}
			tri, _ := p.Triangle(0)
			want := [3]uint32{0, 1, 2}
			if maps {
				want = [3]uint32{2, 0, 2}
			}
			if tri != want {
				t.Fatal("missing-map indices", tri)
			}
			value, present, e := p.Material(0)
			if e != nil || present != mats || (present && value != 5) {
				t.Fatal("material presence", value, present, e)
			}
			_, present, e = p.VertexMap(0)
			if e != nil || present != maps {
				t.Fatal("map presence", present, e)
			}
			if (!maps && p.Layout().VertexMap.Size != 0) || (!mats && p.Layout().Materials.Size != 0) {
				t.Fatal("absent span allocated")
			}
		}
	}
}

func TestPhysicalBlobAABBFlagsRawLayoutCopiesAndConsumer(t *testing.T) {
	for _, flags := range []uint32{0x20, 0x40} {
		raw := physicalTestAABB(flags)
		p := physicalTestParse(t, raw)
		h, _ := p.MeshHeader()
		l, e := p.AABBLayout()
		if e != nil || h.FlagsRaw != flags || h.TreeKindRaw != 1 || h.VertexCount != 4 || h.TreeNodeCount != 3 || p.Layout().TreeNodes != (PhysicalSpan{}) || l.Header.Size != 8 || l.Nodes.Size != 36 || l.Frame.Size != 60 || l.Trailer.Size != 16 || l.Trailer.Offset+16 != uint32(len(raw)) {
			t.Fatal("wrong AABB/COBB profile separation")
		}
		if tag, e := p.AABBEncodingTag(); e != nil || tag != -1 {
			t.Fatal("raw tag")
		}
		if runtime.GOARCH == "amd64" && reflect.TypeOf(*p).Size() != 200 {
			t.Fatal("descriptor grew", reflect.TypeOf(*p).Size())
		}
		for row := 0; row < 3; row++ {
			n, e := p.AABBNodeRaw(row)
			first, count, re := p.AABBNodeRange(row)
			if e != nil || re != nil || !bytes.Equal(n[:], raw[int(l.Nodes.Offset)+row*12:int(l.Nodes.Offset)+(row+1)*12]) || first != binary.LittleEndian.Uint32(n[:]) || count != n[10] {
				t.Fatal("AABB node projection")
			}
			n[0] ^= 255
			again, _ := p.AABBNodeRaw(row)
			if n == again {
				t.Fatal("mutable node alias")
			}
		}
		frame, e := p.AABBFrame60()
		if e != nil || !bytes.Equal(frame[:], raw[l.Frame.Offset:l.Frame.Offset+60]) {
			t.Fatal("raw frame60")
		}
		frame[0] ^= 255
		other, _ := p.AABBFrame60()
		if frame == other {
			t.Fatal("mutable frame alias")
		}
		for _, row := range []int{-1, 3} {
			if _, e := p.AABBNodeRaw(row); e == nil {
				t.Fatal("AABB row bounds")
			}
		}
		if _, e := p.TreeNode(0); e == nil {
			t.Fatal("CAABB treated as72-byte COBB node")
		}
		if _, _, e := p.TreeNodeRange(0); e == nil {
			t.Fatal("CAABB treated as COBB range")
		}
		base := physicalTestParse(t, physicalTestMesh())
		for row := 0; row < 2; row++ {
			a, _ := p.Triangle(row)
			b, _ := base.Triangle(row)
			if a != b {
				t.Fatal("flags/tree changed archived remap")
			}
		}
		if n := testing.AllocsPerRun(100, func() {
			_, _ = p.AABBLayout()
			_, _ = p.AABBNodeRaw(0)
			_, _, _ = p.AABBNodeRange(0)
			_, _ = p.AABBFrame60()
			_, _ = p.Triangle(0)
		}); n != 0 {
			t.Fatal("AABB consumer allocation", n)
		}
		var wg sync.WaitGroup
		failed := make(chan bool, 4)
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := 0; j < 100; j++ {
					n, e := p.AABBNodeRaw(0)
					if e != nil || binary.LittleEndian.Uint32(n[:]) != 0 {
						failed <- true
						return
					}
					n[0] ^= 255
				}
			}()
		}
		wg.Wait()
		close(failed)
		for range failed {
			t.Fatal("AABB concurrent mutation")
		}
	}
	for _, raw := range [][]byte{physicalTestBox(), physicalTestMesh()} {
		p := physicalTestParse(t, raw)
		if _, e := p.AABBLayout(); e == nil {
			t.Fatal("non-CAABB layout accepted")
		}
		if _, e := p.AABBNodeRaw(0); e == nil {
			t.Fatal("non-CAABB node accepted")
		}
		if _, e := p.AABBFrame60(); e == nil {
			t.Fatal("non-CAABB frame accepted")
		}
	}
	// The original reader tests these flag bits independently of the tree word.
	cobb := physicalTestMesh()
	binary.LittleEndian.PutUint32(cobb[84:], 0x40)
	p := physicalTestParse(t, cobb)
	if p.mesh.FlagsRaw != 0x40 || p.mesh.TreeKindRaw != 0 {
		t.Fatal("invented flags/tree coupling")
	}
}

func TestPhysicalBlobAABBStrictFlagsTagsRangesAndEOF(t *testing.T) {
	for _, flag := range []uint32{0, 1, 0x21, 0x41, 0x60, 0x80, 0x8000, 0x8020, 0x8040, 0x400020, 0xffffffff} {
		for _, raw := range [][]byte{physicalTestMesh(), physicalTestAABB(0x40)} {
			binary.LittleEndian.PutUint32(raw[84:], flag)
			if p, e := parsePhysicalBlobOwned(raw); p != nil || !errors.Is(e, ErrPhysicalBlobProfile) {
				t.Fatal("accepted unproved flags", flag, e)
			}
		}
	}
	raw := physicalTestAABB(0x40)
	p := physicalTestParse(t, raw)
	l, _ := p.AABBLayout()
	for _, tag := range []uint32{0, 1, 270, 0xfffffffe, 0x80000000} {
		b := append([]byte(nil), raw...)
		binary.LittleEndian.PutUint32(b[l.Header.Offset:], tag)
		if p, e := parsePhysicalBlobOwned(b); p != nil || !errors.Is(e, ErrPhysicalBlobProfile) {
			t.Fatal("accepted unproved encoding", tag, e)
		}
	}
	for _, count := range []uint32{0, MaxPhysicalTreeNodes + 1, 0xffffffff} {
		b := append([]byte(nil), raw...)
		binary.LittleEndian.PutUint32(b[l.Header.Offset+4:], count)
		if p, e := parsePhysicalBlobOwned(b); p != nil || e == nil {
			t.Fatal("AABB count budget")
		}
	}
	for _, first := range []uint32{2, 0xffffffff} {
		b := append([]byte(nil), raw...)
		binary.LittleEndian.PutUint32(b[l.Nodes.Offset:], first)
		if p, e := parsePhysicalBlobOwned(b); p != nil || e == nil {
			t.Fatal("AABB positive leaf range")
		}
	}
	b := append([]byte(nil), raw...)
	b[l.Nodes.Offset+10] = 255
	if _, e := parsePhysicalBlobOwned(b); e == nil {
		t.Fatal("AABB count-byte range")
	}
	for n := 0; n < len(raw); n++ {
		if _, e := parsePhysicalBlobOwned(raw[:n]); e == nil {
			t.Fatalf("AABB accepted prefix%d", n)
		}
	}
	if _, e := parsePhysicalBlobOwned(append(append([]byte(nil), raw...), 0)); e == nil {
		t.Fatal("AABB accepted trailing byte")
	}
}

// Four original0x40 fixtures retain archived arrays, not native final compacted
// arrays. Their independently projected triangle XYZ hashes prove geometry is
// unchanged by the native tail-copy/index-subtraction, without running the DLL.
func TestPhysicalBlobFlags40FrozenPythonVectors(t *testing.T) {
	assets, vectors := os.Getenv("ZONEGO_PHYSICAL_FLAGS40_CGFS"), os.Getenv("ZONEGO_PHYSICAL_FLAGS40_VECTORS")
	if assets == "" || vectors == "" {
		t.Skip("set flags40 CGF/vector paths for original evidence")
	}
	type read struct {
		Offset, Bytes uint32
		Label, SHA256 string
	}
	type sample struct {
		Path              string
		CGFSHA            string `json:"cgf_sha256"`
		BlobSHA           string `json:"blob_sha256"`
		BlobBytes         uint32 `json:"blob_bytes"`
		StreamOffset      uint32 `json:"source_stream_offset"`
		Vertices          uint32 `json:"vertex_count"`
		Triangles         uint32 `json:"triangle_count"`
		Base              uint32 `json:"native_min_base"`
		CompactedVertices uint32 `json:"native_compacted_vertex_count"`
		BeforeHash        string `json:"triangle_xyz_bits_sha256_before_compaction"`
		AfterHash         string `json:"triangle_xyz_bits_sha256_after_static_compaction"`
		Reads             []read `json:"all_reads"`
		Tree              struct {
			Tag      int32  `json:"encoding_tag_raw"`
			Nodes    uint32 `json:"node_count"`
			NodesSHA string `json:"raw_nodes_sha256"`
			Trailer  string `json:"trailer4words_raw_hex"`
		} `json:"CAABBTree"`
	}
	var v struct{ Samples []sample }
	encoded, e := os.ReadFile(vectors)
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(encoded, &v); e != nil {
		t.Fatal(e)
	}
	if len(v.Samples) != 4 {
		t.Fatal("expected four original fixtures")
	}
	for _, s := range v.Samples {
		t.Run(filepath.Base(s.Path), func(t *testing.T) {
			cgf, e := os.ReadFile(filepath.Join(assets, filepath.FromSlash(s.Path)))
			if e != nil {
				t.Fatal(e)
			}
			if physicalTestSHA(cgf) != s.CGFSHA || uint64(s.StreamOffset)+uint64(s.BlobBytes) > uint64(len(cgf)) {
				t.Fatal("CGF identity/range")
			}
			blob := cgf[s.StreamOffset : s.StreamOffset+s.BlobBytes]
			path := filepath.Join(t.TempDir(), "physical.blob")
			if e = os.WriteFile(path, blob, 0600); e != nil {
				t.Fatal(e)
			}
			p, e := LoadPhysicalBlob(path, s.BlobSHA)
			if e != nil {
				t.Fatal(e)
			}
			h, _ := p.MeshHeader()
			a, e := p.AABBLayout()
			if e != nil || h.FlagsRaw != 0x40 || h.TreeKindRaw != 1 || h.VertexCount != s.Vertices || h.VertexCount == s.CompactedVertices || h.TriangleCount != s.Triangles || h.TreeNodeCount != s.Tree.Nodes || s.Tree.Tag != -1 {
				t.Fatal("archived metadata renamed/compacted or wrong tree")
			}
			covered := uint32(0)
			reads := make(map[string]read)
			for _, r := range s.Reads {
				if r.Offset != covered {
					t.Fatal("noncontiguous native trace")
				}
				covered += r.Bytes
				digest, e := p.SpanSHA256(PhysicalSpan{r.Offset, r.Bytes})
				if e != nil || digest != r.SHA256 {
					t.Fatal("native read differs", r.Label, e)
				}
				reads[r.Label] = r
			}
			if covered != s.BlobBytes {
				t.Fatal("not exact EOF")
			}
			l := p.Layout()
			for row := uint32(0); row < h.VertexCount; row++ {
				bits, e := p.VertexBits(int(row))
				if e != nil {
					t.Fatal(e)
				}
				for i, word := range bits {
					if word != binary.LittleEndian.Uint32(blob[l.Vertices.Offset+row*12+uint32(i*4):]) {
						t.Fatal("vertex bits")
					}
				}
			}
			geometryHash, compactedHash := sha256.New(), sha256.New()
			var xyz [12]byte
			for row := uint32(0); row < h.TriangleCount; row++ {
				raw, e := p.ArchivedTriangle(int(row))
				if e != nil {
					t.Fatal(e)
				}
				mapped, e := p.Triangle(int(row))
				if e != nil {
					t.Fatal(e)
				}
				for i, index := range raw {
					if index != binary.LittleEndian.Uint16(blob[l.Indices.Offset+row*6+uint32(i*2):]) {
						t.Fatal("archived index")
					}
					mapValue, ok, e := p.VertexMap(int(index))
					if e != nil || !ok || mapped[i] != uint32(mapValue) {
						t.Fatal("mapped index")
					}
				}
				for _, index := range mapped {
					bits, e := p.VertexBits(int(index))
					if e != nil {
						t.Fatal(e)
					}
					for i, word := range bits {
						binary.LittleEndian.PutUint32(xyz[i*4:], word)
					}
					geometryHash.Write(xyz[:])
					if index < s.Base {
						t.Fatal("unsafe native base")
					}
					newIndex := index - s.Base
					off := l.Vertices.Offset + s.Base*12 + newIndex*12
					compactedHash.Write(blob[off : off+12])
				}
				m, ok, e := p.Material(int(row))
				if e != nil || !ok || m != blob[l.Materials.Offset+row] {
					t.Fatal("material bytes")
				}
			}
			if fmt.Sprintf("%x", geometryHash.Sum(nil)) != s.BeforeHash || fmt.Sprintf("%x", compactedHash.Sum(nil)) != s.AfterHash || s.BeforeHash != s.AfterHash {
				t.Fatal("triangle XYZ geometry changed under native compaction")
			}
			nh := sha256.New()
			for row := uint32(0); row < h.TreeNodeCount; row++ {
				node, e := p.AABBNodeRaw(int(row))
				if e != nil {
					t.Fatal(e)
				}
				nh.Write(node[:])
				first, count, e := p.AABBNodeRange(int(row))
				if e != nil || first != binary.LittleEndian.Uint32(node[:]) || count != node[10] {
					t.Fatal("AABB range")
				}
			}
			if fmt.Sprintf("%x", nh.Sum(nil)) != s.Tree.NodesSHA {
				t.Fatal("all AABB nodes differ")
			}
			tag, e := p.AABBEncodingTag()
			if e != nil || tag != -1 {
				t.Fatal("tag")
			}
			frame, e := p.AABBFrame60()
			if e != nil || !bytes.Equal(frame[:], blob[a.Frame.Offset:a.Frame.Offset+60]) {
				t.Fatal("frame")
			}
			tail, e := p.TreeTrailer()
			if e != nil || hex.EncodeToString(tail[:]) != s.Tree.Trailer {
				t.Fatal("trailer")
			}
			if _, e := p.TreeNode(0); e == nil {
				t.Fatal("new tree mislabeled COBB72")
			}
		})
	}
}
