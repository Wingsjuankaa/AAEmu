package geometry

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestArchivedCompoundOriginalProducer(t *testing.T) {
	root, basePath, baseSHA, out := os.Getenv("ZONEGO_V3_CGF_ROOT"), os.Getenv("ZONEGO_V3_BASE"), os.Getenv("ZONEGO_V3_BASE_SHA"), os.Getenv("ZONEGO_V3_OUT")
	if root == "" || basePath == "" || baseSHA == "" || out == "" {
		t.Skip("explicit original compound producer")
	}
	base, e := LoadProfiledPhysicalCatalog(basePath, baseSHA)
	if e != nil {
		t.Fatal(e)
	}
	specs := []struct{ key, sha string }{
		{"game/objects/env/02_harihara/04_su/su_light_a.cgf", "87ea88e2754cd722dfdf5f2e24694b376c7ecd923a49eed1a52eec3a3890e080"},
		{"game/objects/item/shield/shield_31_1/shield_31_1.cgf", "394086bb273e05f29f547a74ed3c24b704190864a0e0ae227d9f4102fc24fb47"},
		{"game/objects/effects/test_magma.cgf", "86276b490f1ca857aba3309d3d12a8162d62eda87ce7121bfd97a5b39a388401"},
		{"game/objects/env/01_nuia/001_ndeco/old/illuminator01.cgf", "639fc9ddb336263df7dedf52633f331a53a01caa0b06d60300cba1079e176e02"},
	}
	var sources []PhysicalCatalogSource
	for _, s := range specs {
		sources = append(sources, PhysicalCatalogSource{s.key, filepath.Join(root, filepath.FromSlash(s.key)), s.sha})
	}
	legacy, e := CompileArchivedPhysicalCatalogV3(base, sources[:3])
	if e != nil || legacy.InputSHA256() != "1f53b131fffd654122895acb9b13600faed73c146018c8fab1f95265b679c6a6" {
		t.Fatal("increment50 V3 bytes changed", e)
	}
	c, e := CompileArchivedPhysicalCatalogV3CompoundLab(base, sources)
	if e != nil {
		t.Fatal(e)
	}
	if c.ModelCount() != 23 || !bytes.Equal(c.base.data, base.data) {
		t.Fatal("source coverage/base mutated")
	}
	model, _ := c.Model(22)
	if model.PartCount() != 2 || model.SourceProfile() != ArchivedPhysicalCompiledCompoundIdentityBasis {
		t.Fatal("compound source profile")
	}
	original, e := LoadCGF(sources[3].Path, sources[3].SHA256)
	if e != nil {
		t.Fatal(e)
	}
	view, e := InspectCGFCompiledCompound(original)
	if e != nil {
		t.Fatal(e)
	}
	var evidence [2]CGFCompiledCompoundNodeEvidence
	for row := 0; row < 2; row++ {
		part, e := model.Part(row)
		if e != nil {
			t.Fatal(e)
		}
		got, ok, e := part.CompoundNodeEvidence()
		want, we := view.Node(uint32(row))
		if e != nil || we != nil || !ok || got != want {
			t.Fatal("source compound evidence differs")
		}
		evidence[row] = got
	}
	f, e := os.Create(filepath.Join(out, "models-compound-v3.pack"))
	if e != nil {
		t.Fatal(e)
	}
	_, e = c.WriteTo(f)
	ce := f.Close()
	if e != nil || ce != nil {
		t.Fatal(e, ce)
	}
	raw, e := json.Marshal(evidence)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(out, "compound-node-evidence.json"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	// Keep the original22-model artifact for exact downstream regression without
	// recompiling it in a second producer or mounting any original CGF at runtime.
	if e = os.WriteFile(filepath.Join(out, "models-v3-legacy.pack"), legacy.data, 0600); e != nil {
		t.Fatal(e)
	}
	var legacyEvidence [3]CGFCompiledSimpleNodeEvidence
	for i := range legacyEvidence {
		model, _ := legacy.Model(19 + i)
		ev, ok, e := model.NodeEvidence()
		if e != nil || !ok {
			t.Fatal(e)
		}
		legacyEvidence[i] = ev
	}
	raw, e = json.Marshal(legacyEvidence)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(out, "legacy-node-evidence.json"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	t.Logf("compound catalog models=%d bytes=%d indexBytes=%d sha=%s legacyV3byteexact=true", c.ModelCount(), c.InputBytes(), c.IndexBytes(), c.InputSHA256())
}

func TestArchivedCompoundConsumerWithoutCGF(t *testing.T) {
	path, sha, evidencePath, evidenceSHA := os.Getenv("ZONEGO_COMPOUND_V3_PACK"), os.Getenv("ZONEGO_COMPOUND_V3_PACK_SHA"), os.Getenv("ZONEGO_COMPOUND_V3_EVIDENCE"), os.Getenv("ZONEGO_COMPOUND_V3_EVIDENCE_SHA")
	if path == "" || sha == "" || evidencePath == "" || evidenceSHA == "" {
		t.Skip("explicit compact compound consumer")
	}
	if _, e := os.Stat("/original"); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("original CGF mounted in consumer")
	}
	c, e := LoadArchivedPhysicalCatalogV3(path, sha)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(evidencePath)
	if e != nil || cgfbTestSHA(raw) != evidenceSHA {
		t.Fatal("source evidence digest", e)
	}
	var evidence [2]CGFCompiledCompoundNodeEvidence
	if e = json.Unmarshal(raw, &evidence); e != nil {
		t.Fatal(e)
	}
	model, _ := c.Model(22)
	if c.ModelCount() != 23 || model.PartCount() != 2 || model.SourceProfile() != ArchivedPhysicalCompiledCompoundIdentityBasis || model.NativeEligibility() != PhysicalNativeEligibilityUnknown {
		t.Fatal("source profile/admission")
	}
	for row := 0; row < 2; row++ {
		part, e := model.Part(row)
		if e != nil {
			t.Fatal(e)
		}
		got, ok, e := part.CompoundNodeEvidence()
		if e != nil || !ok || got != evidence[row] {
			t.Fatal("detached Node evidence differs")
		}
	}
	root, _ := model.Part(0)
	child, _ := model.Part(1)
	if root.DataKind() != ArchivedPhysicalConditionalAbsence || child.DataKind() != ArchivedPhysicalEmbedded {
		t.Fatal("scoped root flattened into model absence")
	}
	blob, ok, e := child.Physical(0)
	if e != nil || !ok || blob.InputSHA256() != "b584c1d4594da4b23dc2f3138057203297dbb1a24ebc2bdeb62544c41e65de0c" {
		t.Fatal("native child Box bytes", e)
	}
	if _, _, e = model.Physical(0); e == nil {
		t.Fatal("compound model accepted ambiguous Physical")
	}
	t.Logf("compound runtime CGF mounts=0 models=%d bytes=%d", c.ModelCount(), c.InputBytes())
}

func TestArchivedCompoundIndependentSceneCorpus(t *testing.T) {
	var corpus struct {
		Schema    int `json:"schema_version"`
		Instances int `json:"geometry_instances"`
		Frames    []struct {
			Row      int                      `json:"row"`
			Slot     int                      `json:"slot"`
			DataKind ArchivedPhysicalDataKind `json:"data_kind"`
			PartRow  uint32                   `json:"profile_part_row"`
			NodeID   int32                    `json:"archived_node_id"`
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
				PartRow     uint32                   `json:"profile_part_row"`
				NodeID      int32                    `json:"archived_node_id"`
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
	if e := json.Unmarshal(brushPoseCorpusBytes(t, "ZONEGO_COMPOUND_SCENE_RAY_VECTORS"), &corpus); e != nil {
		t.Fatal(e)
	}
	if corpus.Schema != 1 || corpus.Instances != 93 || len(corpus.Frames) != 93 || len(corpus.Cases) != 7 {
		t.Fatal("compound independent corpus")
	}
	cell, e := LoadCompiledObjectCell(os.Getenv("ZONEGO_BRUSH_PLACEMENT_CELL"), "29582ca10169c83d22cbca1273f17bc8ac10bcd5a4351e7ba32e8d51d352f819")
	if e != nil {
		t.Fatal(e)
	}
	placements, e := IndexCompiledPlacements(cell)
	if e != nil {
		t.Fatal(e)
	}
	catalog, e := LoadArchivedPhysicalCatalogV3(os.Getenv("ZONEGO_COMPOUND_V3_PACK"), os.Getenv("ZONEGO_COMPOUND_V3_PACK_SHA"))
	if e != nil {
		t.Fatal(e)
	}
	plan, e := PlanArchivedPhysicalSceneV3References(placements, catalog)
	if e != nil {
		t.Fatal(e)
	}
	cov := plan.Coverage()
	if cov.Records != 181 || cov.BrushRecords != 116 || cov.DecalRecords != 65 || cov.BrushWithGeometry != 93 || cov.BrushEmbedded != 92 || cov.BrushExternal != 1 || cov.BrushNoGeometryInitial != 23 || cov.BrushMissingModel != 0 || !cov.AllBrushReferencesResolved || cov.AllBrushGeometryPresent {
		t.Fatalf("compound real reference coverage %+v", cov)
	}
	instances, e := NewArchivedPhysicalInstancesV3Lab(plan, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	for _, fixture := range corpus.Frames {
		c, e := instances.Candidate(fixture.Row)
		if e != nil || !c.PoseAvailable || c.NativeEligibility != PhysicalNativeEligibilityUnknown {
			t.Fatal("frame candidate", fixture.Row, e)
		}
		part, e := c.Model.Part(int(fixture.PartRow))
		if e != nil || part.Node().NodeChunk.ID != fixture.NodeID || part.DataKind() != fixture.DataKind {
			t.Fatal("source part identity", fixture.Row, e)
		}
		frame, e := c.PartFrame(int(fixture.PartRow))
		if e != nil {
			t.Fatal(e)
		}
		f := frame.Frame
		words := [13]uint32{math.Float32bits(f.Position.X), math.Float32bits(f.Position.Y), math.Float32bits(f.Position.Z)}
		for i, v := range f.Basis {
			words[3+i] = math.Float32bits(v)
		}
		words[12] = math.Float32bits(f.Scale)
		if words != fixture.Words {
			t.Fatal("compound frame words", fixture.Row, words, fixture.Words)
		}
	}
	for _, fixture := range corpus.Cases {
		value := func(i int) float32 { return math.Float32frombits(fixture.Ray[i]) }
		q := ArchivedSceneRayLabQuery{Ray: PhysicalRayIEEE{Vec3{value(0), value(1), value(2)}, Vec3{value(3), value(4), value(5)}}, LocalControl10: math.Float32frombits(fixture.Control), RecordBudget: 181, LeafBudget: fixture.Leaves}
		at := 0
		p, e := ScanArchivedSceneRayCandidatesV3Lab(instances, q, func(int, ArchivedBrushCandidateV3Lab) (uint8, error) { return fixture.Mask, nil }, func(c ArchivedSceneRayV3LabContact) bool {
			if at >= len(fixture.Contacts) {
				t.Fatal("unexpected contact", fixture.Name)
			}
			expected := fixture.Contacts[at]
			at++
			var leaf [10]uint32
			var fraction float32
			if c.Kind == PhysicalTriMesh {
				leaf = c.Mesh.Leaf.RawOutputWords()
				fraction = c.Mesh.Leaf.DerivedFraction
				if expected.Triangle == nil || c.Mesh.Triangle != *expected.Triangle || c.Mesh.NormalState != expected.NormalState || c.Mesh.MaterialPresent != (expected.Material != nil) || expected.Material != nil && c.Mesh.MaterialRaw != *expected.Material {
					t.Fatal("mesh source", fixture.Name, at)
				}
			} else {
				leaf = c.Box.RawOutputWords()
				fraction = c.Box.DerivedFraction
				if expected.Triangle != nil {
					t.Fatal("Box got a triangle")
				}
			}
			point := [3]uint32{math.Float32bits(c.World.Point.X), math.Float32bits(c.World.Point.Y), math.Float32bits(c.World.Point.Z)}
			normal := [3]uint32{math.Float32bits(c.World.Normal.X), math.Float32bits(c.World.Normal.Y), math.Float32bits(c.World.Normal.Z)}
			if c.RecordRow != expected.Row || c.Slot != expected.Slot || c.ProfilePartRow != expected.PartRow || c.ArchivedNodeID != expected.NodeID || c.Kind != expected.Kind || c.DataKind != expected.DataKind || leaf != expected.Leaf || point != expected.Point || normal != expected.Normal || expected.Fraction != nil && math.Float32bits(fraction) != *expected.Fraction {
				t.Fatal("compound contact words/provenance", fixture.Name, at)
			}
			return true
		})
		if e != nil || !p.Complete || !p.EnumerationComplete || p.RecordsCompleted != 181 || p.GeometryCandidates != 93 || p.MeshInstances != 60 || p.BoxInstances != 33 || p.NoGeometryInitial != 23 || p.Unresolved != 0 || p.SlotsSelected != 97 || p.SlotsAbsent != 4 || p.Decals != 65 || p.LeavesProcessed != fixture.Leaves || p.HitsDelivered != fixture.Count || at != fixture.Count {
			t.Fatal("compound scene progress", fixture.Name, p, e)
		}
		t.Logf("compound query=%s leaves=%d contacts=%d", fixture.Name, p.LeavesProcessed, at)
	}
}
