package geometry

import (
	"crypto/sha256"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func simpleReviewPhysicalEntry(id int32, blob []byte) cgfbTestEntry {
	b := make([]byte, 40+len(blob))
	catalogPut(b, 16, uint32(len(blob)))
	copy(b[40:], blob)
	return cgfbTestEntry{id, 0xcccc0018, 0x800, b}
}

func simpleReviewCGF(t testing.TB, kind PhysicalKind, compound, mixed bool) []byte {
	t.Helper()
	blob := simpleTestBytes(kind)
	// These are deliberately raw archived words. The scanner must classify the
	// selected present shape as unsupported without trying a finite ray kernel.
	catalogPut(blob, 72, 0x7fc12345)
	catalogPut(blob, 76, 0xff800000)
	if compound {
		children, selected := 1, int32(2000)
		if mixed {
			children, selected = 2, 2001 // Supported Box part precedes raw shape.
		}
		entries := compoundPayloadEntries(children)
		for i := range entries {
			if entries[i].id == selected {
				entries[i] = simpleReviewPhysicalEntry(selected, blob)
			}
		}
		return cgfbTestBuild(entries)
	}
	c, e := parseCGFOwned(cmpdEmbedded(false, false))
	if e != nil {
		t.Fatal(e)
	}
	var entries []cgfbTestEntry
	for row := 0; row < c.ChunkCount(); row++ {
		ch, _ := c.Chunk(row)
		b, e := c.CopyChunk(row)
		if e != nil {
			t.Fatal(e)
		}
		entry := cgfbTestEntry{ch.ID, ch.TypeRaw, ch.VersionRaw, b}
		if ch.ID == 13 {
			if mixed {
				// A source-derived synthetic Box fixture, not a hand-built runtime
				// PhysicalBlob; compile/load both shapes through the actual pipeline.
				for _, original := range compoundPayloadEntries(1) {
					if original.id == 2000 {
						entry = simpleReviewPhysicalEntry(13, original.data[40:])
					}
				}
			} else {
				entry = simpleReviewPhysicalEntry(13, blob)
			}
		}
		if mixed && ch.ID == 14 {
			catalogPut(entry.data, 0x70, 123)
		}
		entries = append(entries, entry)
	}
	if mixed {
		entries = append(entries, simpleReviewPhysicalEntry(123, blob))
	}
	return cgfbTestBuild(entries)
}

func simpleReviewInstances(t testing.TB, kind PhysicalKind, compound, mixed bool) (ArchivedPhysicalInstancesV3Lab, *ArchivedPhysicalCatalogV3) {
	t.Helper()
	raw := simpleReviewCGF(t, kind, compound, mixed)
	dir := t.TempDir()
	sourcePath, packPath := filepath.Join(dir, "synthetic.cgf"), filepath.Join(dir, "compact.pack")
	if e := os.WriteFile(sourcePath, raw, 0600); e != nil {
		t.Fatal(e)
	}
	base, _ := profiledCatalogFixture(t)
	source := []PhysicalCatalogSource{{"review/shape.cgf", sourcePath, cgfbTestSHA(raw)}}
	compile := CompileArchivedPhysicalCatalogV3
	if compound {
		compile = CompileArchivedPhysicalCatalogV3CompoundLab
	}
	catalog, e := compile(base, source)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(packPath, catalog.data, 0600); e != nil {
		t.Fatal(e)
	}
	expected := catalog.InputSHA256()
	if e = os.Remove(sourcePath); e != nil {
		t.Fatal(e)
	}
	clear(raw)
	catalog, e = LoadArchivedPhysicalCatalogV3(packPath, expected)
	if e != nil {
		t.Fatal("runtime compact loader depends on original CGF", e)
	}
	model, e := catalog.Model(catalog.base.ModelCount())
	if e != nil || model.SourceStage() != ArchivedPhysicalRawPrimitiveRuntimeUnknown || model.DataKind() != ArchivedPhysicalEmbedded || model.NativeEligibility() != PhysicalNativeEligibilityUnknown {
		t.Fatal("raw primitive promoted to Blob/runtime-ready stage", e)
	}
	brush := placementBrushFixture(0, -1)
	for i, v := range sceneRayIdentity() {
		catalogPut(brush, 71+4*i, math.Float32bits(v))
	}
	cell, e := parseCompiledCellOwned(sceneCell([][260]byte{sceneName("review/shape.cgf", [4]byte{})}, brush))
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
	cov := plan.Coverage()
	if cov.BrushRecords != 1 || cov.BrushWithGeometry != 1 || cov.BrushNoGeometryInitial != 0 || !cov.AllBrushReferencesResolved {
		t.Fatal("present raw shape became absence or missing reference", cov)
	}
	instances, e := NewArchivedPhysicalInstancesV3Lab(plan, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	return instances, catalog
}

func simpleReviewScan(t testing.TB, instances ArchivedPhysicalInstancesV3Lab, mask uint8, ray PhysicalRayIEEE, leaves int, expectedParts, absent, supportedHits int) {
	t.Helper()
	q := ArchivedSceneRayLabQuery{Ray: ray, RecordBudget: 1, LeafBudget: leaves}
	delivered := 0
	p, e := ScanArchivedSceneRayCandidatesV3Lab(instances, q, func(int, ArchivedBrushCandidateV3Lab) (uint8, error) { return mask, nil }, func(c ArchivedSceneRayV3LabContact) bool {
		delivered++
		if c.Kind != PhysicalBox || c.Slot != 0 || c.RecordRow != 0 {
			t.Fatal("raw primitive reached a supported ray/contact kernel", c)
		}
		return true
	})
	if !errors.Is(e, ErrArchivedSceneRayLabCoverage) || errors.Is(e, ErrArchivedSceneRayLabLeafBudget) || p.Complete || !p.EnumerationComplete || p.RecordsCompleted != 1 || p.GeometryCandidates != 1 || p.NoGeometryInitial != 0 || p.Unresolved != 0 || p.UnsupportedSlots != 1 || p.SlotsAbsent != absent || p.SlotsSelected != expectedParts || p.MeshInstances != 0 || p.BoxInstances != leaves || p.LeavesProcessed != leaves || p.LeafHits != supportedHits || p.HitsDelivered != supportedHits || delivered != supportedHits {
		t.Fatal("unsupported selected shape produced false absence/miss/completion or lost partial hits", p, e, delivered)
	}
}

func TestPhysicalSimpleReviewSelectedPresentIsCoverageGap(t *testing.T) {
	for _, kind := range []PhysicalKind{PhysicalSphere, PhysicalCylinder} {
		instances, catalog := simpleReviewInstances(t, kind, false, false)
		before := sha256.Sum256(catalog.data)
		c, e := instances.Candidate(0)
		if e != nil || c.State != ArchivedBrushCandidateGeometry {
			t.Fatal(e)
		}
		info, e := c.Model.Slot(0)
		blob, present, pe := c.Model.Physical(0)
		if e != nil || pe != nil || !info.Present || !present || blob.Kind() != kind {
			t.Fatal("present selected primitive lost", e, pe)
		}
		// A distant ray is still not evidence of a miss: no simple query kernel
		// exists. An exact zero leaf budget must not conceal the coverage gap.
		simpleReviewScan(t, instances, 1, PhysicalRayIEEE{Vec3{100000, 100000, 100000}, Vec3{1, 0, 0}}, 0, 1, 0, 0)
		if sha256.Sum256(catalog.data) != before {
			t.Fatal("scene query mutated shared compact bytes")
		}
	}
}

func TestPhysicalSimpleReviewCompoundRootAbsenceStaysScoped(t *testing.T) {
	for _, kind := range []PhysicalKind{PhysicalSphere, PhysicalCylinder} {
		instances, _ := simpleReviewInstances(t, kind, true, false)
		c, e := instances.Candidate(0)
		if e != nil || c.State != ArchivedBrushCandidateGeometry || c.FrameAvailable {
			t.Fatal("compound raw shape flattened or considered absent", e)
		}
		root, _ := c.Model.Part(0)
		child, _ := c.Model.Part(1)
		info, e := child.Slot(0)
		blob, present, pe := child.Physical(0)
		if root.DataKind() != ArchivedPhysicalConditionalAbsence || child.DataKind() != ArchivedPhysicalEmbedded || e != nil || pe != nil || !info.Present || !present || blob.Kind() != kind {
			t.Fatal("scoped root absence erased child presence", e, pe)
		}
		simpleReviewScan(t, instances, 1, PhysicalRayIEEE{Vec3{100000, 100000, 100000}, Vec3{1, 0, 0}}, 0, 2, 1, 0)
	}
}

func TestPhysicalSimpleReviewMixedSupportedHitsSurviveUnsupported(t *testing.T) {
	for _, compound := range []bool{false, true} {
		for _, kind := range []PhysicalKind{PhysicalSphere, PhysicalCylinder} {
			instances, _ := simpleReviewInstances(t, kind, compound, true)
			c, e := instances.Candidate(0)
			if e != nil {
				t.Fatal(e)
			}
			part, mask, selected, absent := 0, uint8(3), 2, 0
			if compound {
				part, mask, selected, absent = 1, 1, 3, 1
			}
			frame, e := c.PartFrame(part)
			if e != nil {
				t.Fatal(e)
			}
			p := frame.Frame.Position
			// The supported Box consumes exactly the leaf budget before the raw
			// shape; classification must continue and preserve its delivered hit.
			simpleReviewScan(t, instances, mask, PhysicalRayIEEE{Vec3{p.X - 4, p.Y, p.Z}, Vec3{8, 0, 0}}, 1, selected, absent, 1)
			// A miss in the supported part does not turn the unsupported part into
			// a global miss. Both cases finish enumeration with ErrCoverage.
			simpleReviewScan(t, instances, mask, PhysicalRayIEEE{Vec3{100000, 100000, 100000}, Vec3{1, 0, 0}}, 1, selected, absent, 0)
		}
	}
}
