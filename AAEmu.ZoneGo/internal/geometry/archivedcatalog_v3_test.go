package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func archivedV3Fixture(t testing.TB) (*ArchivedPhysicalCatalogV3, []PhysicalCatalogSource) {
	t.Helper()
	base, _ := profiledCatalogFixture(t)
	raw := cmpFixture(true, 0x745)
	path := filepath.Join(t.TempDir(), "compiled.cgf")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	sources := []PhysicalCatalogSource{{"archive/compiled.cgf", path, cgfbTestSHA(raw)}, {"archive/alias.cgf", path, cgfbTestSHA(raw)}}
	c, e := CompileArchivedPhysicalCatalogV3(base, sources)
	if e != nil {
		t.Fatal(e)
	}
	return c, sources
}
func TestArchivedPhysicalCatalogV3OwnershipProfilesAndAliases(t *testing.T) {
	c, sources := archivedV3Fixture(t)
	if c.ModelCount() != 4 || c.EmbeddedV2SHA256() != c.base.InputSHA256() || !bytes.Equal(c.base.data, c.data[64:64+len(c.base.data)]) || cap(c.base.data) != len(c.base.data) {
		t.Fatal("base profile/ownership")
	}
	first, _ := c.Model(2)
	alias, _ := c.Model(3)
	a, b := first.extra(), alias.extra()
	if a.proof != b.proof || a.payload != b.payload {
		t.Fatal("aliases duplicated metadata/payload")
	}
	at := int(c.rows)
	off := catalogWord(c.data, at+8)
	if &a.proof.data[0] != &c.data[off] || cap(a.proof.data) != len(a.proof.data) {
		t.Fatal("metadata proof is not clipped shared view")
	}
	off = catalogWord(c.data, at+16)
	if &a.payload.data[0] != &c.data[off] || cap(a.payload.data) != len(a.payload.data) {
		t.Fatal("payload not clipped shared view")
	}
	original, e := LoadCGF(sources[0].Path, sources[0].SHA256)
	if e != nil {
		t.Fatal(e)
	}
	inspected, e := InspectCGFCompiledSimpleNode(original)
	if e != nil {
		t.Fatal(e)
	}
	ev, ok, e := first.NodeEvidence()
	if e != nil || !ok || ev != inspected || first.Node() != archivedCatalogV3Node(ev) {
		t.Fatal("raw Node changed")
	}
	if first.DataKind() != ArchivedPhysicalEmbedded || first.SourceStage() != ArchivedPhysicalBlobStage || first.SourceProfile() != ArchivedPhysicalCompiledSingle || first.NativeEligibility() != PhysicalNativeEligibilityUnknown {
		t.Fatal("archived tags")
	}
	blob, present, e := first.Physical(0)
	if e != nil || !present {
		t.Fatal(e)
	}
	same, _, _ := alias.Physical(0)
	if blob != same {
		t.Fatal("alias geometry object differs")
	}
	x, p, e := first.External(0)
	if e != nil || p || x != nil {
		t.Fatal("embedded advertised external")
	}
	for i, s := range sources {
		m, _ := c.Model(i + 2)
		got, e := m.Source()
		if e != nil || got.Key != s.Key || got.SHA256 != original.inputSHA || got.Bytes != uint32(original.InputBytes()) {
			t.Fatal("source metadata")
		}
	}
	baseModel, _ := c.Model(1)
	if baseModel.DataKind() != ArchivedPhysicalConditionalAbsence || baseModel.SourceStage() != ArchivedPhysicalConditionalAbsenceStage || baseModel.SourceProfile() != ArchivedPhysicalInitialSimpleV2 {
		t.Fatal("base absence tags")
	}
	if _, ok, e := baseModel.NodeEvidence(); e != nil || ok {
		t.Fatal("invented base compiled evidence")
	}
	var output bytes.Buffer
	if n, e := c.WriteTo(&output); e != nil || int(n) != len(c.data) || !bytes.Equal(output.Bytes(), c.data) {
		t.Fatal("round trip")
	}
	path := filepath.Join(t.TempDir(), "models.v3")
	if e := os.WriteFile(path, output.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	loaded, e := LoadArchivedPhysicalCatalogV3(path, c.InputSHA256())
	if e != nil || loaded.InputSHA256() != c.InputSHA256() {
		t.Fatal(e)
	}
	if _, e = LoadProfiledPhysicalCatalog(path, c.InputSHA256()); e == nil {
		t.Fatal("V2 accepted V3")
	}
	if _, e = LoadPhysicalCatalog(path, c.InputSHA256()); e == nil {
		t.Fatal("V1 accepted V3")
	}
	if e = os.WriteFile(path, make([]byte, len(c.data)), 0600); e != nil {
		t.Fatal(e)
	}
	if loaded.ModelCount() != 4 || loaded.InputSHA256() != c.InputSHA256() {
		t.Fatal("loader retained mutable file")
	}
}
func TestArchivedPhysicalCatalogV3CrossBaseAliasAndAbsence(t *testing.T) {
	base, s := profiledCatalogFixture(t)
	// The old V2 test fixture intentionally treats visual DataStream bodies as
	// opaque. Give this shared-source fixture a bounded count/stride prefix,
	// which the compact V3 ledger independently validates.
	rawAbsence, e := os.ReadFile(s[1].Path)
	if e != nil {
		t.Fatal(e)
	}
	_, visualOff := cgfbTestLocate(rawAbsence, 32)
	catalogPut(rawAbsence, visualOff+24, 1)
	catalogPut(rawAbsence, visualOff+28, 4)
	if e = os.WriteFile(s[1].Path, rawAbsence, 0600); e != nil {
		t.Fatal(e)
	}
	s[1].SHA256 = cgfbTestSHA(rawAbsence)
	base, e = CompileProfiledPhysicalCatalog(s)
	if e != nil {
		t.Fatal(e)
	}
	// Same source SHA may have a different exact archive key; this is useful for
	// archive aliases, and must compare the fields available in both profiles.
	physical := s[0]
	physical.Key = "archive/base-physical-alias.cgf"
	absent := s[1]
	absent.Key = "archive/base-absence-alias.cgf"
	c, e := CompileArchivedPhysicalCatalogV3(base, []PhysicalCatalogSource{physical, absent})
	if e != nil {
		t.Fatal(e)
	}
	m, _ := c.Model(2)
	old, _ := base.Model(0)
	comparePhysicalCatalogProfile(t, m, old)
	m, _ = c.Model(3)
	if m.DataKind() != ArchivedPhysicalConditionalAbsence || m.extra().payload != nil {
		t.Fatal("absence synthesized payload")
	}
	comparePhysicalCatalogProfile(t, m, func() ProfiledPhysicalCatalogModel { v, _ := base.Model(1); return v }())
	// Corrupt a body while retaining source SHA and make the payload SHA agree.
	raw := append([]byte(nil), c.data...)
	at := int(c.rows)
	pOff := catalogWord(raw, at+16)
	bodyOff := catalogWord(raw, int(pOff)+16+8)
	raw[int(pOff+bodyOff)+4] ^= 1
	n := catalogWord(raw, int(pOff)+16+12)
	sum := sha256.Sum256(raw[pOff+bodyOff : pOff+bodyOff+n])
	copy(raw[int(pOff)+16+16:], sum[:])
	pn := catalogWord(raw, at+20)
	sum = sha256.Sum256(raw[pOff : pOff+pn])
	copy(raw[at+72:at+104], sum[:])
	if _, e = parseArchivedPhysicalCatalogV3Owned(raw); e == nil {
		t.Fatal("contradictory cross-base body accepted")
	}
}
func TestArchivedPhysicalCatalogV3RejectsCorruptionAndBounds(t *testing.T) {
	c, _ := archivedV3Fixture(t)
	at := int(c.rows)
	mutations := []struct {
		name   string
		mutate func([]byte)
	}{
		{"version", func(b []byte) { catalogPut(b, 8, 2) }}, {"total", func(b []byte) { catalogPut(b, 12, 10001) }}, {"baseCount", func(b []byte) { catalogPut(b, 24, 1) }}, {"addCount", func(b []byte) { catalogPut(b, 28, 0) }}, {"rowsWrap", func(b []byte) { catalogPut(b, 32, ^uint32(0)) }},
		{"headerReserved", func(b []byte) { b[63] = 1 }}, {"rowReserved", func(b []byte) { b[at+127] = 1 }}, {"keyOffset", func(b []byte) { catalogPut(b, at, 0) }}, {"keySize", func(b []byte) { catalogPut(b, at+4, ^uint32(0)) }},
		{"proofSpan", func(b []byte) { catalogPut(b, at+12, ^uint32(0)) }}, {"payloadSpan", func(b []byte) { catalogPut(b, at+20, ^uint32(0)) }}, {"sourceSHA", func(b []byte) { b[at+40] ^= 1 }}, {"payloadSHA", func(b []byte) { b[at+72] ^= 1 }},
		{"dataKind", func(b []byte) { catalogPut(b, at+24, uint32(ArchivedPhysicalExternal)) }}, {"profile", func(b []byte) { catalogPut(b, at+28, 1) }}, {"eligibility", func(b []byte) { catalogPut(b, at+32, 1) }}, {"stage", func(b []byte) { catalogPut(b, at+36, uint32(ArchivedPhysicalPostRenderUnknown)) }},
		{"aliasSpan", func(b []byte) { catalogPut(b, at+128+8, catalogWord(b, at+8)+1) }}, {"aliasKind", func(b []byte) { catalogPut(b, at+128+24, 2) }},
	}
	for _, m := range mutations {
		t.Run(m.name, func(t *testing.T) {
			b := append([]byte(nil), c.data...)
			m.mutate(b)
			if _, e := parseArchivedPhysicalCatalogV3Owned(b); e == nil {
				t.Fatal("accepted corruption")
			}
		})
	}
	for end := 0; end < len(c.data); end++ {
		if _, e := parseArchivedPhysicalCatalogV3Owned(c.data[:end:end]); e == nil {
			t.Fatalf("accepted truncation%d", end)
		}
	}
	b := append(append([]byte(nil), c.data...), 0)
	catalogPut(b, 36, uint32(len(b)))
	if _, e := parseArchivedPhysicalCatalogV3Owned(b); e == nil {
		t.Fatal("trailing bytes")
	}
	var nilCatalog *ArchivedPhysicalCatalogV3
	if nilCatalog.ModelCount() != 0 || nilCatalog.InputBytes() != 0 || nilCatalog.IndexBytes() != 0 || nilCatalog.InputSHA256() != "" {
		t.Fatal("nil accessors")
	}
	if _, e := nilCatalog.Model(0); e == nil {
		t.Fatal("nil model")
	}
	if _, e := nilCatalog.WriteTo(&bytes.Buffer{}); e == nil {
		t.Fatal("nil writer")
	}
	zero := ArchivedPhysicalCatalogV3Model{}
	if _, e := zero.Source(); e == nil {
		t.Fatal("zero source")
	}
	if _, _, e := zero.Physical(0); e == nil {
		t.Fatal("zero physical")
	}
	if _, _, e := zero.External(0); e == nil {
		t.Fatal("zero external")
	}
	if _, e := zero.Slot(0); e == nil {
		t.Fatal("zero slot")
	}
	for _, slot := range []int{-1, 4} {
		m, _ := c.Model(2)
		if _, _, e := m.Physical(slot); e == nil {
			t.Fatal("slot range")
		}
		if _, _, e := m.External(slot); e == nil {
			t.Fatal("external slot range")
		}
	}
}
func TestArchivedPhysicalCatalogV3ReadOnlyConcurrent(t *testing.T) {
	c, _ := archivedV3Fixture(t)
	sum := c.InputSHA256()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 50; n++ {
				for row := 0; row < c.ModelCount(); row++ {
					m, e := c.Model(row)
					if e != nil {
						t.Error(e)
						return
					}
					if m.NativeEligibility() != PhysicalNativeEligibilityUnknown {
						t.Error("native eligibility")
					}
					_, _ = m.Source()
					_ = m.Node()
					for slot := 0; slot < 4; slot++ {
						_, _ = m.Slot(slot)
						_, _, _ = m.Physical(slot)
						_, _, _ = m.External(slot)
					}
				}
			}
		}()
	}
	wg.Wait()
	if c.InputSHA256() != sum {
		t.Fatal("owner changed")
	}
	if a := testing.AllocsPerRun(50, func() {
		m, _ := c.Model(2)
		_ = m.Node()
		_, _ = m.Slot(0)
		_, _, _ = m.Physical(0)
		_, _, _ = m.External(0)
	}); a != 0 {
		t.Fatalf("hot views allocate %v", a)
	}
}

// The producer sees original CGFs only offline. The consumer below requires
// just the one immutable catalog, not the originals, loose proofs or streams.
func TestArchivedPhysicalCatalogV3OriginalProducer(t *testing.T) {
	root, basePath, baseSHA, out := os.Getenv("ZONEGO_V3_CGF_ROOT"), os.Getenv("ZONEGO_V3_BASE"), os.Getenv("ZONEGO_V3_BASE_SHA"), os.Getenv("ZONEGO_V3_OUT")
	if root == "" || basePath == "" || baseSHA == "" || out == "" {
		t.Skip("original producer supplied by focused proof")
	}
	base, e := LoadProfiledPhysicalCatalog(basePath, baseSHA)
	if e != nil {
		t.Fatal(e)
	}
	specs := []struct{ key, sha string }{
		{"objects/env/02_harihara/04_su/su_light_a.cgf", "87ea88e2754cd722dfdf5f2e24694b376c7ecd923a49eed1a52eec3a3890e080"},
		{"objects/item/shield/shield_31_1/shield_31_1.cgf", "394086bb273e05f29f547a74ed3c24b704190864a0e0ae227d9f4102fc24fb47"},
		{"objects/effects/test_magma.cgf", "86276b490f1ca857aba3309d3d12a8162d62eda87ce7121bfd97a5b39a388401"},
	}
	var sources []PhysicalCatalogSource
	for _, s := range specs {
		sources = append(sources, PhysicalCatalogSource{"game/" + s.key, filepath.Join(root, "game", filepath.FromSlash(s.key)), s.sha})
	}
	c, e := CompileArchivedPhysicalCatalogV3(base, sources)
	if e != nil {
		t.Fatal(e)
	}
	if c.ModelCount() != 22 {
		t.Fatal("real model count", c.ModelCount())
	}
	kinds := []ArchivedPhysicalDataKind{ArchivedPhysicalEmbedded, ArchivedPhysicalExternal, ArchivedPhysicalConditionalAbsence}
	var evidence [3]CGFCompiledSimpleNodeEvidence
	for i := range kinds {
		m, _ := c.Model(19 + i)
		if m.DataKind() != kinds[i] {
			t.Fatalf("model%d kind%d", i, m.DataKind())
		}
		original, e := LoadCGF(sources[i].Path, sources[i].SHA256)
		if e != nil {
			t.Fatal(e)
		}
		ev, e := InspectCGFCompiledSimpleNode(original)
		if e != nil {
			t.Fatal(e)
		}
		got, ok, e := m.NodeEvidence()
		if e != nil || !ok || ev != got {
			t.Fatal("original evidence differs")
		}
		evidence[i] = ev
	}
	f, e := os.Create(filepath.Join(out, "models-v3.pack"))
	if e != nil {
		t.Fatal(e)
	}
	_, e = c.WriteTo(f)
	closeErr := f.Close()
	if e != nil || closeErr != nil {
		t.Fatal(e, closeErr)
	}
	raw, e := json.Marshal(evidence)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(out, "node-evidence.json"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	t.Logf("V3 models=%d packBytes=%d indexBytes=%d SHA=%s", c.ModelCount(), c.InputBytes(), c.IndexBytes(), c.InputSHA256())
}
func TestArchivedPhysicalCatalogV3ConsumerWithoutCGF(t *testing.T) {
	path, sha, evidencePath, evidenceSHA := os.Getenv("ZONEGO_V3_PACK"), os.Getenv("ZONEGO_V3_PACK_SHA"), os.Getenv("ZONEGO_V3_EVIDENCE"), os.Getenv("ZONEGO_V3_EVIDENCE_SHA")
	if path == "" || sha == "" || evidencePath == "" || evidenceSHA == "" {
		t.Skip("compact consumer supplied by focused proof")
	}
	for _, p := range []string{"/original", "/shield.cgf"} {
		if _, e := os.Stat(p); !errors.Is(e, os.ErrNotExist) {
			t.Fatal("original mounted in runtime consumer", p)
		}
	}
	c, e := LoadArchivedPhysicalCatalogV3(path, sha)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(evidencePath)
	if e != nil || cgfbTestSHA(raw) != evidenceSHA {
		t.Fatal("evidence SHA", e)
	}
	var evidence [3]CGFCompiledSimpleNodeEvidence
	if e = json.Unmarshal(raw, &evidence); e != nil {
		t.Fatal(e)
	}
	for i := range evidence {
		m, _ := c.Model(19 + i)
		ev, ok, e := m.NodeEvidence()
		if e != nil || !ok || ev != evidence[i] {
			t.Fatal("detached source evidence")
		}
	}
	su, _ := c.Model(19)
	blob, ok, e := su.Physical(0)
	if e != nil || !ok || blob.InputBytes() != 10585 {
		t.Fatal("su payload", e)
	}
	shield, _ := c.Model(20)
	ext, ok, e := shield.External(0)
	if e != nil || !ok || ext.InputBytes() != 5630 {
		t.Fatal("shield external", e)
	}
	slot, e := shield.Slot(0)
	if e != nil || !slot.Present {
		t.Fatal("external slot absence", e)
	}
	if b, ok, e := shield.Physical(0); e != nil || ok || b != nil {
		t.Fatal("external masquerades embedded")
	}
	magma, _ := c.Model(21)
	if magma.DataKind() != ArchivedPhysicalConditionalAbsence || magma.extra().payload != nil {
		t.Fatal("magma absence")
	}
	t.Logf("CGF mounts=0 V3models=%d bytes=%d", c.ModelCount(), c.InputBytes())
}

func FuzzArchivedPhysicalCatalogV3(f *testing.F) {
	c, _ := archivedV3Fixture(f)
	f.Add(c.data)
	compound, _ := compoundCatalogFixture(f)
	f.Add(compound.data)
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 2*1024*1024 {
			t.Skip()
		}
		c, e := parseArchivedPhysicalCatalogV3Owned(b)
		if e != nil {
			return
		}
		for row := 0; row < c.ModelCount(); row++ {
			m, e := c.Model(row)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = m.Source(); e != nil {
				t.Fatal(e)
			}
			_ = m.Node()
			for partRow := 0; partRow < m.PartCount(); partRow++ {
				part, e := m.Part(partRow)
				if e != nil {
					t.Fatal(e)
				}
				for slot := 0; slot < 4; slot++ {
					if _, e = part.Slot(slot); e != nil {
						t.Fatal(e)
					}
					if _, _, e = part.Physical(slot); e != nil {
						t.Fatal(e)
					}
					if _, _, e = part.External(slot); e != nil {
						t.Fatal(e)
					}
				}
			}
		}
	})
}
