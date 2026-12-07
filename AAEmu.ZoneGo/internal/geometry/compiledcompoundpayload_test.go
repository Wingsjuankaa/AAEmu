package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func compoundPayloadEntries(children int) []cgfbTestEntry {
	entries := compiledCompoundTestEntries(children)
	for i := range entries {
		if entries[i].kind != 0xcccc0018 {
			continue
		}
		box := make([]byte, 204)
		catalogPut(box, 0, 1)
		in := boxRayTestInput(Vec3{}, Vec3{})
		copy(box[72:], in.Box64[:])
		copy(box[136:], in.Box64[:])
		catalogPut(box, 200, 1)
		entries[i].data = make([]byte, 40+204)
		catalogPut(entries[i].data, 16, 204)
		copy(entries[i].data[40:], box)
	}
	return entries
}
func compoundPayloadFixture(t testing.TB, children int) (*CGF, *compiledModelMetadataProof, *compiledCompoundModelPayload) {
	t.Helper()
	raw := cgfbTestBuild(compoundPayloadEntries(children))
	c, e := parseCGFOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	p, e := compileCompiledModelMetadataLedger(c)
	if e != nil {
		t.Fatal(e)
	}
	payload, e := compileCompiledCompoundModelPayload(c, p)
	if e != nil {
		t.Fatal(e)
	}
	return c, p, payload
}
func TestCompiledCompoundPayloadOwnershipPartsAndSource(t *testing.T) {
	c, p, payload := compoundPayloadFixture(t, 2)
	if len(payload.parts) != 3 || payload.parts[0] != nil || payload.metadata.NodeCount() != 3 || payload.metadata.NativeEligibility != PhysicalNativeEligibilityUnknown {
		t.Fatal("part count/root scope")
	}
	if _, e := compileCompiledModelPayload(c, p); e == nil {
		t.Fatal("compound forced through single Node")
	}
	for row := 1; row < 3; row++ {
		part, node, e := payload.part(row)
		if e != nil {
			t.Fatal(e)
		}
		blob, ok, e := part.Physical(0)
		if e != nil || !ok || blob.InputBytes() != 204 || node.ArchivedMeshID != int32(99+row) || node.ArchivedParentID != 15 || node.ProfilePartRow != uint32(row) {
			t.Fatal("part binding", node, e)
		}
		at := 16 + row*64
		off, n := catalogWord(payload.data, at+12), catalogWord(payload.data, at+16)
		if &part.data[0] != &payload.data[off] || len(part.data) != int(n) || cap(part.data) != len(part.data) {
			t.Fatal("part copied instead of clipped view")
		}
		s, _ := part.Slot(0)
		if !s.Present || s.ArchivedChunkID != int32(1999+row) {
			t.Fatal("slot reference")
		}
	}
	original := append([]byte(nil), payload.data...)
	a, e := parseCompiledCompoundModelPayloadOwned(payload.data, p)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(original, a.data) || a.indexBytes() <= 0 {
		t.Fatal("compound round trip")
	}
	// A same physical reference across distinct Meshes shares one serialized DTA
	// span while each runtime view is validated in its own Mesh context.
	entries := compoundPayloadEntries(2)
	var kept []cgfbTestEntry
	for _, entry := range entries {
		if entry.id == 2001 {
			continue
		}
		if entry.id == 101 {
			catalogPut(entry.data, 0x6c, 2000)
		}
		kept = append(kept, entry)
	}
	raw := cgfbTestBuild(kept)
	same, e := parseCGFOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	ledger, e := compileCompiledModelMetadataLedger(same)
	if e != nil {
		t.Fatal(e)
	}
	shared, e := compileCompiledCompoundModelPayload(same, ledger)
	if e != nil {
		t.Fatal(e)
	}
	offA, offB := catalogWord(shared.data, 16+64+12), catalogWord(shared.data, 16+128+12)
	if offA != offB || &shared.parts[1].data[0] != &shared.parts[2].data[0] {
		t.Fatal("shared source payload duplicated")
	}
}
func TestCompiledCompoundPayloadRejectsCorruptionAndTruncation(t *testing.T) {
	_, proof, payload := compoundPayloadFixture(t, 2)
	row := 16 + 64
	mutations := []struct {
		name   string
		mutate func([]byte)
	}{
		{"magic", func(b []byte) { b[0] ^= 1 }}, {"version", func(b []byte) { catalogPut(b, 8, 2) }}, {"count", func(b []byte) { catalogPut(b, 12, ^uint32(0)) }},
		{"partIndex", func(b []byte) { catalogPut(b, row, 0) }}, {"NodeID", func(b []byte) { catalogPut(b, row+4, 999) }}, {"MeshID", func(b []byte) { catalogPut(b, row+8, 14) }},
		{"offset", func(b []byte) { catalogPut(b, row+12, 0) }}, {"size", func(b []byte) { catalogPut(b, row+16, ^uint32(0)) }}, {"kind", func(b []byte) { catalogPut(b, row+20, 3) }}, {"digest", func(b []byte) { b[row+24] ^= 1 }}, {"reserved", func(b []byte) { b[row+63] = 1 }},
		{"rootOffset", func(b []byte) { catalogPut(b, 16+12, 1) }}, {"rootKind", func(b []byte) { catalogPut(b, 16+20, 1) }}, {"rootDigest", func(b []byte) { b[16+24] = 1 }},
	}
	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			b := append([]byte(nil), payload.data...)
			tc.mutate(b)
			if _, e := parseCompiledCompoundModelPayloadOwned(b, proof); e == nil {
				t.Fatal("accepted corruption")
			}
		})
	}
	for n := 0; n < len(payload.data); n++ {
		if _, e := parseCompiledCompoundModelPayloadOwned(payload.data[:n:n], proof); e == nil {
			t.Fatal("truncation", n)
		}
	}
	if _, e := parseCompiledCompoundModelPayloadOwned(append(append([]byte(nil), payload.data...), 0), proof); e == nil {
		t.Fatal("trailing bytes")
	}
	if _, e := parseCompiledCompoundModelPayloadOwned(payload.data, nil); e == nil {
		t.Fatal("nil ledger")
	}
}
func compoundCatalogFixture(t testing.TB) (*ArchivedPhysicalCatalogV3, PhysicalCatalogSource) {
	t.Helper()
	base, _ := profiledCatalogFixture(t)
	raw := cgfbTestBuild(compoundPayloadEntries(2))
	path := filepath.Join(t.TempDir(), "compound.cgf")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	source := PhysicalCatalogSource{"archive/compound.cgf", path, cgfbTestSHA(raw)}
	alias := source
	alias.Key = "archive/compound-alias.cgf"
	if _, e := CompileArchivedPhysicalCatalogV3(base, []PhysicalCatalogSource{source}); e == nil {
		t.Fatal("original V3 compiler widened without opt-in")
	}
	c, e := CompileArchivedPhysicalCatalogV3CompoundLab(base, []PhysicalCatalogSource{source, alias})
	if e != nil {
		t.Fatal(e)
	}
	return c, source
}
func TestArchivedCompoundCatalogExplicitPartsAliasesAndLoader(t *testing.T) {
	c, source := compoundCatalogFixture(t)
	model, _ := c.Model(2)
	alias, _ := c.Model(3)
	if model.SourceProfile() != ArchivedPhysicalCompiledCompoundIdentityBasis || model.DataKind() != ArchivedPhysicalEmbedded || model.PartCount() != 3 || alias.extra().compound != model.extra().compound {
		t.Fatal("compound source/alias")
	}
	if _, _, e := model.Physical(0); e == nil {
		t.Fatal("silently flattened compound")
	}
	if _, e := model.Slot(0); e == nil {
		t.Fatal("implicit root slot")
	}
	if _, _, e := model.External(0); e == nil {
		t.Fatal("implicit external")
	}
	if _, ok, e := model.NodeEvidence(); e != nil || ok {
		t.Fatal("fake single Node evidence")
	}
	root, e := model.Part(0)
	if e != nil || root.DataKind() != ArchivedPhysicalConditionalAbsence {
		t.Fatal("root scope")
	}
	if _, ok, e := root.Physical(0); e != nil || ok {
		t.Fatal("root absent stream")
	}
	child, e := model.Part(1)
	if e != nil {
		t.Fatal(e)
	}
	node, ok, e := child.CompoundNodeEvidence()
	if e != nil || !ok || node.NodeChunk.ID != 1000 || node.ArchivedParentID != 15 {
		t.Fatal("child provenance")
	}
	path := filepath.Join(t.TempDir(), "models-v3.pack")
	if e = os.WriteFile(path, c.data, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(source.Path, []byte{}, 0600); e != nil {
		t.Fatal(e)
	}
	loaded, e := LoadArchivedPhysicalCatalogV3(path, c.InputSHA256())
	if e != nil || loaded.ModelCount() != 4 {
		t.Fatal("loader needs original", e)
	}
	a, _ := loaded.Model(2)
	p, _ := a.Part(1)
	blob, present, e := p.Physical(0)
	if e != nil || !present || blob.InputBytes() != 204 {
		t.Fatal(e)
	}
	// Source profile cannot be relabelled single even with unchanged pack bytes.
	b := append([]byte(nil), c.data...)
	catalogPut(b, int(c.rows)+28, uint32(ArchivedPhysicalCompiledSingle))
	if _, e = parseArchivedPhysicalCatalogV3Owned(b); e == nil {
		t.Fatal("source profile relabelled")
	}
	for _, i := range []int{-1, 3} {
		if _, e = model.Part(i); e == nil {
			t.Fatal("part bounds")
		}
	}
}
func compoundSceneFixture(t testing.TB) (ArchivedPhysicalInstancesV3Lab, *ArchivedPhysicalCatalogV3) {
	t.Helper()
	catalog, _ := compoundCatalogFixture(t)
	var payload []byte
	for i := 0; i < 2; i++ {
		b := placementBrushFixture(0, -1)
		m := sceneRayIdentity()
		m[0], m[5], m[10] = 2, 2, 2
		m[11] = 3
		for j, v := range m {
			binary.LittleEndian.PutUint32(b[71+4*j:], math.Float32bits(v))
		}
		payload = append(payload, b...)
	}
	cell, e := parseCompiledCellOwned(sceneCell([][260]byte{sceneName("archive/compound.cgf", [4]byte{})}, payload))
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
	return instances, catalog
}
func TestArchivedCompoundScenePartFramesBudgetsAndNoAlloc(t *testing.T) {
	instances, _ := compoundSceneFixture(t)
	candidate, e := instances.Candidate(0)
	if e != nil || !candidate.PoseAvailable || candidate.FrameAvailable || candidate.State != ArchivedBrushCandidateGeometry {
		t.Fatal("compound advertised flattened frame", e)
	}
	if _, e = candidate.PartFrame(0); e == nil {
		t.Fatal("root scoped absence got a frame")
	}
	frame, e := candidate.PartFrame(1)
	if e != nil || frame.Frame.Scale != 2 || frame.Frame.Position.Z != float32(3-0.0556640625) {
		t.Fatal("Node scale/translation applied twice", frame, e)
	}
	q := ArchivedSceneRayLabQuery{Ray: PhysicalRayIEEE{Vec3{-4, 0, frame.Frame.Position.Z}, Vec3{8, 0, 0}}, RecordBudget: 2, LeafBudget: 4}
	hits := 0
	progress, e := ScanArchivedSceneRayCandidatesV3Lab(instances, q, sceneV3Slot0, func(contact ArchivedSceneRayV3LabContact) bool {
		if contact.ProfilePartRow != uint32(1+hits%2) || contact.ArchivedNodeID != int32(1000+hits%2) || contact.RecordRow != hits/2 || contact.Slot != 0 || contact.Kind != PhysicalBox || contact.World.Point.Z != frame.Frame.Position.Z {
			t.Fatal("part contact provenance", hits, contact)
		}
		hits++
		return true
	})
	if e != nil || !progress.Complete || !progress.EnumerationComplete || progress.GeometryCandidates != 2 || progress.BoxInstances != 4 || progress.SlotsSelected != 6 || progress.SlotsAbsent != 2 || progress.LeavesProcessed != 4 || hits != 4 {
		t.Fatal("compound progress", progress, e, hits)
	}
	q.LeafBudget = 1
	progress, e = ScanArchivedSceneRayCandidatesV3Lab(instances, q, sceneV3Slot0, sceneV3Continue)
	if !errors.Is(e, ErrArchivedSceneRayLabLeafBudget) || progress.LeavesProcessed != 1 || progress.RecordsCompleted != 0 || progress.Complete {
		t.Fatal("global part budget", progress, e)
	}
	q.LeafBudget = 4
	progress, e = ScanArchivedSceneRayCandidatesV3Lab(instances, q, sceneV3Slot0, func(ArchivedSceneRayV3LabContact) bool { return false })
	if !errors.Is(e, ErrArchivedSceneRayLabStopped) || progress.HitsDelivered != 1 || progress.Complete {
		t.Fatal("part stop", progress, e)
	}
	if a := testing.AllocsPerRun(20, func() { _, _ = ScanArchivedSceneRayCandidatesV3Lab(instances, q, sceneV3Slot0, sceneV3Continue) }); a != 0 {
		t.Fatalf("compound query allocations=%v", a)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 20; n++ {
				p, e := ScanArchivedSceneRayCandidatesV3Lab(instances, q, sceneV3Slot0, sceneV3Continue)
				if e != nil || p.HitsDelivered != 4 {
					t.Error(p, e)
					return
				}
			}
		}()
	}
	wg.Wait()
}
func TestCompiledCompoundPayloadOriginalSource(t *testing.T) {
	root := os.Getenv("ZONEGO_COMPILED_METADATA_CGF_ROOT")
	if root == "" {
		t.Skip("original compound source")
	}
	c, e := LoadCGF(filepath.Join(root, "game/objects/env/01_nuia/001_ndeco/old/illuminator01.cgf"), "639fc9ddb336263df7dedf52633f331a53a01caa0b06d60300cba1079e176e02")
	if e != nil {
		t.Fatal(e)
	}
	p, e := compileCompiledModelMetadataLedger(c)
	if e != nil {
		t.Fatal(e)
	}
	compound, e := compileCompiledCompoundModelPayload(c, p)
	if e != nil {
		t.Fatal(e)
	}
	if compound.metadata.NodeCount() != 2 || compound.parts[0] != nil || compound.parts[1].slots[0].physical.InputSHA256() != "b584c1d4594da4b23dc2f3138057203297dbb1a24ebc2bdeb62544c41e65de0c" {
		t.Fatal("original compound source")
	}
	t.Logf("compound metadata=%d payload=%d parts=2 original=%d", p.ProofBytes(), len(compound.data), c.InputBytes())
}

func TestArchivedCompoundSceneLatePartFrameError(t *testing.T) {
	entries := compoundPayloadEntries(2)
	for i := range entries {
		if entries[i].id == 1001 {
			catalogPut(entries[i].data, 0x9c, 0x7f7fffff)
		}
	}
	raw := cgfbTestBuild(entries)
	path := filepath.Join(t.TempDir(), "late-part.cgf")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	base, _ := profiledCatalogFixture(t)
	catalog, e := CompileArchivedPhysicalCatalogV3CompoundLab(base, []PhysicalCatalogSource{{"late-part.cgf", path, cgfbTestSHA(raw)}})
	if e != nil {
		t.Fatal(e)
	}
	b := placementBrushFixture(0, -1)
	m := brushPoseTestMatrix(1024)
	for j, v := range m {
		binary.LittleEndian.PutUint32(b[71+4*j:], math.Float32bits(v))
	}
	cell, e := parseCompiledCellOwned(sceneCell([][260]byte{sceneName("late-part.cgf", [4]byte{})}, b))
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
	c, e := instances.Candidate(0)
	if e != nil {
		t.Fatal(e)
	}
	frame, e := c.PartFrame(1)
	if e != nil {
		t.Fatal(e)
	}
	q := ArchivedSceneRayLabQuery{Ray: PhysicalRayIEEE{Vec3{frame.Frame.Position.X - 2048, frame.Frame.Position.Y, frame.Frame.Position.Z}, Vec3{4096, 0, 0}}, RecordBudget: 1, LeafBudget: 2}
	progress, e := ScanArchivedSceneRayCandidatesV3Lab(instances, q, sceneV3Slot0, sceneV3Continue)
	if !errors.Is(e, ErrPhysicalFrameIEEENonFiniteIntermediate) || errors.Is(e, ErrArchivedSceneRayLabStopped) || progress.LeavesProcessed != 1 || progress.LeafHits != 1 || progress.HitsDelivered != 1 || progress.RecordsCompleted != 0 || progress.Complete || progress.EnumerationComplete {
		t.Fatal("late frame error between parts", progress, e)
	}
}
func FuzzCompiledCompoundPayload(f *testing.F) {
	_, p, c := compoundPayloadFixture(f, 1)
	f.Add(c.data)
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<20 {
			t.Skip()
		}
		parsed, e := parseCompiledCompoundModelPayloadOwned(b, p)
		if e != nil {
			return
		}
		if sha256.Sum256(parsed.data) != sha256.Sum256(b) || len(parsed.parts) != 2 || parsed.parts[0] != nil || parsed.parts[1] == nil {
			t.Fatal("part parser invariants")
		}
	})
}
