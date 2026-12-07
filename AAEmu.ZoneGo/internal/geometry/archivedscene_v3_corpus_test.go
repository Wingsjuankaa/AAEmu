package geometry

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"
)

func TestArchivedPhysicalSceneV3IndependentSceneCorpus(t *testing.T) {
	var corpus struct {
		Schema    int `json:"schema_version"`
		Instances int `json:"geometry_instances"`
		Frames    []struct {
			Row      int                      `json:"row"`
			Slot     int                      `json:"slot"`
			DataKind ArchivedPhysicalDataKind `json:"data_kind"`
			Words    [13]uint32               `json:"frame_words"`
		} `json:"frames"`
		Cases []struct {
			Name     string    `json:"name"`
			Ray      [6]uint32 `json:"world_ray_words"`
			Control  uint32    `json:"control10_word"`
			Mask     uint8     `json:"slot_mask"`
			Count    int       `json:"candidate_count"`
			Leaves   int       `json:"total_leaves"`
			Contacts []struct {
				Row         int                      `json:"record_row"`
				Slot        uint8                    `json:"slot"`
				Kind        PhysicalKind             `json:"kind"`
				DataKind    ArchivedPhysicalDataKind `json:"data_kind"`
				Triangle    *int                     `json:"triangle"`
				Leaf        [10]uint32               `json:"leaf_output_words"`
				Fraction    *uint32                  `json:"fraction_word"`
				Point       [3]uint32                `json:"world_point_words"`
				Normal      [3]uint32                `json:"world_normal_words"`
				Material    *byte                    `json:"material_raw"`
				NormalState TriangleNormalIEEEState  `json:"normal_state"`
			} `json:"expected_candidates"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(brushPoseCorpusBytes(t, "ZONEGO_SCENE_V3_RAY_VECTORS"), &corpus); err != nil {
		t.Fatal(err)
	}
	if corpus.Schema != 1 || corpus.Instances != 89 || len(corpus.Cases) != 3 {
		t.Fatal("scene corpus provenance")
	}
	cell, err := LoadCompiledObjectCell(os.Getenv("ZONEGO_BRUSH_PLACEMENT_CELL"), "29582ca10169c83d22cbca1273f17bc8ac10bcd5a4351e7ba32e8d51d352f819")
	if err != nil {
		t.Fatal(err)
	}
	placements, err := IndexCompiledPlacements(cell)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := LoadArchivedPhysicalCatalogV3(os.Getenv("ZONEGO_V3_PACK"), os.Getenv("ZONEGO_V3_PACK_SHA"))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanArchivedPhysicalSceneV3References(placements, cat)
	if err != nil {
		t.Fatal(err)
	}
	cov := plan.Coverage()
	if cov.Records != 181 || cov.BrushRecords != 116 || cov.BrushWithGeometry != 89 || cov.BrushEmbedded != 88 || cov.BrushExternal != 1 || cov.BrushNoGeometryInitial != 23 || cov.BrushMissingModel != 4 || cov.GeometryModelNames != 15 || cov.NoGeometryInitialModelNames != 7 || cov.MissingModelNames != 1 || cov.AllBrushReferencesResolved || cov.AllBrushGeometryPresent {
		t.Fatalf("V3 original coverage %+v", cov)
	}
	for row := 0; row < int(cov.Records); row++ {
		r, e := plan.Record(row)
		if e != nil {
			t.Fatal(e)
		}
		if r.Kind != CompiledPlacementBrush {
			continue
		}
		b, e := plan.Brush(row)
		if e != nil {
			t.Fatal(e)
		}
		if b.Status == PhysicalSceneNoGeometryInitialSimple {
			instance, e := NewArchivedPhysicalInstancesV3Lab(plan, 0, 0)
			if e != nil {
				t.Fatal(e)
			}
			candidate, e := instance.Candidate(row)
			if e != nil || candidate.PoseAvailable || candidate.FrameAvailable {
				t.Fatal("absence fabricated frame")
			}
		}
	}
	instances, err := NewArchivedPhysicalInstancesV3Lab(plan, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(corpus.Frames) != 89 {
		t.Fatal("independent frame count")
	}
	for _, fixture := range corpus.Frames {
		candidate, e := instances.Candidate(fixture.Row)
		if e != nil || !candidate.FrameAvailable || candidate.Model.DataKind() != fixture.DataKind || candidate.NativeEligibility != PhysicalNativeEligibilityUnknown {
			t.Fatal("independent frame candidate", fixture.Row, e)
		}
		frame := candidate.Composition.Frame
		words := [13]uint32{math.Float32bits(frame.Position.X), math.Float32bits(frame.Position.Y), math.Float32bits(frame.Position.Z)}
		for i, v := range frame.Basis {
			words[3+i] = math.Float32bits(v)
		}
		words[12] = math.Float32bits(frame.Scale)
		if words != fixture.Words {
			t.Fatal("independent frame bits", fixture.Row, words, fixture.Words)
		}
		slot, e := candidate.Model.Slot(fixture.Slot)
		if e != nil || !slot.Present || int(slot.Slot) != fixture.Slot {
			t.Fatal("independent slot", fixture.Row, e)
		}
	}
	total := 0
	for _, fixture := range corpus.Cases {
		f := func(i int) float32 { return math.Float32frombits(fixture.Ray[i]) }
		q := ArchivedSceneRayLabQuery{Ray: PhysicalRayIEEE{Vec3{f(0), f(1), f(2)}, Vec3{f(3), f(4), f(5)}}, LocalControl10: math.Float32frombits(fixture.Control), RecordBudget: 181, LeafBudget: fixture.Leaves}
		at := 0
		r, err := ScanArchivedSceneRayCandidatesV3Lab(instances, q, func(int, ArchivedBrushCandidateV3Lab) (uint8, error) { return fixture.Mask, nil }, func(c ArchivedSceneRayV3LabContact) bool {
			if at >= len(fixture.Contacts) {
				t.Fatal(fixture.Name, "extra candidate")
			}
			e := fixture.Contacts[at]
			at++
			var raw [10]uint32
			var fraction float32
			if c.Kind == PhysicalTriMesh {
				raw = c.Mesh.Leaf.RawOutputWords()
				fraction = c.Mesh.Leaf.DerivedFraction
				if e.Triangle == nil || c.Mesh.Triangle != *e.Triangle || c.Mesh.NormalState != e.NormalState || c.Mesh.MaterialPresent != (e.Material != nil) || e.Material != nil && c.Mesh.MaterialRaw != *e.Material {
					t.Fatal(fixture.Name, "mesh provenance", at)
				}
			} else {
				raw = c.Box.RawOutputWords()
				fraction = c.Box.DerivedFraction
				if e.Triangle != nil {
					t.Fatal("box acquired face")
				}
			}
			point := [3]uint32{math.Float32bits(c.World.Point.X), math.Float32bits(c.World.Point.Y), math.Float32bits(c.World.Point.Z)}
			normal := [3]uint32{math.Float32bits(c.World.Normal.X), math.Float32bits(c.World.Normal.Y), math.Float32bits(c.World.Normal.Z)}
			if c.DataKind != e.DataKind || c.RecordRow != e.Row || c.Slot != e.Slot || c.Kind != e.Kind || raw != e.Leaf || point != e.Point || normal != e.Normal || e.Fraction != nil && math.Float32bits(fraction) != *e.Fraction {
				t.Fatal(fixture.Name, "candidate bits", at, c.RecordRow, e.Row)
			}
			return true
		})
		if !errors.Is(err, ErrArchivedSceneRayLabCoverage) || r.Complete || !r.EnumerationComplete || r.RecordsCompleted != 181 || r.GeometryCandidates != 89 || r.MeshInstances != 60 || r.BoxInstances != 29 || r.NoGeometryInitial != 23 || r.Unresolved != 4 || r.Decals != 65 || r.LeavesProcessed != fixture.Leaves || r.HitsDelivered != fixture.Count || at != fixture.Count {
			t.Fatal(fixture.Name, r, at, err)
		}
		t.Logf("V3 query %s leaves=%d contacts=%d", fixture.Name, r.LeavesProcessed, at)
		total += at
	}
	if total < 15 {
		t.Fatal("candidate corpus count", total)
	}
}
