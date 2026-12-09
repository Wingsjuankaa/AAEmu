package entity

import (
	"encoding/json"
	"math"
	"testing"
)

func TestAISkillGeometrySharedSourceMetadataAndDetachedGetterLab(t *testing.T) {
	p, _ := aiSequencePlanFixtureLab(t)
	for _, row := range []struct {
		id       uint32
		min, max int32
		height   float32
	}{{20276, 10, 20, 5}, {39547, 0, 4, 2}, {39549, 0, 4, 2}, {39552, 0, 11, 5}} {
		d, ok := p.SkillGeometryDefinitionLab(row.id)
		if !ok || d.MinimumRange != row.min || d.MaximumRange != row.max || d.ValidHeightWord != math.Float32bits(row.height) ||
			!d.HeightEdgeToEdge || !d.CheckObstacle || d.CheckTerrain || d.TargetAngle != 360 ||
			d.WeaponRangeSlot != -1 || d.WeaponAngleSlot != -1 || d.FrontAngle != 0 || d.SourceRowSHA256 == [32]byte{} {
			t.Fatal(d, ok)
		}
		d.ValidHeightWord = 0
		d.SourceRowSHA256[0] ^= 0xff
		again, _ := p.SkillGeometryDefinitionLab(row.id)
		if again == d || again.ValidHeightWord != math.Float32bits(row.height) {
			t.Fatal("getter changed shared source storage")
		}
	}
	if _, ok := p.SkillGeometryDefinitionLab(2); ok {
		t.Fatal("base skill was not part of this source metadata cohort")
	}
	var absent *AISequencePlanLab
	if _, ok := absent.SkillGeometryDefinitionLab(20276); ok {
		t.Fatal("nil metadata")
	}
	definitions, err := CompileAISequencePlanLab(0, []AISequenceListDefinitionLab{{UseType: 1, Dice: 100, HealthRange: [2]float64{0, 100}, Skills: []AISequenceSkillDefinitionLab{{SkillType: 20276}}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := definitions.SkillGeometryDefinitionLab(20276); ok {
		t.Fatal("definition-only compile cannot invent source metadata")
	}
}

func TestAISkillGeometryCatalogRejectsMissingNullAndDivergentSourceLab(t *testing.T) {
	_, original := aiSequencePlanFixtureLab(t)
	mutations := []func(map[string]any){
		func(d map[string]any) { d["schema_version"] = 2 },
		func(d map[string]any) { delete(d, "skill_geometry") },
		func(d map[string]any) { d["skill_geometry"] = nil },
		func(d map[string]any) { a := d["skill_geometry"].([]any); d["skill_geometry"] = a[:3] },
		func(d map[string]any) { a := d["skill_geometry"].([]any); a[1] = a[0] },
		func(d map[string]any) { a := d["skill_geometry"].([]any); a[0], a[1] = a[1], a[0] },
		func(d map[string]any) {
			d["skill_geometry"].([]any)[0].(map[string]any)["valid_height_word"] = float64(uint32(0x7fc00000))
		},
		func(d map[string]any) {
			d["skill_geometry"].([]any)[0].(map[string]any)["source_row_sha256"] = "invalid"
		},
		func(d map[string]any) {
			d["skill_geometry"].([]any)[0].(map[string]any)["source_row_sha256"] = "0000000000000000000000000000000000000000000000000000000000000000"
		},
		func(d map[string]any) { d["skill_geometry"].([]any)[0].(map[string]any)["invented"] = false },
		func(d map[string]any) {
			d["provenance"].(map[string]any)["native_geometry_module_sha256"] = "different"
		},
		func(d map[string]any) { d["provenance"].(map[string]any)["native_skill_loader_rva"] = "0x1" },
		func(d map[string]any) { d["provenance"].(map[string]any)["native_skill_copy_rva"] = "0x1" },
	}
	fields := []string{"skill_type", "minimum_range", "maximum_range", "target_angle", "weapon_range_slot", "weapon_angle_slot", "front_angle", "valid_height_word", "height_edge_to_edge", "check_obstacle", "check_terrain"}
	for _, name := range fields {
		field := name
		mutations = append(mutations, func(d map[string]any) { delete(d["skill_geometry"].([]any)[0].(map[string]any), field) },
			func(d map[string]any) { d["skill_geometry"].([]any)[0].(map[string]any)[field] = nil })
	}
	for i, change := range mutations {
		var doc map[string]any
		if err := json.Unmarshal(original, &doc); err != nil {
			t.Fatal(err)
		}
		change(doc)
		bad, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = LoadAISequencePlanLab(bad); err == nil {
			t.Fatalf("invalid geometry source accepted, mutation%d", i)
		}
	}
}
