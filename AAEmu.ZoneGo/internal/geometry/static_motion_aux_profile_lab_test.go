package geometry

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func auxiliarySourceFixtureLab(t *testing.T) (map[string]any, StaticSceneSpecLab) {
	t.Helper()
	part := func(id, node, mesh, slot uint32, lo, hi float32) map[string]any {
		return map[string]any{"physical_id": id, "node_id": node, "mesh_id": mesh, "slot": slot,
			"enclosure": []float32{lo, lo, 0, hi, hi, 1}, "interval_bits": [][]uint32{{math.Float32bits(lo), math.Float32bits(hi)}, {math.Float32bits(lo), math.Float32bits(hi)}, {0, math.Float32bits(1)}}}
	}
	trunk := part(40, 42, 41, 0, 5, 6)
	auxiliary := part(69, 71, 70, 1, -1, 1)
	auxiliary["native_auxiliary_add_geometry_flags"] = []uint32{0x8000, 0x200000, 0x202000, 0x300000, 0x302000}
	doc := map[string]any{"schema": "aa10-compiled-static-motion-enclosure-v3", "source_records": 1, "query_entity_mask": StaticMotionEntityMaskLab,
		"activation_profile": "aa10-initial-water2-road13-v1", "part_selection_profile": StaticMotionAuxiliaryProfileLab,
		"auxiliary_cgf_SHA256": StaticMotionAuxiliaryCGFSHA256Lab, "records": []any{map[string]any{"record_row": 0, "kind": 2, "key": staticMotionAuxiliaryKeyLab,
			"status": "Bounded_CompiledArchive_RNE_Profile", "all_helpers_and_slots_retained": true, "parts": []any{trunk, auxiliary}}},
		"model_errors": map[string]any{}, "conditional_terrain_records": 0, "unknown_records": 0, "radius_RNE32_bits": math.Float32bits(1), "additional_XY_margin_m": .01}
	return doc, StaticSceneSpecLab{Records: 1, Parts: 2, WorldMin: Vec2{-10, -10}, WorldMax: Vec2{10, 10}, QueryEntityMask: StaticMotionEntityMaskLab, PartSelectionProfile: StaticMotionAuxiliaryProfileLab}
}
func loadAuxiliaryFixtureLab(t *testing.T, doc map[string]any, spec StaticSceneSpecLab) (*CompiledStaticSceneLab, error) {
	t.Helper()
	b, e := json.Marshal(doc)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "source.json")
	if e = os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(b)
	spec.SHA256 = hex.EncodeToString(sum[:])
	return LoadCompiledStaticSceneLab(p, spec)
}
func TestStaticAuxiliaryQueryRetainsRawBindingsAndNormalObstacleLab(t *testing.T) {
	doc, spec := auxiliarySourceFixtureLab(t)
	scene, e := loadAuxiliaryFixtureLab(t, doc, spec)
	if e != nil {
		t.Fatal(e)
	}
	if len(scene.parts) != 2 || !scene.ContainsSourcePartLab(0, 69, 71, 70, 1) || !scene.ContainsSourcePartLab(0, 40, 42, 41, 0) {
		t.Fatal("raw parts lost")
	}
	if scene.SeparateSegmentForQueryLab(scene.Identity(), Vec2{-.5, 0}, Vec2{.5, 0}, .1, StaticMotionEntityMaskLab) != StaticEnclosuresSeparatedLab {
		t.Fatal("qualified query selected auxiliary")
	}
	if scene.SeparateSegmentForQueryLab(scene.Identity(), Vec2{5, 5}, Vec2{6, 6}, .1, StaticMotionEntityMaskLab) != StaticEnclosureOverlapLab {
		t.Fatal("normal part was cleared")
	}
	if scene.SeparateSegment(scene.Identity(), Vec2{-.5, 0}, Vec2{.5, 0}, .1) != StaticSeparationUnknownLab {
		t.Fatal("unqualified query accepted")
	}
	// The unchanged v2 profile retains the same auxiliary as a conservative hit.
	delete(doc, "part_selection_profile")
	delete(doc, "auxiliary_cgf_SHA256")
	doc["schema"] = "aa10-compiled-static-motion-enclosure-v2"
	row := doc["records"].([]any)[0].(map[string]any)
	parts := row["parts"].([]any)
	delete(parts[1].(map[string]any), "native_auxiliary_add_geometry_flags")
	spec.PartSelectionProfile = ""
	old, e := loadAuxiliaryFixtureLab(t, doc, spec)
	if e != nil || old.SeparateSegmentForQueryLab(old.Identity(), Vec2{-.5, 0}, Vec2{.5, 0}, .1, StaticMotionEntityMaskLab) != StaticEnclosureOverlapLab {
		t.Fatal("legacy behavior changed", e)
	}
}
func TestStaticAuxiliaryQueryRejectsForgedOrMixedProfileLab(t *testing.T) {
	for _, change := range []func(map[string]any, *StaticSceneSpecLab){
		func(d map[string]any, s *StaticSceneSpecLab) { s.PartSelectionProfile = "" },
		func(d map[string]any, s *StaticSceneSpecLab) { d["auxiliary_cgf_SHA256"] = "bad" },
		func(d map[string]any, s *StaticSceneSpecLab) {
			d["schema"] = "aa10-compiled-static-motion-enclosure-v2"
		},
		func(d map[string]any, s *StaticSceneSpecLab) { d["part_selection_profile"] = "unknown" },
		func(d map[string]any, s *StaticSceneSpecLab) { s.QueryEntityMask = 1 },
		func(d map[string]any, s *StaticSceneSpecLab) { d["records"].([]any)[0].(map[string]any)["kind"] = 1 },
		func(d map[string]any, s *StaticSceneSpecLab) {
			d["records"].([]any)[0].(map[string]any)["key"] = "some-other-model"
		},
		func(d map[string]any, s *StaticSceneSpecLab) {
			p := d["records"].([]any)[0].(map[string]any)["parts"].([]any)[1].(map[string]any)
			p["slot"] = 0
		},
		func(d map[string]any, s *StaticSceneSpecLab) {
			p := d["records"].([]any)[0].(map[string]any)["parts"].([]any)[1].(map[string]any)
			p["node_id"] = 72
		},
		func(d map[string]any, s *StaticSceneSpecLab) {
			p := d["records"].([]any)[0].(map[string]any)["parts"].([]any)[1].(map[string]any)
			p["native_auxiliary_add_geometry_flags"] = []uint32{1, 0x200000, 0x202000, 0x300000, 0x302000}
		},
		func(d map[string]any, s *StaticSceneSpecLab) {
			p := d["records"].([]any)[0].(map[string]any)["parts"].([]any)[1].(map[string]any)
			p["native_auxiliary_add_geometry_flags"] = []uint32{}
		},
	} {
		doc, spec := auxiliarySourceFixtureLab(t)
		change(doc, &spec)
		if scene, e := loadAuxiliaryFixtureLab(t, doc, spec); e == nil || scene != nil {
			t.Fatal("unqualified skip admitted", e)
		}
	}
}
