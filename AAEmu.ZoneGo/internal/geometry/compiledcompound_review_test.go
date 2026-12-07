package geometry

import (
	"crypto/sha256"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These adversarial buffers refresh all relevant inner digests. Rejection must
// come from source/type/profile consistency rather than an obsolete checksum.
func compoundReviewProofRelocate(t testing.TB, b []byte, p *compiledModelMetadataProof, ch CGFChunk, off uint32) [40]byte {
	t.Helper()
	if p.header.Version != 0x745 || ch.TypeRaw != 0xcccc0018 {
		t.Fatal("review fixture requires Physics800 and directory745")
	}
	catalogPut(b, 80+4+int(ch.TableRow)*20+8, off)
	for row := uint32(0); row < p.payloads; row++ {
		at := 80 + int(p.dirBytes+row*compiledModelProofRow)
		if catalogWord(b, at) != ch.TableRow {
			continue
		}
		stored, n := catalogWord(b, at+4), catalogWord(b, at+8)
		if n != 40 {
			t.Fatal("physical metadata was not a prefix")
		}
		catalogPut(b, int(stored)+8, off)
		digest := sha256.Sum256(b[stored : stored+n])
		copy(b[at+12:at+44], digest[:])
		var out [40]byte
		copy(out[:], b[stored:stored+n])
		return out
	}
	t.Fatal("missing retained physical prefix")
	return [40]byte{}
}

func TestCompiledCompoundReviewCrossPartOverlapBeyondPrefixes(t *testing.T) {
	_, originalProof, compound := compoundPayloadFixture(t, 2)
	first, e := noGeometryFind(originalProof, 2000)
	if e != nil {
		t.Fatal(e)
	}
	second, e := noGeometryFind(originalProof, 2001)
	if e != nil {
		t.Fatal(e)
	}
	// Declare room after all retained metadata, so this case cannot fail from
	// an unrelated Node/header overlap. SourceSHA remains a provenance claim;
	// this tests compact-loader consistency, not authentication of omitted CGF.
	ledger := append([]byte(nil), originalProof.data...)
	start := originalProof.sourceBytes + 16
	catalogPut(ledger, 12, originalProof.sourceBytes+512)
	compoundReviewProofRelocate(t, ledger, originalProof, first, start)
	secondPrefix := compoundReviewProofRelocate(t, ledger, originalProof, second, start+44)
	proof, e := parseCompiledModelMetadataLedgerOwned(ledger)
	if e != nil {
		t.Fatal("consistent metadata prefixes rejected before geometry", e)
	}
	data := append([]byte(nil), compound.data...)
	rowA, rowB := 16+compiledCompoundPayloadRow, 16+2*compiledCompoundPayloadRow
	offA, nA := catalogWord(data, rowA+12), catalogWord(data, rowA+16)
	offB, nB := catalogWord(data, rowB+12), catalogWord(data, rowB+16)
	partA, partB := data[offA:offA+nA], data[offB:offB+nB]
	bodyA, bodyAN := catalogWord(partA, 16+8), catalogWord(partA, 16+12)
	bodyB := catalogWord(partB, 16+8)
	// Second Header40 lies inside the first Box's opaque Metadata64. Make the
	// known prefix byte-consistent; the conflict begins at the second BODY,
	// beyond both retained prefixes: BoxA metadata0 versus BoxB outer marker1.
	copy(partA[bodyA+4:bodyA+44], secondPrefix[:])
	catalogPut(partA, int(bodyA)+44, 0)
	if catalogWord(partB, int(bodyB)) != 1 {
		t.Fatal("second body is not the expected original outer marker")
	}
	digest := sha256.Sum256(partA[bodyA : bodyA+bodyAN])
	copy(partA[16+16:16+48], digest[:])
	digest = sha256.Sum256(partA)
	copy(data[rowA+24:rowA+56], digest[:])
	// Both selected-Mesh payloads must be valid on their own against ALL known
	// source metadata. Only the cross-part source-body union can reject this.
	if _, e = parseCompiledMeshPayloadOwned(partA, proof, 100); e != nil {
		t.Fatal("first individual payload failed before cross-part assertion", e)
	}
	if _, e = parseCompiledMeshPayloadOwned(partB, proof, 101); e != nil {
		t.Fatal("second individual payload failed before cross-part assertion", e)
	}
	if _, e = parseCompiledCompoundModelPayloadOwned(data, proof); e == nil || !strings.Contains(e.Error(), "contradictory known source metadata/geometry intervals") {
		t.Fatal("cross-part contradiction was not rejected by the intended gate", e)
	}
}

func compoundReviewRefreshOuterDigests(t testing.TB, b []byte) {
	t.Helper()
	rows, count := catalogWord(b, 32), catalogWord(b, 28)
	for row := uint32(0); row < count; row++ {
		at := int(rows + row*archivedCatalogV3Row)
		off, n := catalogWord(b, at+16), catalogWord(b, at+20)
		if n == 0 {
			continue
		}
		digest := sha256.Sum256(b[off : off+n])
		copy(b[at+72:at+104], digest[:])
	}
}

func TestCompiledCompoundReviewDigestedTagsRemainTyped(t *testing.T) {
	catalog, _ := compoundCatalogFixture(t)
	outerRow := int(catalog.rows)
	for _, changeDTA := range []bool{false, true} {
		b := append([]byte(nil), catalog.data...)
		payloadAt := int(catalogWord(b, outerRow+16))
		partRow := payloadAt + 16 + compiledCompoundPayloadRow
		off, n := catalogWord(b, partRow+12), catalogWord(b, partRow+16)
		part := b[payloadAt+int(off) : payloadAt+int(off+n)]
		catalogPut(b, partRow+20, uint32(ArchivedPhysicalExternal))
		want := "part kind differs from payload"
		if changeDTA {
			// The body hash remains correct because only its type tag changes.
			// Refresh the enclosing DTA and both source aliases' catalog digests.
			catalogPut(part, 16, compiledModelSlotExternal)
			digest := sha256.Sum256(part)
			copy(b[partRow+24:partRow+56], digest[:])
			want = "external canonical slot/header"
		}
		compoundReviewRefreshOuterDigests(t, b)
		if _, e := parseArchivedPhysicalCatalogV3Owned(b); e == nil || !strings.Contains(e.Error(), want) {
			t.Fatalf("retagged embedded Box accepted or stopped at an obsolete digest: DTA=%v error=%v", changeDTA, e)
		}
	}
}

func TestCompiledCompoundReviewAliasKeyCannotBypassScope(t *testing.T) {
	catalog, source := compoundCatalogFixture(t)
	alias := source
	alias.Key = "archive/compound_lod.cgf"
	if _, e := CompileArchivedPhysicalCatalogV3CompoundLab(catalog.base, []PhysicalCatalogSource{source, alias}); e == nil || !strings.Contains(e.Error(), "LOD") {
		t.Fatal("compiler source alias bypassed per-key primary scope", e)
	}
	b := append([]byte(nil), catalog.data...)
	aliasRow := int(catalog.rows) + archivedCatalogV3Row
	keyAt, keyN := catalogWord(b, aliasRow), catalogWord(b, aliasRow+4)
	if keyN < 4 {
		t.Fatal("short alias key fixture")
	}
	copy(b[keyAt:keyAt+4], "_lod")
	if _, e := parseArchivedPhysicalCatalogV3Owned(b); e == nil || !strings.Contains(e.Error(), "LOD") {
		t.Fatal("loader reused source alias before applying key gate", e)
	}
}

func TestCompiledCompoundReviewGenericLedgerDoesNotWidenSingle(t *testing.T) {
	c, proof, _ := compoundPayloadFixture(t, 2)
	if _, e := compileCompiledModelMetadataProof(c); e == nil {
		t.Fatal("single compiler accepted compound through generic ledger")
	}
	if _, e := parseCompiledModelMetadataProofOwned(proof.data); e == nil {
		t.Fatal("single proof loader accepted generic compound ledger")
	}
	if _, e := proof.Evidence(); e == nil {
		t.Fatal("generic ledger fabricated single-Node evidence")
	}
	if _, e := compiledMeshPayloadMetadata(proof, 100); e != nil {
		t.Fatal("explicit selected Mesh unavailable without fabricated Node", e)
	}
}

func TestCompiledCompoundReviewDistinctPartsNeverFlatten(t *testing.T) {
	entries := compoundPayloadEntries(2)
	for i := range entries {
		if entries[i].id == 1001 {
			catalogPut(entries[i].data, 0x9c, math.Float32bits(25))
		}
	}
	raw := cgfbTestBuild(entries)
	path := filepath.Join(t.TempDir(), "distinct.cgf")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	base, _ := profiledCatalogFixture(t)
	catalog, e := CompileArchivedPhysicalCatalogV3CompoundLab(base, []PhysicalCatalogSource{{"archive/distinct.cgf", path, cgfbTestSHA(raw)}})
	if e != nil {
		t.Fatal(e)
	}
	brush := placementBrushFixture(0, -1)
	for i, v := range sceneRayIdentity() {
		catalogPut(brush, 71+i*4, math.Float32bits(v))
	}
	cell, e := parseCompiledCellOwned(sceneCell([][260]byte{sceneName("archive/distinct.cgf", [4]byte{})}, brush))
	if e != nil {
		t.Fatal(e)
	}
	placements, e := IndexCompiledPlacements(cell)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := PlanArchivedPhysicalSceneV3References(placements, catalog)
	if e != nil {
		t.Fatal(e)
	}
	instances, e := NewArchivedPhysicalInstancesV3Lab(plan, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	before := sha256.Sum256(catalog.data)
	candidate, e := instances.Candidate(0)
	if e != nil || !candidate.PoseAvailable || candidate.FrameAvailable || candidate.Composition != (PhysicalFrameIEEEComposition{}) || candidate.NativeEligibility != PhysicalNativeEligibilityUnknown {
		t.Fatal("compound candidate fabricated an admitted/flattened frame", candidate, e)
	}
	a, e := candidate.PartFrame(1)
	if e != nil {
		t.Fatal(e)
	}
	b, e := candidate.PartFrame(2)
	if e != nil || a.Frame.Position.Z == b.Frame.Position.Z {
		t.Fatal("distinct archived Node translations collapsed into one frame", a, b, e)
	}
	if _, e = candidate.PartFrame(0); e == nil {
		t.Fatal("root scoped absence exposed a physical frame")
	}
	// A detached caller-modified flattening hint must not override explicit
	// source-part derivation. No immutable catalog/model bytes are modified.
	candidate.FrameAvailable = true
	candidate.Composition = a
	again, e := candidate.PartFrame(2)
	if e != nil || again != b {
		t.Fatal("PartFrame trusted a caller's ambiguous model-level frame", again, b, e)
	}
	model := candidate.Model
	if _, _, e = model.Physical(0); e == nil {
		t.Fatal("compound model exposed an implicit root Physical")
	}
	if _, _, e = model.External(0); e == nil {
		t.Fatal("compound model exposed an implicit root External")
	}
	if _, e = model.Slot(0); e == nil {
		t.Fatal("compound model exposed an implicit root Slot")
	}
	if _, ok, e := model.NodeEvidence(); e != nil || ok {
		t.Fatal("compound fabricated simple Node evidence", e)
	}
	// Geometry remains a candidate: no part exposes a known runtime eligibility.
	part, e := model.Part(2)
	if e != nil || part.NativeEligibility() != PhysicalNativeEligibilityUnknown {
		t.Fatal("archive part promoted to native admission", e)
	}
	if _, ok, e := part.Physical(0); e != nil || !ok {
		t.Fatal("explicit child geometry lost", e)
	}
	if _, e := model.Part(-1); !errors.Is(e, ErrPhysicalCatalog) {
		t.Fatal("part bounds", e)
	}
	if sha256.Sum256(catalog.data) != before {
		t.Fatal("catalog changed while reading detached candidates")
	}
}
