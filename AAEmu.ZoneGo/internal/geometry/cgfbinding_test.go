package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

type cgfbTestEntry struct {
	id            int32
	kind, version uint32
	data          []byte
}

func cgfbTestPut(b []byte, off int, value uint32) { binary.LittleEndian.PutUint32(b[off:], value) }
func cgfbTestSHA(b []byte) string                 { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func cgfbTestEntries() []cgfbTestEntry {
	box := make([]byte, 204)
	cgfbTestPut(box, 0, 1)
	box[4] = 17
	physical := make([]byte, 40+len(box))
	cgfbTestPut(physical, 16, uint32(len(box)))
	copy(physical[40:], box)
	decoy := append([]byte(nil), physical...)
	decoy[44] = 99
	mat := make([]byte, 424)
	copy(mat[24:], "opaque material reference")
	mesh := make([]byte, 276)
	cgfbTestPut(mesh, 0x6c, 13)
	node := make([]byte, 220)
	copy(node[16:80], "arena_proxy")
	cgfbTestPut(node, 0x50, 14)
	cgfbTestPut(node, 0x54, 0xffffffff)
	cgfbTestPut(node, 0x5c, 4)
	for _, o := range []int{0x64, 0x78, 0x8c} {
		cgfbTestPut(node, o, 0x3f800000)
	}
	return []cgfbTestEntry{{7, 0xcccc0018, 0x800, decoy}, {15, 0xcccc000b, 0x823, node}, {4, 0xcccc0014, 0x800, mat}, {14, 0xcccc0000, 0x800, mesh}, {13, 0xcccc0018, 0x800, physical}, {77, 0xfedcba98, 1, make([]byte, 16)}}
}
func cgfbTestBuild(entries []cgfbTestEntry) []byte {
	start := 24 + 20*len(entries)
	size := start
	for _, e := range entries {
		size += len(e.data)
	}
	b := make([]byte, size)
	copy(b, "CryTek\x00\x00")
	cgfbTestPut(b, 8, 0xffff0000)
	cgfbTestPut(b, 12, 0x745)
	cgfbTestPut(b, 16, 20)
	cgfbTestPut(b, 20, uint32(len(entries)))
	for i, e := range entries {
		row := 24 + 20*i
		for j, v := range []uint32{e.kind, e.version, uint32(start), uint32(e.id), uint32(len(e.data))} {
			cgfbTestPut(b, row+4*j, v)
		}
		copy(b[start:], e.data)
		for j, v := range []uint32{e.kind, e.version, uint32(start), uint32(e.id)} {
			cgfbTestPut(b, start+4*j, v)
		}
		start += len(e.data)
	}
	return b
}
func cgfbTestLocate(b []byte, id int32) (row, off int) {
	for i := 0; i < int(binary.LittleEndian.Uint32(b[20:])); i++ {
		r := 24 + 20*i
		if int32(binary.LittleEndian.Uint32(b[r+12:])) == id {
			return r, int(binary.LittleEndian.Uint32(b[r+8:]))
		}
	}
	panic("synthetic fixture missing ID")
}
func cgfbTestBind(t *testing.T, raw []byte) (*CGF, *CGFBinding) {
	t.Helper()
	c, e := parseCGFOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	b, e := BindCGFPhysics(c)
	if e != nil {
		t.Fatal(e)
	}
	return c, b
}

func TestCGFBindingReferencesIgnoreDecoyAndSharePrivateBuffer(t *testing.T) {
	raw := cgfbTestBuild(cgfbTestEntries())
	c, b := cgfbTestBind(t, raw)
	n := b.Node()
	if n.NodeChunk.ID != 15 || n.MeshChunk.ID != 14 || n.MaterialChunk.ID != 4 || n.Name() != "arena_proxy" || b.Container() != c {
		t.Fatal("wrong archived references")
	}
	s, _ := b.Slot(0)
	p, present, e := b.Physical(0)
	_, target := cgfbTestLocate(raw, 13)
	_, decoy := cgfbTestLocate(raw, 7)
	if e != nil || !present || s.ArchivedChunkID != 13 || s.Stream != (PhysicalSpan{uint32(target + 40), 204}) || p.InputSHA256() != cgfbTestSHA(raw[target+40:target+244]) || p.InputSHA256() == cgfbTestSHA(raw[decoy+40:decoy+244]) {
		t.Fatal("selected decoy or wrong span")
	}
	if &p.data[0] != &c.data[target+40] || b.UniqueStreamBytes() != 204 {
		t.Fatal("expected private shared view")
	}
	for i := 1; i < 4; i++ {
		s, e := b.Slot(i)
		p, ok, pe := b.Physical(i)
		if e != nil || pe != nil || ok || p != nil || s.Present || s.RegistrationType != 0x1000+uint32(i) {
			t.Fatal("absent slot")
		}
	}
	for _, i := range []int{-1, 4} {
		if _, e := b.Slot(i); !errors.Is(e, ErrCGFBinding) {
			t.Fatal("slot bounds")
		}
		if _, _, e := b.Physical(i); !errors.Is(e, ErrCGFBinding) {
			t.Fatal("physical bounds")
		}
	}
	// Value accessors cannot mutate the retained input or another reader.
	n.NameRaw[0] ^= 255
	s.Header40Raw[0] ^= 255
	meta := p.Metadata64()
	meta[0] ^= 255
	if b.Node().Name() != "arena_proxy" || p.InputSHA256() != cgfbTestSHA(raw[target+40:target+244]) {
		t.Fatal("mutable value alias")
	}
}

func TestCGFBindingRepeatedSlotsAbsenceAndByteNames(t *testing.T) {
	raw := cgfbTestBuild(cgfbTestEntries())
	_, mesh := cgfbTestLocate(raw, 14)
	_, node := cgfbTestLocate(raw, 15)
	cgfbTestPut(raw, mesh+0x70, 13)
	cgfbTestPut(raw, mesh+0x74, 0xffffff85)
	copy(raw[node+16:node+80], make([]byte, 64))
	copy(raw[node+16:], []byte{0xff, 'x', 0})
	_, b := cgfbTestBind(t, raw)
	a, _, _ := b.Physical(0)
	z, _, _ := b.Physical(1)
	if a != z || b.UniqueStreamBytes() != 204 || b.Node().Name() != string([]byte{0xff, 'x'}) {
		t.Fatal("dedup or raw name")
	}
	s, _ := b.Slot(1)
	if s.RegistrationType != 0x1001 || s.Slot != 1 {
		t.Fatal("slot identity collapsed")
	}
	s, _ = b.Slot(2)
	if s.ArchivedChunkID != -123 || s.Present {
		t.Fatal("nonpositive reference semantics")
	}
}

func TestCGFBindingRejectsReferencesRangesAndProfileVariants(t *testing.T) {
	cases := []struct {
		name      string
		id        int32
		field     int
		value     uint32
		directory bool
	}{
		{"missing mesh", 15, 0x50, 999, false}, {"missing material", 15, 0x5c, 999, false}, {"missing physics", 14, 0x6c, 999, false},
		{"wrong physical type", 13, 0, 0xcccc0016, true}, {"physical version", 13, 4, 0x801, true}, {"high bit", 13, 4, 0x80000800, true},
		{"Node version", 15, 4, 0x824, true}, {"Mesh version", 14, 4, 0x744, true}, {"material type", 4, 0, 0xcccc000c, true},
		{"embedded ID mismatch", 13, 12, 12, false}, {"embedded offset mismatch", 14, 8, 0, false},
		{"negative size", 13, 16, 0xffffffff, false}, {"zero size", 13, 16, 0, false}, {"size past chunk", 13, 16, 205, false},
		{"stream marker", 13, 40, 2, false}, {"parent", 15, 0x54, 4, false}, {"translation", 15, 0x94, 0x3f800000, false},
		{"negative zero matrix", 15, 0x74, 0x80000000, false}, {"properties", 15, 0xd8, 1, false},
		{"nonpositive Mesh", 15, 0x50, 0, false}, {"nonpositive material", 15, 0x5c, 0, false}, {"no referenced physics", 14, 0x6c, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := cgfbTestBuild(cgfbTestEntries())
			row, off := cgfbTestLocate(raw, tc.id)
			cgfbTestPut(raw, off+tc.field, tc.value)
			if tc.directory {
				cgfbTestPut(raw, row+tc.field, tc.value)
			}
			c, e := parseCGFOwned(raw)
			if e != nil {
				t.Fatal("bad test container", e)
			}
			if _, e = BindCGFPhysics(c); !errors.Is(e, ErrCGFBinding) {
				t.Fatal("accepted malformed/profile reference", e)
			}
		})
	}
	for _, name := range []string{"$occlusion", "PhysicsProxy00", "$CoLLision", "a$physics_proxyZ", string(bytes.Repeat([]byte{'a'}, 64))} {
		raw := cgfbTestBuild(cgfbTestEntries())
		_, off := cgfbTestLocate(raw, 15)
		clear(raw[off+16 : off+80])
		copy(raw[off+16:off+80], name)
		c, e := parseCGFOwned(raw)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = BindCGFPhysics(c); !errors.Is(e, ErrCGFBindingProfile) {
			t.Fatal("special/unterminated name", name, e)
		}
	}
	entries := cgfbTestEntries()
	node := entries[1]
	node.id = 16
	entries = append(entries, node)
	c, e := parseCGFOwned(cgfbTestBuild(entries))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = BindCGFPhysics(c); !errors.Is(e, ErrCGFBindingProfile) {
		t.Fatal("multiNode")
	}
	raw := cgfbTestBuild(cgfbTestEntries())
	cgfbTestPut(raw, 8, 0xffff0001)
	c, e = parseCGFOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = BindCGFPhysics(c); !errors.Is(e, ErrCGFBindingProfile) {
		t.Fatal("unobserved file type")
	}
	if _, e := BindCGFPhysics(nil); !errors.Is(e, ErrCGFBinding) {
		t.Fatal("nil container")
	}
	if _, e := BindCGFPhysics(&CGF{}); !errors.Is(e, ErrCGFBinding) {
		t.Fatal("zero container")
	}
}

func TestCGFBindingVerifiedLoadLifetimeAndConcurrentSharing(t *testing.T) {
	raw := cgfbTestBuild(cgfbTestEntries())
	path := filepath.Join(t.TempDir(), "source.cgf")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	for _, hash := range []string{"", "bad", string(bytes.Repeat([]byte{'0'}, 64))} {
		if _, e := LoadCGFBinding(path, hash); !errors.Is(e, ErrCGFBinding) {
			t.Fatal("unverified input")
		}
	}
	b, e := LoadCGFBinding(path, cgfbTestSHA(raw))
	if e != nil {
		t.Fatal(e)
	}
	p, _, _ := b.Physical(0)
	want := p.InputSHA256()
	if e = os.WriteFile(path, make([]byte, len(raw)), 0600); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				got, ok, e := b.Physical(0)
				if e != nil || !ok || got.InputSHA256() != want {
					t.Error("shared input changed")
				}
				n := b.Node()
				n.NameRaw[0] ^= 255
			}
		}()
	}
	wg.Wait()
	if n := testing.AllocsPerRun(100, func() { b.Node(); b.Slot(0); b.Physical(0) }); n != 0 {
		t.Fatal("value access allocated", n)
	}
	b = nil
	runtime.GC()
	var dst [4]byte
	if n, e := p.ReadAt(dst[:], 0); n != 4 || e != nil || binary.LittleEndian.Uint32(dst[:]) != 1 || p.InputSHA256() != want {
		t.Fatal("borrowed lifetime")
	}
}

func FuzzCGFBinding(f *testing.F) {
	f.Add(cgfbTestBuild(cgfbTestEntries()))
	f.Add([]byte("CryTek"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 1024*1024 {
			return
		}
		c, e := parseCGFOwned(raw)
		if e != nil {
			return
		}
		b, e := BindCGFPhysics(c)
		if e != nil {
			return
		}
		if b.Container() != c || b.UniqueStreamBytes() > MaxCGFBytes {
			t.Fatal("ownership/budget")
		}
		for i := 0; i < 4; i++ {
			s, e := b.Slot(i)
			if e != nil {
				t.Fatal(e)
			}
			p, present, e := b.Physical(i)
			if e != nil || present != s.Present {
				t.Fatal("presence")
			}
			if present {
				if p == nil || uint64(s.Stream.Offset)+uint64(s.Stream.Size) > uint64(len(raw)) || p.InputSHA256() != cgfbTestSHA(raw[s.Stream.Offset:s.Stream.Offset+s.Stream.Size]) {
					t.Fatal("source range/hash")
				}
			}
		}
	})
}

func TestCGFBindingFrozenReferenceVectors(t *testing.T) {
	assets, vectors := os.Getenv("ZONEGO_CGF_BINDING_ASSETS"), os.Getenv("ZONEGO_CGF_BINDING_VECTORS")
	if assets == "" || vectors == "" {
		t.Skip("set CGF binding assets/vectors for retail reference integration")
	}
	var expected struct {
		Samples []struct {
			Path  string `json:"archive_path"`
			SHA   string `json:"cgf_sha256"`
			Nodes []struct {
				NodeID     int32 `json:"node_chunk_id"`
				MeshID     int32 `json:"mesh_chunk_id"`
				MaterialID int32 `json:"material_chunk_id"`
				Parent     int32 `json:"parent_chunk_id_raw"`
				Slots      []struct {
					Present bool   `json:"present"`
					ID      int32  `json:"chunk_id_raw"`
					SHA     string `json:"stream_sha256"`
					Bytes   uint32 `json:"stream_bytes"`
					Offset  uint32 `json:"stream_file_offset"`
				} `json:"physics_slots"`
			} `json:"nodes"`
		} `json:"samples"`
	}
	data, e := os.ReadFile(vectors)
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(data, &expected); e != nil {
		t.Fatal(e)
	}
	if len(expected.Samples) != 3 {
		t.Fatal("three retail vectors required")
	}
	for _, s := range expected.Samples {
		t.Run(filepath.Base(s.Path), func(t *testing.T) {
			if len(s.Nodes) != 1 || len(s.Nodes[0].Slots) != 4 {
				t.Fatal("single-node four-slot oracle")
			}
			b, e := LoadCGFBinding(filepath.Join(assets, filepath.FromSlash(s.Path)), s.SHA)
			if e != nil {
				t.Fatal(e)
			}
			n := b.Node()
			want := s.Nodes[0]
			if n.NodeChunk.ID != want.NodeID || n.MeshChunk.ID != want.MeshID || n.ArchivedMaterialID != want.MaterialID || n.ArchivedParentID != want.Parent {
				t.Fatal("archived reference mismatch")
			}
			for i, ws := range want.Slots {
				slot, e := b.Slot(i)
				if e != nil || slot.Present != ws.Present || slot.ArchivedChunkID != ws.ID {
					t.Fatal("slot reference")
				}
				p, present, e := b.Physical(i)
				if e != nil || present != ws.Present {
					t.Fatal("physical presence")
				}
				if present {
					if slot.Stream.Offset != ws.Offset || slot.Stream.Size != ws.Bytes || p.InputSHA256() != ws.SHA || &p.data[0] != &b.container.data[slot.Stream.Offset] {
						t.Fatal("stream provenance or copy")
					}
				}
			}
		})
	}
}
