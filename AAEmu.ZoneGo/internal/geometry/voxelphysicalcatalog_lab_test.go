package geometry

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"unsafe"
)

func voxelCatalogFixture(t testing.TB) (*VoxelPhysicalMeshLab, *VoxelPhysicalMeshLab) {
	t.Helper()
	source, row := voxelPhysicalTestCGF(t, voxelPhysicalTestEntries(t))
	a, e := CompileVoxelPhysicalMeshLab(source, row)
	if e != nil {
		t.Fatal(e)
	}
	entries := voxelPhysicalTestEntries(t)
	// Mutate only source visual provenance, leaving the selected physics equal.
	entries[0].data[16] = 'O'
	source, row = voxelPhysicalTestCGF(t, entries)
	b, e := CompileVoxelPhysicalMeshLab(source, row)
	if e != nil {
		t.Fatal(e)
	}
	return a, b
}

func TestVoxelPhysicalCatalogCompactRoundTripAndSharing(t *testing.T) {
	a, b := voxelCatalogFixture(t)
	if a.provenance.SourceCGFSHA256 == b.provenance.SourceCGFSHA256 || a.physical.inputSHA != b.physical.inputSHA {
		t.Fatal("fixture source/physical distinction")
	}
	c, e := CompileVoxelPhysicalCatalogLab([]*VoxelPhysicalMeshLab{a, b, a})
	if e != nil || c.ModelCount() != 3 || c.StreamCount() != 1 || c.InputBytes() != 32+3*488+40+a.OwnedBytes() || c.IndexBytes() != int(unsafe.Sizeof(PhysicalBlob{})) {
		t.Fatal(c, e)
	}
	for i, m := range []*VoxelPhysicalMeshLab{a, b, a} {
		view, e := c.Model(i)
		if e != nil {
			t.Fatal(e)
		}
		v, e := view.Provenance()
		if e != nil || v != m.provenance {
			t.Fatal("full provenance", i, e)
		}
		p, e := view.Physical()
		if e != nil || p != &c.blobs[0] || p == m.physical || !bytes.Equal(p.data, m.physical.data) || cap(p.data) != len(p.data) {
			t.Fatal("shared compact stream", i, e)
		}
		s, e := view.StorageSpan()
		if e != nil || s.Offset != 32+3*488+40 || s.Size != uint32(a.OwnedBytes()) {
			t.Fatal(s, e)
		}
		v.NameRaw[0] = 'X'
		if next, _ := view.Provenance(); next != m.provenance {
			t.Fatal("provenance alias")
		}
	}
	before := c.InputSHA256()
	var encoded bytes.Buffer
	if n, e := c.WriteTo(&encoded); e != nil || n != int64(c.InputBytes()) {
		t.Fatal(n, e)
	}
	c2, e := parseVoxelPhysicalCatalogOwned(append([]byte(nil), encoded.Bytes()...))
	if e != nil || c2.InputSHA256() != before {
		t.Fatal(e)
	}
	c3, e := CompileVoxelPhysicalCatalogLab([]*VoxelPhysicalMeshLab{a, b, a})
	if e != nil || !bytes.Equal(c.data, c3.data) {
		t.Fatal("determinism", e)
	}
	// The original source owners are not the runtime owner. Mutations below
	// violate their private ownership solely to prove the pack has no alias.
	a.physical.data[0] ^= 255
	b.provenance.NameRaw[0] ^= 255
	if c.InputSHA256() != before || sha256.Sum256(c.data) != c.inputSHA || c.blobs[0].data[0] != 1 {
		t.Fatal("source alias")
	}
	runtime.GC()
	var wg sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 100; n++ {
				m, e := c.Model(n % 3)
				if e != nil {
					t.Error(e)
					return
				}
				p, e := m.Physical()
				if e != nil || p != &c.blobs[0] {
					t.Error("shared pointer", e)
				}
				v, e := m.Provenance()
				if e != nil || v.NativeEligibility != PhysicalNativeEligibilityUnknown {
					t.Error("value", e)
				}
			}
		}()
	}
	wg.Wait()
	if n := testing.AllocsPerRun(100, func() { m, _ := c.Model(1); _, _ = m.Physical(); _, _ = m.Provenance(); _, _ = m.StorageSpan() }); n != 0 {
		t.Fatal("view allocations", n)
	}
}

func TestVoxelPhysicalCatalogValidationAndAtomicity(t *testing.T) {
	a, b := voxelCatalogFixture(t)
	c, e := CompileVoxelPhysicalCatalogLab([]*VoxelPhysicalMeshLab{a, b, a})
	if e != nil {
		t.Fatal(e)
	}
	tests := map[string]func([]byte){
		"magic": func(b []byte) { b[0] ^= 1 }, "version": func(b []byte) { catalogPut(b, 8, 2) },
		"rows_budget": func(b []byte) { catalogPut(b, 12, MaxVoxelPhysicalCatalogModels+1) },
		"directory":   func(b []byte) { catalogPut(b, 24, 33) }, "payload": func(b []byte) { catalogPut(b, 28, 0) },
		"stream_offset":              func(b []byte) { catalogPut(b, int(c.directory)+32, 0) },
		"stream_size":                func(b []byte) { catalogPut(b, int(c.directory)+36, 0xffffffff) },
		"stream_hash":                func(b []byte) { b[int(c.directory)] ^= 1 },
		"eligibility_truncation":     func(b []byte) { catalogPut(b, 32+476, 256+uint32(PhysicalNativeEligibilityUnknown)) },
		"source_header":              func(b []byte) { catalogPut(b, 32+48, 0x744) },
		"source_count":               func(b []byte) { catalogPut(b, 32+484, 0) },
		"node_row":                   func(b []byte) { catalogPut(b, 32+56, MaxCGFChunks) },
		"material0":                  func(b []byte) { catalogPut(b, 32+236, 1) },
		"source_slot":                func(b []byte) { catalogPut(b, 32+368, 12345) },
		"source_matrix":              func(b []byte) { catalogPut(b, 32+304, 0) },
		"source_name":                func(b []byte) { b[32+240] = 0 },
		"source_counts":              func(b []byte) { catalogPut(b, 32+388, 1) },
		"source_stream_size":         func(b []byte) { catalogPut(b, 32+436, 1) },
		"source_stream_sha":          func(b []byte) { b[32+440] ^= 1 },
		"source_header40":            func(b []byte) { catalogPut(b, 32+392+16, 1) },
		"source_suffix":              func(b []byte) { catalogPut(b, 32+472, 0xffffffff) },
		"ref_out_of_range":           func(b []byte) { catalogPut(b, 32+480, 1) },
		"source_chunk_alias":         func(b []byte) { catalogPut(b, 32+84, vword(b, 32+60)) },
		"conflicting_CGF_provenance": func(b []byte) { b[32+2*488+132] ^= 1 },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			raw := append([]byte(nil), c.data...)
			mutate(raw)
			if out, e := parseVoxelPhysicalCatalogOwned(raw); !errors.Is(e, ErrVoxelPhysicalCatalog) || out != nil {
				t.Fatal(out, e)
			}
		})
	}
	for i := 0; i < len(c.data); i++ {
		if out, e := parseVoxelPhysicalCatalogOwned(append([]byte(nil), c.data[:i]...)); e == nil || out != nil {
			t.Fatal("truncation", i)
		}
	}
	if out, e := parseVoxelPhysicalCatalogOwned(append(append([]byte(nil), c.data...), 0)); e == nil || out != nil {
		t.Fatal("EOF", e)
	}
	for _, sources := range [][]*VoxelPhysicalMeshLab{{nil}, {a, nil}, make([]*VoxelPhysicalMeshLab, MaxVoxelPhysicalCatalogModels+1)} {
		if out, e := CompileVoxelPhysicalCatalogLab(sources); !errors.Is(e, ErrVoxelPhysicalCatalog) || out != nil {
			t.Fatal("source rejection", out, e)
		}
	}
	bad := *a
	bad.provenance.SourceCGFChunkCount = 0
	if out, e := CompileVoxelPhysicalCatalogLab([]*VoxelPhysicalMeshLab{&bad}); e == nil || out != nil {
		t.Fatal("source provenance", e)
	}
	// A second distinct stream must be introduced in first-reference order.
	stream2 := *b
	blob2 := *b.physical
	blob2.data = append([]byte(nil), b.physical.data...)
	blob2.data[4] ^= 1
	blob2.inputSHA = sha256.Sum256(blob2.data)
	stream2.physical = &blob2
	stream2.provenance.SourceCGFSHA256[0] ^= 1
	stream2.provenance.PhysicalStreamSHA256 = blob2.inputSHA
	two, e := CompileVoxelPhysicalCatalogLab([]*VoxelPhysicalMeshLab{a, &stream2})
	if e != nil {
		t.Fatal(e)
	}
	raw := append([]byte(nil), two.data...)
	catalogPut(raw, 32+480, 1)
	if out, e := parseVoxelPhysicalCatalogOwned(raw); e == nil || out != nil {
		t.Fatal("first use", e)
	}
	raw = append([]byte(nil), two.data...)
	copy(raw[int(two.directory)+40:int(two.directory)+72], raw[int(two.directory):int(two.directory)+32])
	if out, e := parseVoxelPhysicalCatalogOwned(raw); e == nil || out != nil {
		t.Fatal("duplicate stream directory hash", e)
	}
	raw = append([]byte(nil), two.data...)
	// Unreferenced second stream with otherwise-valid first-use order.
	copy(raw[32+488:32+2*488], raw[32:32+488])
	if out, e := parseVoxelPhysicalCatalogOwned(raw); e == nil || out != nil {
		t.Fatal("unreferenced stream", e)
	}
}

func vword(b []byte, off int) uint32 { return catalogWord(b, off) }

type voxelCatalogWriter struct {
	mode  int
	calls int
}

func (w *voxelCatalogWriter) Write(b []byte) (int, error) {
	w.calls++
	n := len(b)
	for i := range b {
		b[i] ^= 255
	}
	switch w.mode {
	case 1:
		return n - 1, nil
	case 2:
		return n, io.ErrClosedPipe
	case 3:
		return n + 1, nil
	case 4:
		return -1, nil
	}
	return n, nil
}

func TestVoxelPhysicalCatalogVerifiedLoadWriterAndEmpty(t *testing.T) {
	a, _ := voxelCatalogFixture(t)
	c, e := CompileVoxelPhysicalCatalogLab([]*VoxelPhysicalMeshLab{a})
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "voxel.pack")
	if e = os.WriteFile(p, c.data, 0600); e != nil {
		t.Fatal(e)
	}
	loaded, e := LoadVoxelPhysicalCatalogLab(p, c.InputSHA256())
	if e != nil || loaded.InputSHA256() != c.InputSHA256() {
		t.Fatal(e)
	}
	if out, e := LoadVoxelPhysicalCatalogLab(p, "bad"); e == nil || out != nil {
		t.Fatal("SHA", e)
	}
	if e = os.WriteFile(p, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if sha256.Sum256(loaded.data) != loaded.inputSHA {
		t.Fatal("file owner alias")
	}
	before := c.inputSHA
	for mode := 0; mode <= 4; mode++ {
		w := &voxelCatalogWriter{mode: mode}
		n, e := c.WriteTo(w)
		if mode == 0 {
			if e != nil || n != int64(c.InputBytes()) {
				t.Fatal(n, e)
			}
		} else if e == nil {
			t.Fatal("writer failure", mode)
		}
		if sha256.Sum256(c.data) != before {
			t.Fatal("writer slice alias")
		}
	}
	empty, e := CompileVoxelPhysicalCatalogLab(nil)
	if e != nil || empty.ModelCount() != 0 || empty.StreamCount() != 0 || empty.InputBytes() != 32 || empty.IndexBytes() != 0 {
		t.Fatal("empty", empty, e)
	}
	var zero *VoxelPhysicalCatalogLab
	if zero.ModelCount() != 0 || zero.StreamCount() != 0 || zero.InputBytes() != 0 || zero.IndexBytes() != 0 || zero.InputSHA256() != "" {
		t.Fatal("nil getters")
	}
	if _, e := zero.Model(0); !errors.Is(e, ErrVoxelPhysicalCatalog) {
		t.Fatal(e)
	}
	if _, e := zero.WriteTo(io.Discard); !errors.Is(e, ErrVoxelPhysicalCatalog) {
		t.Fatal(e)
	}
	if _, e := c.WriteTo(nil); !errors.Is(e, ErrVoxelPhysicalCatalog) {
		t.Fatal(e)
	}
	for _, row := range []int{-1, 1} {
		if _, e := c.Model(row); !errors.Is(e, ErrVoxelPhysicalCatalog) {
			t.Fatal(e)
		}
	}
	v := VoxelPhysicalCatalogModelLab{}
	if _, e := v.Provenance(); !errors.Is(e, ErrVoxelPhysicalCatalog) {
		t.Fatal(e)
	}
	if _, e := v.Physical(); !errors.Is(e, ErrVoxelPhysicalCatalog) {
		t.Fatal(e)
	}
	if _, e := v.StorageSpan(); !errors.Is(e, ErrVoxelPhysicalCatalog) {
		t.Fatal(e)
	}
}

func FuzzVoxelPhysicalCatalogLab(f *testing.F) {
	a, b := voxelCatalogFixture(f)
	c, e := CompileVoxelPhysicalCatalogLab([]*VoxelPhysicalMeshLab{a, b, a})
	if e != nil {
		f.Fatal(e)
	}
	f.Add([]byte{0}, uint16(0), uint8(0))
	f.Add([]byte{0xff, 0xff, 0xff, 0xff}, uint16(476), uint8(1))
	f.Add([]byte{0x40, 0, 0x10, 0}, uint16(84), uint8(3))
	f.Fuzz(func(t *testing.T, patch []byte, at uint16, mode uint8) {
		if len(patch) > 64 {
			return
		}
		owned := append([]byte(nil), c.data...)
		// Structured mutations reach metadata and the physical decoder past
		// the stream checksum gate. Repairing checksum is only for this private
		// parser harness; the public asset loader still requires its pack SHA.
		lo, hi := 0, 32
		switch mode % 4 {
		case 1:
			lo, hi = 32, int(c.directory)
		case 2:
			lo, hi = int(c.directory), int(catalogWord(c.data, 28))
		case 3:
			lo, hi = int(catalogWord(c.data, 28)), len(c.data)
		}
		start := lo + int(at)%(hi-lo)
		copy(owned[start:hi], patch)
		if mode%4 == 3 {
			h := sha256.Sum256(owned[lo:hi])
			copy(owned[int(c.directory):int(c.directory)+32], h[:])
			for row := 0; row < c.ModelCount(); row++ {
				copy(owned[32+row*488+440:32+row*488+472], h[:])
			}
		}
		before := sha256.Sum256(owned)
		c, e := parseVoxelPhysicalCatalogOwned(owned)
		if sha256.Sum256(owned) != before {
			t.Fatal("input mutation")
		}
		if e != nil {
			if c != nil {
				t.Fatal("partial result")
			}
			return
		}
		if c.ModelCount() > 0 {
			m, e := c.Model(c.ModelCount() - 1)
			if e != nil {
				t.Fatal(e)
			}
			p, e := m.Physical()
			if e != nil || p == nil {
				t.Fatal(e)
			}
			v, e := m.Provenance()
			if e != nil || v.PhysicalStreamSHA256 != p.inputSHA || v.NativeEligibility != PhysicalNativeEligibilityUnknown {
				t.Fatal("accepted invariants", e)
			}
		}
	})
}
