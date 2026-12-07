package geometry

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"
)

func physicalCatalogSources(t testing.TB) []PhysicalCatalogSource {
	t.Helper()
	entries := cgfbTestEntries()
	// Preserve negative absence and two slots sharing one archived chunk.
	cgfbTestPut(entries[3].data, 0x70, 13)
	cgfbTestPut(entries[3].data, 0x74, 0xfffffffe)
	raw := cgfbTestBuild(entries)
	path := filepath.Join(t.TempDir(), "source.cgf")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	return []PhysicalCatalogSource{{"archive/a.cgf", path, cgfbTestSHA(raw)}, {"archive/b.cgf", path, cgfbTestSHA(raw)}}
}
func physicalCatalogFixture(t testing.TB) (*PhysicalCatalog, []PhysicalCatalogSource) {
	t.Helper()
	s := physicalCatalogSources(t)
	c, e := CompilePhysicalCatalog(s)
	if e != nil {
		t.Fatal(e)
	}
	return c, s
}

// The complete common profile is byte-for-byte equivalent. Source metadata
// values are not rewritten to pack-relative offsets and all four slots survive.
func comparePhysicalCatalogProfile(t *testing.T, a, b ArchivedPhysicalModel) {
	t.Helper()
	if a.Node() != b.Node() {
		t.Fatal("Node provenance differs")
	}
	for slot := 0; slot < 4; slot++ {
		x, xe := a.Slot(slot)
		y, ye := b.Slot(slot)
		if xe != nil || ye != nil || x != y {
			t.Fatalf("slot %d provenance differs", slot)
		}
		p, ok, e := a.Physical(slot)
		q, qok, qe := b.Physical(slot)
		if e != nil || qe != nil || ok != qok || (p == nil) != (q == nil) {
			t.Fatal("presence differs")
		}
		if !ok {
			continue
		}
		if p.Kind() != q.Kind() || p.Layout() != q.Layout() || p.InputSHA256() != q.InputSHA256() || p.InputBytes() != q.InputBytes() || p.Metadata64() != q.Metadata64() || p.mesh != q.mesh {
			t.Fatal("physical descriptor differs")
		}
		pb := make([]byte, p.InputBytes())
		qb := make([]byte, q.InputBytes())
		pn, pe := p.ReadAt(pb, 0)
		qn, qe := q.ReadAt(qb, 0)
		if pn != len(pb) || qn != len(qb) || pe != nil || qe != nil || !bytes.Equal(pb, qb) {
			t.Fatal("complete physical bytes differ")
		}
	}
}
func TestPhysicalCatalogCommonProfileDedupAndProvenance(t *testing.T) {
	c, s := physicalCatalogFixture(t)
	if c.ModelCount() != 2 || c.StreamCount() != 1 || c.IndexBytes() != int(reflect.TypeOf(PhysicalBlob{}).Size()) {
		t.Fatal("dedup/index accounting")
	}
	for row, src := range s {
		original, e := LoadCGFBinding(src.Path, src.SHA256)
		if e != nil {
			t.Fatal(e)
		}
		m, e := c.Model(row)
		if e != nil {
			t.Fatal(e)
		}
		comparePhysicalCatalogProfile(t, original, m)
		info, e := m.Source()
		if e != nil || info.Key != src.Key || info.SHA256 != original.container.inputSHA || int(info.Bytes) != original.container.InputBytes() || info.Header != original.container.Header() {
			t.Fatal("source provenance")
		}
		p, _, _ := m.Physical(0)
		repeat, _, _ := m.Physical(1)
		other, _ := c.Model(1 - row)
		q, _, _ := other.Physical(0)
		if p != repeat || p != q {
			t.Fatal("dedup descriptors not shared")
		}
		storage, ok, e := m.StorageSpan(0)
		slot, _ := m.Slot(0)
		if e != nil || !ok || storage.Size != slot.Stream.Size || &p.data[0] != &c.data[storage.Offset] || cap(p.data) != len(p.data) || &p.data[0] == &original.container.data[slot.Stream.Offset] {
			t.Fatal("wrong ownership/span")
		}
		absent, _ := m.Slot(2)
		if absent.ArchivedChunkID != -2 || absent.Present {
			t.Fatal("negative absence was lost")
		}
	}
	var out bytes.Buffer
	if n, e := c.WriteTo(&out); e != nil || int(n) != c.InputBytes() {
		t.Fatal("serialization")
	}
	path := filepath.Join(t.TempDir(), "catalog.pack")
	if e := os.WriteFile(path, out.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	loaded, e := LoadPhysicalCatalog(path, c.InputSHA256())
	if e != nil {
		t.Fatal(e)
	}
	if loaded.InputSHA256() != c.InputSHA256() {
		t.Fatal("pack SHA")
	}
	m, _ := loaded.Model(0)
	before := m.Node()
	before.NameRaw[0] ^= 255
	slot, _ := m.Slot(0)
	slot.Header40Raw[0] ^= 255
	if m.Node() == before {
		t.Fatal("Node value aliases input")
	}
	after, _ := m.Slot(0)
	if after == slot {
		t.Fatal("slot value aliases input")
	}
	// A PhysicalBlob alone keeps only the independent pack allocation alive.
	p, _, _ := m.Physical(0)
	loaded = nil
	c = nil
	m = PhysicalCatalogModel{}
	for _, src := range s {
		_ = os.Remove(src.Path)
	}
	runtime.GC()
	if p.InputSHA256() == "" || p.InputBytes() != 204 {
		t.Fatal("lifetime")
	}
}
func TestPhysicalCatalogCanonicalDeterminismAndDistinctStreams(t *testing.T) {
	s := physicalCatalogSources(t)
	a, e := CompilePhysicalCatalog(s)
	if e != nil {
		t.Fatal(e)
	}
	b, e := CompilePhysicalCatalog(s)
	if e != nil || !bytes.Equal(a.data, b.data) {
		t.Fatal("nondeterministic compile")
	}
	raw, e := os.ReadFile(s[1].Path)
	if e != nil {
		t.Fatal(e)
	}
	_, at := cgfbTestLocate(raw, 13)
	raw[at+44] ^= 1
	p := filepath.Join(t.TempDir(), "other.cgf")
	if e = os.WriteFile(p, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s[1].Path = p
	s[1].SHA256 = cgfbTestSHA(raw)
	c, e := CompilePhysicalCatalog(s)
	if e != nil || c.StreamCount() != 2 {
		t.Fatal("distinct bytes were deduplicated", e)
	}
}
func TestPhysicalCatalogPreservesSignedNodeIDsAndBindingFileTypeGate(t *testing.T) {
	for _, id := range []int32{0, -1, -2147483648} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			entries := cgfbTestEntries()
			entries[1].id = id
			raw := cgfbTestBuild(entries)
			path := filepath.Join(t.TempDir(), "signed-node.cgf")
			if e := os.WriteFile(path, raw, 0600); e != nil {
				t.Fatal(e)
			}
			baseline, e := LoadCGFBinding(path, cgfbTestSHA(raw))
			if e != nil {
				t.Fatal("baseline rejected signed Node ID", e)
			}
			c, e := CompilePhysicalCatalog([]PhysicalCatalogSource{{"signed-node", path, cgfbTestSHA(raw)}})
			if e != nil {
				t.Fatal(e)
			}
			packPath := filepath.Join(t.TempDir(), "signed-node.pack")
			if e = os.WriteFile(packPath, c.data, 0600); e != nil {
				t.Fatal(e)
			}
			loaded, e := LoadPhysicalCatalog(packPath, c.InputSHA256())
			if e != nil {
				t.Fatal(e)
			}
			m, e := loaded.Model(0)
			if e != nil || m.Node().NodeChunk.ID != id {
				t.Fatal("signed ID lost")
			}
			comparePhysicalCatalogProfile(t, baseline, m)
		})
	}
	raw := cgfbTestBuild(cgfbTestEntries())
	cgfbTestPut(raw, 8, 0xffff0001)
	c, e := parseCGFOwned(raw)
	if e != nil {
		t.Fatal("raw CGF reader must accept alternate file type", e)
	}
	if _, e = BindCGFPhysics(c); !errors.Is(e, ErrCGFBindingProfile) {
		t.Fatal("binding file type gate unexpectedly changed")
	}
	path := filepath.Join(t.TempDir(), "alternate-type.cgf")
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if c, e := CompilePhysicalCatalog([]PhysicalCatalogSource{{"alternate", path, cgfbTestSHA(raw)}}); e == nil || c != nil {
		t.Fatal("compiler widened binding profile")
	}
}
func TestPhysicalCatalogRejectsConflictingStreamsForRepeatedSourceSHA(t *testing.T) {
	s := physicalCatalogSources(t)
	raw, e := os.ReadFile(s[1].Path)
	if e != nil {
		t.Fatal(e)
	}
	_, at := cgfbTestLocate(raw, 13)
	raw[at+44] ^= 1
	path := filepath.Join(t.TempDir(), "other-stream.cgf")
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s[1].Path = path
	s[1].SHA256 = cgfbTestSHA(raw)
	c, e := CompilePhysicalCatalog(s)
	if e != nil || c.StreamCount() != 2 {
		t.Fatal("valid distinct-source setup", e)
	}
	b := append([]byte(nil), c.data...)
	first := physicalCatalogHeader
	second := first + physicalCatalogRow
	copy(b[second+8:second+40], b[first+8:first+40])
	if p, e := parsePhysicalCatalogOwned(b); e == nil || p != nil {
		t.Fatal("same source SHA claimed incompatible physical bytes")
	}
}
func TestPhysicalCatalogCorruptionAndEOF(t *testing.T) {
	c, _ := physicalCatalogFixture(t)
	base := physicalCatalogHeader
	slot := base + 260
	dir := int(c.directory)
	cases := map[string]func([]byte){
		"magic": func(b []byte) { b[0] ^= 1 }, "version": func(b []byte) { catalogPut(b, 8, 2) }, "reserved": func(b []byte) { catalogPut(b, 28, 1) },
		"count-budget": func(b []byte) { catalogPut(b, 12, MaxPhysicalCatalogModels+1) }, "directory-overflow": func(b []byte) { catalogPut(b, 20, 0xffffffff) },
		"total": func(b []byte) { catalogPut(b, 24, uint32(len(b)-1)) }, "stream-count": func(b []byte) { catalogPut(b, 16, 0) },
		"key-order": func(b []byte) { catalogPut(b, base, catalogWord(b, base)+1) }, "key-budget": func(b []byte) { catalogPut(b, base+4, 1025) },
		"duplicate-key": func(b []byte) {
			next := base + physicalCatalogRow
			copy(b[catalogWord(b, next):], b[catalogWord(b, base):catalogWord(b, base)+catalogWord(b, base+4)])
		},
		"invalid-utf8": func(b []byte) { b[catalogWord(b, base)] = 255 }, "source-size": func(b []byte) { catalogPut(b, base+40, 19) },
		"node-reference": func(b []byte) { catalogPut(b, base+64+136, 999) }, "matrix-bits": func(b []byte) { catalogPut(b, base+64+148, 0) },
		"slot-number": func(b []byte) { catalogPut(b, slot, 1) }, "registration": func(b []byte) { catalogPut(b, slot+4, 0) },
		"presence-bits": func(b []byte) { catalogPut(b, slot+12, 2) }, "absent-has-index": func(b []byte) { catalogPut(b, slot+2*92+88, 0) },
		"stream-index": func(b []byte) { catalogPut(b, slot+88, 1) }, "original-offset": func(b []byte) { catalogPut(b, slot+40, 0) },
		"stream-size": func(b []byte) { catalogPut(b, dir+36, 0xffffffff) }, "stream-offset": func(b []byte) { catalogPut(b, dir+32, catalogWord(b, dir+32)+1) },
		"stream-sha": func(b []byte) { b[dir] ^= 1 }, "stream-data": func(b []byte) { b[catalogWord(b, dir+32)+4] ^= 1 },
		"header40-size": func(b []byte) { catalogPut(b, slot+48+16, 1) }, "repeated-chunk-inconsistent": func(b []byte) { b[slot+92+48+20] ^= 1 },
		"selected-conflicting-id":     func(b []byte) { catalogPut(b, base+64+12, catalogWord(b, base+64+24+12)) },
		"selected-conflicting-row":    func(b []byte) { catalogPut(b, base+64, catalogWord(b, base+64+24)) },
		"selected-conflicting-offset": func(b []byte) { catalogPut(b, base+64+16, catalogWord(b, base+64+24+16)) },
		"source-directory-row-range":  func(b []byte) { catalogPut(b, base+64, 9999) },
		"physical-conflicting-row": func(b []byte) {
			at := slot + 92
			catalogPut(b, at+8, 7)
			catalogPut(b, at+16+12, 7)
			catalogPut(b, at+48+12, 7)
		},
		"source-filetype-binding-gate":   func(b []byte) { catalogPut(b, base+52, 0xffff0001) },
		"same-source-conflicting-name":   func(b []byte) { b[base+physicalCatalogRow+64+72] ^= 32 },
		"same-source-conflicting-size":   func(b []byte) { at := base + physicalCatalogRow + 40; catalogPut(b, at, catalogWord(b, at)+1) },
		"same-source-conflicting-header": func(b []byte) { catalogPut(b, base+physicalCatalogRow+56, 0x744) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			b := append([]byte(nil), c.data...)
			mutate(b)
			if p, e := parsePhysicalCatalogOwned(b); e == nil || p != nil {
				t.Fatal("accepted corrupt pack")
			}
		})
	}
	for _, n := range []int{0, 7, 31, 32, len(c.data) - 1} {
		if p, e := parsePhysicalCatalogOwned(append([]byte(nil), c.data[:n]...)); e == nil || p != nil {
			t.Fatalf("accepted prefix %d", n)
		}
	}
	b := append(append([]byte(nil), c.data...), 0)
	catalogPut(b, 24, uint32(len(b)))
	if _, e := parsePhysicalCatalogOwned(b); e == nil {
		t.Fatal("accepted tail")
	}
}
func TestPhysicalCatalogInputFailuresAndNoPublication(t *testing.T) {
	s := physicalCatalogSources(t)
	for _, bad := range [][]PhysicalCatalogSource{nil, {}, {{"", s[0].Path, s[0].SHA256}}, {s[0], s[0]}, {{"a", s[0].Path, "00"}}, {{"a", s[0].Path, string(bytes.Repeat([]byte{'0'}, 64))}}, {{"a", "missing", s[0].SHA256}}, {{string(bytes.Repeat([]byte{'a'}, 1025)), s[0].Path, s[0].SHA256}}} {
		if c, e := CompilePhysicalCatalog(bad); e == nil || c != nil {
			t.Fatal("accepted bad sources")
		}
	}
	if c, e := CompilePhysicalCatalog(make([]PhysicalCatalogSource, MaxPhysicalCatalogModels+1)); e == nil || c != nil {
		t.Fatal("model budget")
	}
	c, _ := physicalCatalogFixture(t)
	path := filepath.Join(t.TempDir(), "catalog")
	if e := os.WriteFile(path, c.data, 0600); e != nil {
		t.Fatal(e)
	}
	if p, e := LoadPhysicalCatalog(path, string(bytes.Repeat([]byte{'0'}, 64))); e == nil || p != nil {
		t.Fatal("wrong SHA accepted")
	}
}

type catalogMutatingWriter struct{}

func (catalogMutatingWriter) Write(b []byte) (int, error) { n := len(b); clear(b); return n, nil }

type catalogShortWriter struct{}

func (catalogShortWriter) Write(b []byte) (int, error) { return len(b) - 1, nil }
func TestPhysicalCatalogBoundsCopiesConcurrentAndAllocations(t *testing.T) {
	c, _ := physicalCatalogFixture(t)
	m, _ := c.Model(0)
	before := c.InputSHA256()
	if _, e := c.WriteTo(catalogMutatingWriter{}); e != nil || sha256.Sum256(c.data) != c.inputSHA || before != c.InputSHA256() {
		t.Fatal("writer mutated private storage")
	}
	if _, e := c.WriteTo(catalogShortWriter{}); !errors.Is(e, io.ErrShortWrite) {
		t.Fatal("short write")
	}
	for _, row := range []int{-1, c.ModelCount()} {
		if _, e := c.Model(row); !errors.Is(e, ErrPhysicalCatalog) {
			t.Fatal("row bounds")
		}
	}
	for _, view := range []PhysicalCatalogModel{m, {}} {
		for _, slot := range []int{-1, 4} {
			if _, e := view.Slot(slot); e == nil {
				t.Fatal("slot bounds")
			}
			if _, _, e := view.Physical(slot); e == nil {
				t.Fatal("blob bounds")
			}
			if _, _, e := view.StorageSpan(slot); e == nil {
				t.Fatal("storage bounds")
			}
		}
	}
	var nilCatalog *PhysicalCatalog
	if nilCatalog.ModelCount() != 0 || nilCatalog.StreamCount() != 0 || nilCatalog.InputBytes() != 0 || nilCatalog.IndexBytes() != 0 || nilCatalog.InputSHA256() != "" {
		t.Fatal("nil accounting")
	}
	if _, e := nilCatalog.Model(0); e == nil {
		t.Fatal("nil model")
	}
	if _, e := (PhysicalCatalogModel{}).Source(); e == nil {
		t.Fatal("nil source")
	}
	if (PhysicalCatalogModel{}).Node() != (CGFNodeBinding{}) {
		t.Fatal("nil Node")
	}
	var scratch [204]byte
	if n := testing.AllocsPerRun(1000, func() {
		_ = m.Node()
		_, _ = m.Slot(0)
		p, _, _ := m.Physical(0)
		_, _ = p.ReadAt(scratch[:], 0)
		_, _, _ = m.StorageSpan(0)
	}); n != 0 {
		t.Fatalf("consumer allocations %g", n)
	}
	var wg sync.WaitGroup
	fail := make(chan bool, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var dst [204]byte
			for j := 0; j < 100; j++ {
				p, ok, e := m.Physical(0)
				if e != nil || !ok {
					fail <- true
					return
				}
				if n, e := p.ReadAt(dst[:], 0); n != 204 || e != nil || sha256.Sum256(dst[:]) != p.inputSHA {
					fail <- true
					return
				}
			}
		}()
	}
	wg.Wait()
	close(fail)
	for range fail {
		t.Fatal("concurrent read changed")
	}
}
func FuzzPhysicalCatalog(f *testing.F) {
	// A valid owned synthetic stream is generated without files or mutable APIs.
	raw := cgfbTestBuild(cgfbTestEntries())
	c, e := parseCGFOwned(raw)
	if e != nil {
		f.Fatal(e)
	}
	bound, e := BindCGFPhysics(c)
	if e != nil {
		f.Fatal(e)
	}
	b := make([]byte, physicalCatalogHeader+physicalCatalogRow)
	copy(b, physicalCatalogMagic[:])
	catalogPut(b, 8, 1)
	catalogPut(b, 12, 1)
	catalogPut(b, 16, 1)
	r := b[physicalCatalogHeader:]
	catalogPut(r, 0, uint32(len(b)))
	catalogPut(r, 4, 1)
	copy(r[8:40], c.inputSHA[:])
	catalogPut(r, 40, uint32(len(raw)))
	copy(r[44:64], raw[:20])
	catalogPutNode(r[64:], bound.Node())
	b = append(b, 'x')
	p, _, _ := bound.Physical(0)
	off := uint32(len(b))
	b = append(b, p.data...)
	for slot := 0; slot < 4; slot++ {
		s, _ := bound.Slot(slot)
		index := uint32(0xffffffff)
		if s.Present {
			index = 0
		}
		catalogPutSlot(b[physicalCatalogHeader+260+slot*92:], s, index)
	}
	catalogPut(b, 20, uint32(len(b)))
	d := make([]byte, 40)
	copy(d, p.inputSHA[:])
	catalogPut(d, 32, off)
	catalogPut(d, 36, uint32(len(p.data)))
	b = append(b, d...)
	catalogPut(b, 24, uint32(len(b)))
	f.Add(b)
	f.Add([]byte("AA10PHY"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1024*1024 {
			return
		}
		c, e := parsePhysicalCatalogOwned(b)
		if e != nil {
			if c != nil {
				t.Fatal("published invalid catalog")
			}
			return
		}
		for i := 0; i < c.ModelCount(); i++ {
			m, e := c.Model(i)
			if e != nil {
				t.Fatal(e)
			}
			_ = m.Node()
			for s := 0; s < 4; s++ {
				p, ok, e := m.Physical(s)
				if e != nil {
					t.Fatal(e)
				}
				if ok {
					if p.InputBytes() <= 0 {
						t.Fatal("empty blob")
					}
					var out [16]byte
					_, _ = p.ReadAt(out[:], 0)
				}
			}
		}
	})
}
func BenchmarkPhysicalCatalogConsumer(b *testing.B) {
	// setup is outside measurement; the common physical consumer does no loading.
	c, _ := physicalCatalogFixture(b)
	m, _ := c.Model(0)
	var dst [204]byte
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.Node()
		_, _ = m.Slot(0)
		p, _, _ := m.Physical(0)
		_, _ = p.ReadAt(dst[:], 0)
	}
	runtime.KeepAlive(c)
}
