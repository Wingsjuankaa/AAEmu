package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"
	"testing"
)

func xpmFixture(nv uint32, idx []uint16, vmap, tmap []uint16, mats []byte) []byte {
	nt := len(tmap)
	mesh := make([]byte, 276)
	cgfbTestPut(mesh, 24, nv)
	cgfbTestPut(mesh, 28, uint32(len(idx)))
	cgfbTestPut(mesh, 0x24, 8)
	cgfbTestPut(mesh, 0x2c, 9)
	cgfbTestPut(mesh, 0x40, 12)
	cgfbTestPut(mesh, 0x6c, 14)
	pos := make([]byte, 40+int(nv)*12)
	cgfbTestPut(pos, 20, 0)
	cgfbTestPut(pos, 24, nv)
	cgfbTestPut(pos, 28, 12)
	for i := uint32(0); i < nv; i++ {
		cgfbTestPut(pos, 40+int(i)*12, 0x3f800000+i)
		cgfbTestPut(pos, 44+int(i)*12, 0x80000000)
	}
	ix := make([]byte, 40+len(idx)*2)
	cgfbTestPut(ix, 20, 5)
	cgfbTestPut(ix, 24, uint32(len(idx)))
	cgfbTestPut(ix, 28, 2)
	for i, v := range idx {
		binary.LittleEndian.PutUint16(ix[40+2*i:], v)
	}
	sub := make([]byte, 32+36*len(mats))
	cgfbTestPut(sub, 20, uint32(len(mats)))
	for i, mat := range mats {
		at := 32 + 36*i
		cgfbTestPut(sub, at, uint32(i*3))
		cgfbTestPut(sub, at+4, 3)
		cgfbTestPut(sub, at+12, nv)
		cgfbTestPut(sub, at+16, uint32(mat))
	}
	blob := make([]byte, 88+1+int(nv)*2+1+nt*2+16+4+32+4+4+72+16)
	cgfbTestPut(blob, 0, 1)
	cgfbTestPut(blob, 68, 1)
	cgfbTestPut(blob, 72, nv)
	cgfbTestPut(blob, 76, uint32(nt))
	cgfbTestPut(blob, 84, 0x20)
	blob[88] = 1
	at := 89
	for _, v := range vmap {
		binary.LittleEndian.PutUint16(blob[at:], v)
		at += 2
	}
	blob[at] = 1
	at++
	for _, v := range tmap {
		binary.LittleEndian.PutUint16(blob[at:], v)
		at += 2
	}
	at += 16 + 4 + 32 + 4
	cgfbTestPut(blob, at, 1)
	at += 4
	cgfbTestPut(blob, at+68, uint32(nt))
	ph := make([]byte, 40+len(blob))
	cgfbTestPut(ph, 16, uint32(len(blob)))
	copy(ph[40:], blob)
	return cgfbTestBuild([]cgfbTestEntry{{15, 0xcccc0000, 0x800, mesh}, {9, 0xcccc0016, 0x800, pos}, {12, 0xcccc0016, 0x800, ix}, {8, 0xcccc0017, 0x800, sub}, {14, 0xcccc0018, 0x800, ph}})
}
func xpmBasic() []byte {
	return xpmFixture(6, []uint16{0, 1, 2, 3, 4, 5}, []uint16{2, 0, 1, 5, 3, 4}, []uint16{1, 0}, []byte{2, 7})
}
func xpmImport(raw []byte) (*ExternalPhysicalMesh, error) {
	c, e := parseCGFOwned(raw)
	if e != nil {
		return nil, e
	}
	return ImportCGFExternalPhysicalMesh(c, 15, 0)
}
func xpmMust(t *testing.T, b []byte) *ExternalPhysicalMesh {
	t.Helper()
	m, e := xpmImport(b)
	if e != nil {
		t.Fatal(e)
	}
	return m
}
func xpmMutate(b []byte, id int32, off int, value uint32) {
	_, at := cgfbTestLocate(b, id)
	cgfbTestPut(b, at+off, value)
}

func TestExternalPhysicalMeshMapsMaterialsOwnershipAndBounds(t *testing.T) {
	raw := xpmBasic()
	c, e := parseCGFOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	m, e := ImportCGFExternalPhysicalMesh(c, 15, 0)
	if e != nil {
		t.Fatal(e)
	}
	if m.Counts() != (ExternalPhysicalMeshCounts{6, 2, 2}) || m.VertexView().Compacted {
		t.Fatal(m.Counts(), m.VertexView())
	}
	for face, want := range [][3]uint32{{5, 3, 4}, {2, 0, 1}} {
		got, e := m.Triangle(face)
		if e != nil || got != want {
			t.Fatal(face, got, e)
		}
		a, _ := m.ArchivedTriangle(face)
		if a != ([3]uint16{uint16(3 * (1 - face)), uint16(3*(1-face) + 1), uint16(3*(1-face) + 2)}) {
			t.Fatal(a)
		}
		mat, ok, e := m.Material(face)
		if e != nil || !ok || mat != []byte{7, 2}[face] {
			t.Fatal(mat, ok, e)
		}
	}
	prov := m.Provenance()
	if prov.SourceCGFSHA256 != sha256.Sum256(raw) || prov.Chunks[2].ID != 9 || prov.Slot.ArchivedChunkID != 14 || prov.Slot.Slot != 0 {
		t.Fatal(prov)
	}
	// Simulate source lifetime ending/mutating after ownership transfer. The view
	// must contain no retained source pointer or source backing slice.
	hash := m.CompactSHA256()
	for i := range raw {
		raw[i] = 0
	}
	c = nil
	if m.CompactSHA256() != hash {
		t.Fatal("retained source alias")
	}
	v, _ := m.VertexBits(5)
	if v != ([3]uint32{0x3f800005, 0x80000000, 0}) {
		t.Fatal(v)
	}
	prov.Chunks[0].ID = 999
	prov.Slot.Header40Raw[0] = 0
	if m.Provenance().Chunks[0].ID != 15 {
		t.Fatal("mutable metadata alias")
	}
	data := make([]byte, m.InputBytes())
	if n, e := m.ReadCompactAt(data, 0); e != nil || n != len(data) {
		t.Fatal(n, e)
	}
	data[32] = 99
	if m.CompactSHA256() != hash {
		t.Fatal("mutable byte alias")
	}
	if m.InputBytes() != 32+int(m.Layout().NativeBlob.Size)+6*12+6*2+2 || m.IndexBytes() != 0 {
		t.Fatal(m.InputBytes())
	}
	for _, row := range []int{-1, 2, 100} {
		if _, e := m.Triangle(row); e == nil {
			t.Fatal(row)
		}
		if _, _, e := m.Material(row); e == nil {
			t.Fatal(row)
		}
	}
	if _, e := m.VertexBits(6); e == nil {
		t.Fatal("vertex bounds")
	}
	if _, e := m.ReadNativeBlobAt(make([]byte, 1), int64(m.Layout().NativeBlob.Size)); !errors.Is(e, io.EOF) {
		t.Fatal(e)
	}
	for _, m := range []*ExternalPhysicalMesh{nil, {}} {
		if _, e := m.VertexBits(0); e == nil {
			t.Fatal("zero value")
		}
		if _, e := m.Triangle(0); e == nil {
			t.Fatal("zero value")
		}
		if _, _, e := m.Material(0); e == nil {
			t.Fatal("zero value")
		}
	}
	if _, e := ImportCGFExternalPhysicalMesh(&CGF{}, 15, 0); e == nil {
		t.Fatal("zero CGF")
	}
}

func TestExternalPhysicalMeshNativeCompactionView(t *testing.T) {
	identity := make([]uint16, 20)
	for i := range identity {
		identity[i] = uint16(i)
	}
	identity[18] = 0
	m := xpmMust(t, xpmFixture(20, []uint16{15, 16, 17}, identity, []uint16{0}, []byte{3}))
	if m.VertexView() != (ExternalPhysicalVertexView{20, 15, 15, 5, true}) {
		t.Fatal(m.VertexView())
	}
	tr, _ := m.Triangle(0)
	if tr != ([3]uint32{0, 1, 2}) {
		t.Fatal(tr)
	}
	a, _ := m.ArchivedTriangle(0)
	if a != ([3]uint16{15, 16, 17}) {
		t.Fatal(a)
	}
	for k, i := range tr {
		v, _ := m.VertexBits(int(i))
		old, _ := m.ArchivedVertexBits(int(a[k]))
		if v != old {
			t.Fatal("compaction changed triangle XYZ")
		}
	}
	if v, e := m.NativeVertexMap(3); e != nil || v != -15 {
		t.Fatal(v, e)
	}
	for i := range identity {
		identity[i] = uint16(i)
	}
	m = xpmMust(t, xpmFixture(20, []uint16{5, 6, 7}, identity, []uint16{0}, []byte{0}))
	if m.VertexView().Compacted || m.VertexView().CandidateBase != 5 {
		t.Fatal("strict less guard", m.VertexView())
	}
	identity[0] = 15
	identity[1] = 16
	identity[2] = 17
	identity[15] = 1
	m = xpmMust(t, xpmFixture(20, []uint16{0, 1, 2}, identity, []uint16{0}, []byte{0}))
	if m.VertexView().Compacted || m.VertexView().CandidateBase != 1 {
		t.Fatal("second lookup", m.VertexView())
	}
	tr, _ = m.Triangle(0)
	if tr != ([3]uint32{15, 16, 17}) {
		t.Fatal(tr)
	}
}

func TestExternalPhysicalMeshNegativeProfiles(t *testing.T) {
	cases := []struct {
		name   string
		mutate func([]byte)
	}{
		{"position count", func(b []byte) { xpmMutate(b, 9, 24, 7) }},
		{"position stride", func(b []byte) { xpmMutate(b, 9, 28, 8) }},
		{"index selector", func(b []byte) { xpmMutate(b, 12, 20, 0) }},
		{"index stride", func(b []byte) { xpmMutate(b, 12, 28, 4) }},
		{"nonfinite", func(b []byte) { xpmMutate(b, 9, 40, 0x7f800000) }},
		{"NaN", func(b []byte) { xpmMutate(b, 9, 40, 0x7fc00001) }},
		{"external index", func(b []byte) { xpmMutate(b, 12, 40, 6) }},
		{"triangle map", func(b []byte) { _, at := cgfbTestLocate(b, 14); binary.LittleEndian.PutUint16(b[at+40+102:], 2) }},
		{"vertex map", func(b []byte) { _, at := cgfbTestLocate(b, 14); binary.LittleEndian.PutUint16(b[at+40+89:], 6) }},
		{"counts budget", func(b []byte) { xpmMutate(b, 15, 24, MaxPhysicalVertices+1) }},
		{"no stream ID", func(b []byte) { xpmMutate(b, 15, 0x2c, 0) }},
		{"missing ID", func(b []byte) { xpmMutate(b, 15, 0x40, 999) }},
		{"subset gap", func(b []byte) { xpmMutate(b, 8, 32+4, 0) }},
		{"subset overlap", func(b []byte) { xpmMutate(b, 8, 32+36, 0) }},
		{"subset unaligned", func(b []byte) { xpmMutate(b, 8, 32, 1) }},
		{"subset material signed", func(b []byte) { xpmMutate(b, 8, 32+16, 255) }},
		{"subset range", func(b []byte) { xpmMutate(b, 8, 32+4, 9) }},
		{"subset flags", func(b []byte) { xpmMutate(b, 8, 16, 1) }},
		{"blob flags", func(b []byte) { xpmMutate(b, 14, 40+84, 0x40) }},
		{"blob kind", func(b []byte) { xpmMutate(b, 14, 40+68, 0) }},
		{"physical count", func(b []byte) { xpmMutate(b, 14, 40+76, MaxPhysicalTriangles+1) }},
		{"blob length", func(b []byte) { xpmMutate(b, 14, 16, 1) }},
		{"little endian gate", func(b []byte) {
			r, at := cgfbTestLocate(b, 9)
			cgfbTestPut(b, r+4, 0x80000800)
			cgfbTestPut(b, at+4, 0x80000800)
		}},
		{"mismatched embedded header", func(b []byte) { xpmMutate(b, 9, 8, 0) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := xpmBasic()
			tc.mutate(raw)
			if _, e := xpmImport(raw); e == nil {
				t.Fatal("accepted malformed/profile data")
			}
		})
	}
	raw := xpmBasic()
	for n := 0; n < len(raw); n++ {
		if _, e := xpmImport(append([]byte(nil), raw[:n]...)); e == nil {
			t.Fatalf("accepted truncation%d", n)
		}
	}
	c, _ := parseCGFOwned(xpmBasic())
	for _, s := range []uint32{1, 3, 4} {
		if _, e := ImportCGFExternalPhysicalMesh(c, 15, s); e == nil {
			t.Fatal("slot", s)
		}
	}
}

func TestExternalPhysicalMeshSharedZeroAllocation(t *testing.T) {
	m := xpmMust(t, xpmBasic())
	if a := testing.AllocsPerRun(100, func() {
		_, _ = m.Triangle(0)
		_, _ = m.VertexBits(0)
		_, _, _ = m.Material(0)
		_, _ = m.NativeVertexMap(0)
	}); a != 0 {
		t.Fatal(a)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 1000 {
				tr, e := m.Triangle(0)
				if e != nil || tr != ([3]uint32{5, 3, 4}) {
					t.Error(tr, e)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestExternalPhysicalMeshFrozenShieldProjection(t *testing.T) {
	input, vectors := os.Getenv("ZONEGO_EXTERNAL_SHIELD"), os.Getenv("ZONEGO_EXTERNAL_VECTORS")
	if input == "" || vectors == "" {
		t.Skip("explicit read-only shield/projection fixtures required")
	}
	c, e := LoadCGF(input, "394086bb273e05f29f547a74ed3c24b704190864a0e0ae227d9f4102fc24fb47")
	if e != nil {
		t.Fatal(e)
	}
	m, e := ImportCGFExternalPhysicalMesh(c, 15, 0)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(vectors)
	if e != nil {
		t.Fatal(e)
	}
	var expected struct {
		Physical struct {
			Mapped    string `json:"mapped_indices_u32_sha256"`
			XYZ       string `json:"triangle_xyz_words_sha256"`
			Materials string `json:"mapped_material_bytes_sha256"`
			Triangles []struct {
				Triangle int          `json:"triangle"`
				External int          `json:"external_triangle"`
				Indices  [3]uint16    `json:"external_indices_u16"`
				Mapped   [3]uint32    `json:"mapped_indices_u32"`
				Material byte         `json:"material_byte"`
				Vertices [3][3]uint32 `json:"vertices_words"`
			} `json:"triangles"`
		} `json:"physical"`
	}
	if e = json.Unmarshal(raw, &expected); e != nil {
		t.Fatal(e)
	}
	if len(expected.Physical.Triangles) != 74 || m.InputBytes() != 5630 || m.VertexView().Compacted {
		t.Fatal("counts/payload", m.InputBytes(), m.VertexView())
	}
	hi, hx, hm := sha256.New(), sha256.New(), sha256.New()
	var w [4]byte
	for _, r := range expected.Physical.Triangles {
		tr, _ := m.Triangle(r.Triangle)
		a, _ := m.ArchivedTriangle(r.Triangle)
		ext, _ := m.ExternalTriangle(r.Triangle)
		mat, ok, e := m.Material(r.Triangle)
		if e != nil || !ok || tr != r.Mapped || a != r.Indices || int(ext) != r.External || mat != r.Material {
			t.Fatal(r.Triangle, tr, a, ext, mat, e)
		}
		hm.Write([]byte{mat})
		for k, idx := range tr {
			binary.LittleEndian.PutUint32(w[:], idx)
			hi.Write(w[:])
			v, _ := m.VertexBits(int(idx))
			if v != r.Vertices[k] {
				t.Fatal(r.Triangle, v, r.Vertices[k])
			}
			for _, b := range v {
				binary.LittleEndian.PutUint32(w[:], b)
				hx.Write(w[:])
			}
		}
	}
	for label, pair := range map[string][2]string{"mapped": {hex.EncodeToString(hi.Sum(nil)), expected.Physical.Mapped}, "XYZ": {hex.EncodeToString(hx.Sum(nil)), expected.Physical.XYZ}, "materials": {hex.EncodeToString(hm.Sum(nil)), expected.Physical.Materials}} {
		if pair[0] != pair[1] {
			t.Fatal(label, pair)
		}
	}
	if _, e := BindCGFPhysics(c); e == nil {
		t.Fatal("V1 identity binder gate weakened")
	}
	t.Log("74 independently derived triangles, all vertices/materials/hashes match; compact buffer5630B")
}

func FuzzExternalPhysicalMesh(f *testing.F) {
	f.Add(xpmBasic())
	for _, b := range [][]byte{nil, {1}, {'C', 'r', 'y'}} {
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > MaxCGFBytes {
			return
		}
		c, e := parseCGFOwned(append([]byte(nil), b...))
		if e != nil {
			return
		}
		m, e := ImportCGFExternalPhysicalMesh(c, 15, 0)
		if e != nil {
			return
		}
		if m.Counts().Vertices == 0 {
			t.Fatal("empty accepted")
		}
		for _, row := range []int{0, int(m.Counts().Triangles) - 1} {
			tr, e := m.Triangle(row)
			if e != nil {
				t.Fatal(e)
			}
			for _, x := range tr {
				if _, e := m.VertexBits(int(x)); e != nil {
					t.Fatal(e)
				}
			}
			if _, _, e := m.Material(row); e != nil {
				t.Fatal(e)
			}
		}
	})
}
