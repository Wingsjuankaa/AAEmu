package geometry

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func profiledCatalogSources(t testing.TB) []PhysicalCatalogSource {
	t.Helper()
	physical := physicalCatalogSources(t)[:1]
	physical[0].Key = "archive/physical.cgf"
	raw := cgfbTestBuild(noGeometryTestEntries())
	path := filepath.Join(t.TempDir(), "absence.cgf")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	return append(physical, PhysicalCatalogSource{"archive/ordinary.cgf", path, cgfbTestSHA(raw)})
}
func profiledCatalogFixture(t testing.TB) (*ProfiledPhysicalCatalog, []PhysicalCatalogSource) {
	t.Helper()
	s := profiledCatalogSources(t)
	c, e := CompileProfiledPhysicalCatalog(s)
	if e != nil {
		t.Fatal(e)
	}
	return c, s
}
func TestProfiledPhysicalCatalogV1BytesOwnershipAndRoundTrip(t *testing.T) {
	c, s := profiledCatalogFixture(t)
	v1, e := CompilePhysicalCatalog(s[:1])
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(c.physical.data, v1.data) || c.EmbeddedV1SHA256() != v1.InputSHA256() || c.GeometryModelCount() != 1 || c.NoGeometryModelCount() != 1 || c.ModelCount() != 2 || c.StreamCount() != 1 {
		t.Fatal("V1 bytes/profile changed")
	}
	if _, e = CompilePhysicalCatalog(s); e == nil {
		t.Fatal("V1 absence rejection changed")
	}
	physical, _ := c.Model(0)
	original, _ := v1.Model(0)
	comparePhysicalCatalogProfile(t, physical, original)
	blob, _, _ := physical.Physical(0)
	span, ok, e := physical.StorageSpan(0)
	if e != nil || !ok || &blob.data[0] != &c.data[span.Offset] || cap(blob.data) != len(blob.data) {
		t.Fatal("stream ownership")
	}
	absent, _ := c.Model(1)
	raw, e := LoadCGFProfiledBinding(s[1].Path, s[1].SHA256, s[1].Key)
	if e != nil {
		t.Fatal(e)
	}
	comparePhysicalCatalogProfile(t, raw, absent)
	a, _ := absent.Source()
	if a.Key != s[1].Key || int(a.Bytes) != raw.Container().InputBytes() || a.SHA256 != raw.Container().inputSHA || a.Header != raw.Container().Header() {
		t.Fatal("absence provenance")
	}
	if absent.EvidenceBytes() >= int(a.Bytes) {
		t.Fatal("visual CGF retained")
	}
	proof := absent.absence()
	if cap(proof.data) != len(proof.data) || &proof.data[0] != &c.data[catalogWord(c.data, int(c.rows)+8)] {
		t.Fatal("proof ownership")
	}
	for i := 0; i < absent.EvidencePayloadCount(); i++ {
		p, e := absent.EvidencePayload(i)
		if e != nil {
			t.Fatal(e)
		}
		if sha256.Sum256(c.data[p.Storage.Offset:p.Storage.Offset+p.Storage.Size]) != p.SHA256 {
			t.Fatal("retained chunk hash")
		}
		ch, e := cgfBindingFind(raw.Container(), p.SourceChunk.ID)
		if e != nil || ch != p.SourceChunk {
			t.Fatal("source chunk differs")
		}
		bytes, _ := raw.Container().noGeometryBytes(ch)
		if sha256.Sum256(bytes) != p.SHA256 {
			t.Fatal("raw original bytes differ")
		}
	}
	var out bytes.Buffer
	if n, e := c.WriteTo(&out); e != nil || int(n) != c.InputBytes() {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "catalog.v2")
	if e = os.WriteFile(path, out.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	loaded, e := LoadProfiledPhysicalCatalog(path, c.InputSHA256())
	if e != nil || loaded.InputSHA256() != c.InputSHA256() {
		t.Fatal(e)
	}
	if _, e = LoadPhysicalCatalog(path, c.InputSHA256()); e == nil {
		t.Fatal("V1 accepted V2 silently")
	}
	v1path := filepath.Join(t.TempDir(), "catalog.v1")
	if e = os.WriteFile(v1path, v1.data, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = LoadProfiledPhysicalCatalog(v1path, v1.InputSHA256()); e == nil {
		t.Fatal("explicit V2 accepted V1 format")
	}
	if _, e = LoadProfiledPhysicalCatalog(path, string(bytes.Repeat([]byte{'0'}, 64))); e == nil {
		t.Fatal("bad SHA accepted")
	}
	originalNode := absent.Node()
	changed := originalNode
	changed.NameRaw[0] ^= 255
	if absent.Node() != originalNode || absent.Node() == changed {
		t.Fatal("Node alias")
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				m, _ := loaded.Model(1)
				if m.Node() != originalNode {
					t.Error("concurrent read changed")
				}
				p, ok, e := m.Physical(j % 4)
				if e != nil || ok || p != nil {
					t.Error("absence changed")
				}
			}
		}()
	}
	wg.Wait()
}
func TestProfiledPhysicalCatalogCorruptEvidenceAndProvenance(t *testing.T) {
	c, _ := profiledCatalogFixture(t)
	at := int(c.rows)
	proofAt := int(catalogWord(c.data, at+8))
	proof := c.absent[0]
	// Change a retained source payload and refresh its per-chunk digest. This
	// reaches the generic predicate instead of merely testing checksum failure.
	mutateChunk := func(b []byte, id int32, off int, v uint32) {
		for i := uint32(0); i < proof.payloads; i++ {
			r := proofAt + 80 + int(proof.dirBytes+i*noGeometryProofRow)
			table := catalogWord(b, r)
			if int32(proof.word(table, 12)) == id {
				pos := proofAt + int(catalogWord(b, r+4))
				n := int(catalogWord(b, r+8))
				catalogPut(b, pos+off, v)
				h := sha256.Sum256(b[pos : pos+n])
				copy(b[r+12:r+44], h[:])
				return
			}
		}
		panic("test payload missing")
	}
	tests := []struct {
		name   string
		mutate func([]byte)
	}{
		{"unknown version", func(b []byte) { catalogPut(b, 8, 3) }},
		{"unknown profile", func(b []byte) { catalogPut(b, 40, 99) }},
		{"unknown row tag", func(b []byte) { catalogPut(b, at+48, 1) }},
		{"reserved", func(b []byte) { catalogPut(b, at+52, 1) }},
		{"count overflow", func(b []byte) { catalogPut(b, 28, 0xffffffff) }},
		{"key span", func(b []byte) { catalogPut(b, at, 0) }},
		{"proof span", func(b []byte) { catalogPut(b, at+12, 0xffffffff) }},
		{"source SHA disagreement", func(b []byte) { b[at+16] ^= 1 }},
		{"cross-profile source SHA", func(b []byte) {
			m, _ := c.Model(0)
			s, _ := m.Source()
			copy(b[at+16:at+48], s.SHA256[:])
			copy(b[proofAt+16:proofAt+48], s.SHA256[:])
		}},
		{"proof version", func(b []byte) { catalogPut(b, proofAt+8, 2) }},
		{"proof source table width", func(b []byte) { catalogPut(b, proofAt+60, 0x744) }},
		{"proof source type", func(b []byte) { catalogPut(b, proofAt+56, 0xffff0001) }},
		{"directory count overflow", func(b []byte) { catalogPut(b, proofAt+80, 10001) }},
		{"retained count", func(b []byte) { catalogPut(b, proofAt+72, proof.payloads-1) }},
		{"retained row", func(b []byte) { catalogPut(b, proofAt+80+int(proof.dirBytes), 0xffffffff) }},
		{"raw digest", func(b []byte) { b[proofAt+80+int(proof.dirBytes)+12] ^= 1 }},
		{"original ID versus embedded header", func(b []byte) { catalogPut(b, proofAt+84+12, 100) }},
		{"original range", func(b []byte) { catalogPut(b, proofAt+84+8, 0xffffffff) }},
		{"unreferenced physical type in full directory", func(b []byte) { catalogPut(b, proofAt+84+6*20, 0xcccc0018) }},
		{"negative slot with valid digest", func(b []byte) { mutateChunk(b, 14, 0x6c, 0xffffffff) }},
		{"Node properties with valid digest", func(b []byte) { mutateChunk(b, 15, 0xd8, 1) }},
		{"Node children with valid digest", func(b []byte) { mutateChunk(b, 15, 0x58, 1) }},
		{"Export override with valid digest", func(b []byte) { mutateChunk(b, 31, 16, 1) }},
		{"selector with valid digest", func(b []byte) { mutateChunk(b, 5, 0x98, 0x1000) }},
		{"default retained MatID", func(b []byte) { mutateChunk(b, 30, 48, 1) }},
		{"material cycle with valid digest", func(b []byte) { mutateChunk(b, 4, 0xa0, 4) }},
		{"same source offset incompatible payloads", func(b []byte) {
			root, _ := noGeometryFind(proof, 4)
			child, _ := noGeometryFind(proof, 5)
			catalogPut(b, proofAt+84+int(root.TableRow)*20+8, child.Offset)
			mutateChunk(b, 4, 8, child.Offset)
		}},
		{"partial source overlap incompatible payloads", func(b []byte) {
			root, _ := noGeometryFind(proof, 4)
			child, _ := noGeometryFind(proof, 5)
			catalogPut(b, proofAt+84+int(root.TableRow)*20+8, child.Offset-4)
			mutateChunk(b, 4, 8, child.Offset-4)
		}},
		{"payload disagrees with original header", func(b []byte) {
			root, _ := noGeometryFind(proof, 4)
			catalogPut(b, proofAt+84+int(root.TableRow)*20+8, 0)
			mutateChunk(b, 4, 8, 0)
		}},
		{"payload disagrees with original directory", func(b []byte) {
			root, _ := noGeometryFind(proof, 4)
			off := proof.header.TableOffset + 4
			catalogPut(b, proofAt+84+int(root.TableRow)*20+8, off)
			mutateChunk(b, 4, 8, off)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := append([]byte(nil), c.data...)
			tc.mutate(b)
			if _, e := parseProfiledPhysicalCatalogOwned(b); e == nil {
				t.Fatal("corruption accepted")
			}
		})
	}
	for _, n := range []int{0, 7, 47, int(c.rows) - 1, proofAt, proofAt + 80, len(c.data) - 1} {
		if _, e := parseProfiledPhysicalCatalogOwned(append([]byte(nil), c.data[:n]...)); e == nil {
			t.Fatal("truncation", n)
		}
	}
	if _, e := parseProfiledPhysicalCatalogOwned(append(append([]byte(nil), c.data...), 0)); e == nil {
		t.Fatal("tail")
	}
}
func FuzzProfiledPhysicalCatalog(f *testing.F) {
	c, _ := profiledCatalogFixture(f)
	f.Add(c.data)
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1024*1024 {
			return
		}
		c, e := parseProfiledPhysicalCatalogOwned(b)
		if e != nil {
			return
		}
		if c.NoGeometryModelCount() == 0 || c.GeometryModelCount()+c.NoGeometryModelCount() != c.ModelCount() || (c.GeometryModelCount() == 0) != (c.StreamCount() == 0) {
			t.Fatal("profile counts")
		}
		for i := 0; i < c.ModelCount(); i++ {
			m, e := c.Model(i)
			if e != nil {
				t.Fatal(e)
			}
			if m.Profile() == PhysicalModelNoGeometryInitialSimple {
				for j := 0; j < 4; j++ {
					p, ok, e := m.Physical(j)
					if e != nil || ok || p != nil {
						t.Fatal("fabricated absence blob")
					}
				}
			}
		}
	})
}

func TestProfiledPhysicalCatalogAbsenceOnlyHasNoV1OrBlob(t *testing.T) {
	s := profiledCatalogSources(t)[1:]
	c, e := CompileProfiledPhysicalCatalog(s)
	if e != nil {
		t.Fatal(e)
	}
	if c.physical != nil || c.GeometryModelCount() != 0 || c.StreamCount() != 0 || c.EmbeddedV1SHA256() != "" || catalogWord(c.data, 20) != 0 || catalogWord(c.data, 24) != 0 || catalogWord(c.data, 32) != 48 || c.ModelCount() != 1 {
		t.Fatal("absence-only fabricated V1/stream")
	}
	m, _ := c.Model(0)
	for i := 0; i < 4; i++ {
		p, ok, e := m.Physical(i)
		if e != nil || ok || p != nil {
			t.Fatal("absence-only fake blob")
		}
	}
	if _, e = CompilePhysicalCatalog(s); e == nil {
		t.Fatal("V1 relaxed")
	}
	loaded, e := parseProfiledPhysicalCatalogOwned(append([]byte(nil), c.data...))
	if e != nil || loaded.ModelCount() != 1 {
		t.Fatal(e)
	}
	bad := append([]byte(nil), c.data...)
	catalogPut(bad, 20, 1)
	catalogPut(bad, 32, 49)
	if _, e = parseProfiledPhysicalCatalogOwned(bad); e == nil {
		t.Fatal("noncanonical physical0/baseBytes1")
	}
}
