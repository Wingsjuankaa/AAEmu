package geometry

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func v3ReviewSource(t testing.TB, raw []byte, key string) PhysicalCatalogSource {
	t.Helper()
	path := filepath.Join(t.TempDir(), "review.cgf")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return PhysicalCatalogSource{Key: key, Path: path, SHA256: cgfbTestSHA(raw)}
}

func v3ReviewCompile(t testing.TB, base *ProfiledPhysicalCatalog, sources []PhysicalCatalogSource) *ArchivedPhysicalCatalogV3 {
	t.Helper()
	c, err := CompileArchivedPhysicalCatalogV3(base, sources)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// The old NoGeometry fixture deliberately treated visual bytes as opaque.
// V3 preserves their headers, so supply a bounded synthetic DataStream header
// before testing the independent alias/absence gates.
func v3ReviewBoundDataStreamHeaders(t testing.TB, raw []byte) {
	t.Helper()
	c, err := parseCGFOwned(raw)
	if err != nil {
		t.Fatal(err)
	}
	for row := 0; row < c.ChunkCount(); row++ {
		ch, _ := c.Chunk(row)
		if ch.TypeRaw == 0xcccc0016 {
			if ch.Size < 44 {
				t.Fatal("fixture requires room for one visual element")
			}
			cgfbTestPut(raw, int(ch.Offset)+24, 1)
			cgfbTestPut(raw, int(ch.Offset)+28, 4)
		}
	}
}

func v3ReviewBase(t testing.TB) (*ProfiledPhysicalCatalog, []PhysicalCatalogSource) {
	t.Helper()
	sources := profiledCatalogSources(t)
	raw, err := os.ReadFile(sources[1].Path)
	if err != nil {
		t.Fatal(err)
	}
	v3ReviewBoundDataStreamHeaders(t, raw)
	if err := os.WriteFile(sources[1].Path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	sources[1].SHA256 = cgfbTestSHA(raw)
	base, err := CompileProfiledPhysicalCatalog(sources)
	if err != nil {
		t.Fatal(err)
	}
	return base, sources
}

// Absence is conditional on the key as well as the source. A same-SHA alias
// must not bypass the primary-key predicate after the first model was checked.
func TestArchivedCatalogV3ReviewAbsenceAliasChecksEachKey(t *testing.T) {
	base, source := v3ReviewBase(t)
	a, b := source[1], source[1]
	a.Key, b.Key = "extra/plain1.cgf", "extra/plain2.cgf"
	c := v3ReviewCompile(t, base, []PhysicalCatalogSource{a, b})
	if c.additional[0].proof != c.additional[1].proof || c.additional[0].payload != nil || c.additional[1].payload != nil {
		t.Fatal("same-source absence should share its proof and have no geometry")
	}
	mutated := append([]byte(nil), c.data...)
	at := int(c.rows) + archivedCatalogV3Row
	off, n := catalogWord(mutated, at), catalogWord(mutated, at+4)
	lod := "extra/_lod02.cgf"
	if len(lod) != int(n) {
		t.Fatal("fixture key width")
	}
	copy(mutated[off:off+n], lod)
	if _, err := parseArchivedPhysicalCatalogV3Owned(mutated); err == nil || !strings.Contains(err.Error(), "LOD") {
		t.Fatal("LOD alias did not reach its per-key absence predicate", err)
	}
	b.Key = lod
	if _, err := CompileArchivedPhysicalCatalogV3(base, []PhysicalCatalogSource{a, b}); err == nil || !strings.Contains(err.Error(), "LOD") {
		t.Fatal("compiler and loader must enforce the same per-key absence profile", err)
	}
}

// Refresh both nested digests so rejection must come from the existing base's
// known bytes, rather than an incidental checksum mismatch in the new row.
func TestArchivedCatalogV3ReviewCrossBaseAliasComparesNativeBytes(t *testing.T) {
	base, sources := v3ReviewBase(t)
	s := sources[0]
	s.Key = "extra/physical-alias.cgf"
	c := v3ReviewCompile(t, base, []PhysicalCatalogSource{s})
	mutated := append([]byte(nil), c.data...)
	row := int(c.rows)
	off, n := catalogWord(mutated, row+16), catalogWord(mutated, row+20)
	payload := mutated[off : off+n]
	bodyOff, bodyN := catalogWord(payload, 16+8), catalogWord(payload, 16+12)
	if bodyN <= 4 || catalogWord(payload, 16) != compiledModelSlotEmbedded {
		t.Fatal("fixture requires embedded physical data")
	}
	payload[bodyOff+4] ^= 1 // Opaque native metadata; framing/geometry stay valid.
	h := sha256.Sum256(payload[bodyOff : bodyOff+bodyN])
	for slot := 0; slot < 4; slot++ {
		at := 16 + 64*slot
		if catalogWord(payload, at) == compiledModelSlotEmbedded && catalogWord(payload, at+8) == bodyOff {
			copy(payload[at+16:at+48], h[:])
		}
	}
	h = sha256.Sum256(payload)
	copy(mutated[row+72:row+104], h[:])
	if _, err := parseArchivedPhysicalCatalogV3Owned(mutated); err == nil || !strings.Contains(err.Error(), "cross-base geometry differs") {
		t.Fatal("same source SHA contradicted known base bytes without the alias gate", err)
	}
}

func TestArchivedCatalogV3ReviewSourceAliasMustReuseCanonicalSpan(t *testing.T) {
	base, sources := v3ReviewBase(t)
	a, b := sources[1], sources[1]
	a.Key, b.Key = "extra/first.cgf", "extra/second.cgf"
	c := v3ReviewCompile(t, base, []PhysicalCatalogSource{a, b})
	mutated := append([]byte(nil), c.data...)
	row := int(c.rows) + archivedCatalogV3Row
	old, n := catalogWord(mutated, row+8), catalogWord(mutated, row+12)
	duplicate := append([]byte(nil), mutated[old:old+n]...)
	newOffset := uint32(len(mutated))
	mutated = append(mutated, duplicate...)
	catalogPut(mutated, row+8, newOffset)
	catalogPut(mutated, 36, uint32(len(mutated)))
	if _, err := parseArchivedPhysicalCatalogV3Owned(mutated); err == nil || !strings.Contains(err.Error(), "source alias") {
		t.Fatal("identical source alias silently retained a separate proof", err)
	}
}

func TestArchivedCatalogV3ReviewExternalPresenceAndDetachedOwner(t *testing.T) {
	base, _ := v3ReviewBase(t)
	s := v3ReviewSource(t, cmpdExternal(true), "extra/external-a.cgf")
	alias := s
	alias.Key = "extra/external-b.cgf"
	c := v3ReviewCompile(t, base, []PhysicalCatalogSource{s, alias})
	first, _ := c.Model(base.ModelCount())
	second, _ := c.Model(base.ModelCount() + 1)
	if first.DataKind() != ArchivedPhysicalExternal || first.SourceStage() != ArchivedPhysicalPostRenderUnknown || first.SourceProfile() != ArchivedPhysicalCompiledSingle || first.NativeEligibility() != PhysicalNativeEligibilityUnknown {
		t.Fatal("archived external data acquired native eligibility or wrong stage")
	}
	ext0, ok, err := first.External(0)
	ext1, ok1, err1 := first.External(1)
	extAlias, aliasOK, aliasErr := second.External(1)
	if err != nil || err1 != nil || aliasErr != nil || !ok || !ok1 || !aliasOK || ext0 != ext1 || ext0 != extAlias {
		t.Fatal("same source/slot aliases lost shared ownership", err, err1, aliasErr)
	}
	for slot := 0; slot < 2; slot++ {
		info, err := second.Slot(slot)
		physical, embedded, physicalErr := second.Physical(slot)
		if err != nil || physicalErr != nil || !info.Present || embedded || physical != nil || info.Slot != uint32(slot) || info.RegistrationType != 0x1000+uint32(slot) {
			t.Fatal("typed embedded=false became absent or lost slot context", info, err, physicalErr)
		}
	}
	if extAlias.Provenance().Slot.Slot != 0 {
		t.Fatal("shared external object should retain the canonical first slot")
	}
	pack := filepath.Join(t.TempDir(), "review-v3.pack")
	if err := os.WriteFile(pack, c.data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Path, []byte{0}, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadArchivedPhysicalCatalogV3(pack, c.InputSHA256())
	if err != nil {
		t.Fatal("runtime loader accessed a destroyed source CGF", err)
	}
	m, _ := loaded.Model(base.ModelCount())
	ext, present, err := m.External(0)
	if err != nil || !present || ext.CompactSHA256() != ext0.CompactSHA256() || !bytes.Equal(loaded.data[64:64+len(base.data)], base.data) {
		t.Fatal("compact load or embedded V2 bytes changed", err)
	}
}

func TestArchivedCatalogV3ReviewNilPayloadIsNotAbsenceProof(t *testing.T) {
	base, _ := v3ReviewBase(t)
	negative := cgfbTestBuild(noGeometryTestEntries())
	v3ReviewBoundDataStreamHeaders(t, negative)
	c, err := parseCGFOwned(negative)
	if err != nil {
		t.Fatal(err)
	}
	ev, err := InspectCGFCompiledSimpleNode(c)
	if err != nil {
		t.Fatal(err)
	}
	cgfbTestPut(negative, int(ev.MeshChunk.Offset)+0x6c, 0xffffffff)
	unreferenced := cmpdEmbedded(false, true)
	_, meshAt := cgfbTestLocate(unreferenced, 14)
	for slot := 0; slot < 4; slot++ {
		cgfbTestPut(unreferenced, meshAt+0x6c+4*slot, 0)
	}
	for name, raw := range map[string][]byte{"negative slot": negative, "unreferenced physical chunk": unreferenced} {
		t.Run(name, func(t *testing.T) {
			s := v3ReviewSource(t, raw, "extra/no-default-absence.cgf")
			why := "four archived slots must be exactly zero"
			if name == "unreferenced physical chunk" {
				why = "physical chunk present"
			}
			if _, err := CompileArchivedPhysicalCatalogV3(base, []PhysicalCatalogSource{s}); err == nil || !strings.Contains(err.Error(), why) {
				t.Fatal("nil payload did not reach its intended absence gate", err)
			}
		})
	}
}
