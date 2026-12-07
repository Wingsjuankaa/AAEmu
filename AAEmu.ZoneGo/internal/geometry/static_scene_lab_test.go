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

func staticFixture() map[string]any {
	return map[string]any{
		"schema": "aa10-cell015014-route-static-enclosure-admission-v1", "source_records": 2,
		"model_errors": map[string]any{}, "conditional_terrain_records": 0, "unknown_records": 0,
		"radius_RNE32_bits": math.Float32bits(1), "additional_XY_margin_m": .01,
		"records": []any{
			map[string]any{"record_row": 1, "kind": 1, "key": "source-box", "status": "Bounded_CompiledArchive_RNE_Profile",
				"all_helpers_and_slots_retained": true, "parts": []any{map[string]any{
					"physical_id": 20, "node_id": 22, "mesh_id": 21, "slot": 0,
					"enclosure": []float64{5, 5, 0, 6, 6, 10},
					"interval_bits": [][]uint32{{math.Float32bits(5), math.Float32bits(6)},
						{math.Float32bits(5), math.Float32bits(6)}, {0, math.Float32bits(10)}},
				}}},
			map[string]any{"record_row": 2, "kind": 2, "key": "source-no-streams",
				"status": "NoArchivedPhysicalShapes_ConditionalKnownProducerAbsence", "parts": []any{}},
		},
	}
}

func loadStaticFixture(t *testing.T, fixture map[string]any, parts int) (*CompiledStaticSceneLab, error) {
	t.Helper()
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "scene.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	return LoadCompiledStaticSceneLab(path, StaticSceneSpecLab{SHA256: hex.EncodeToString(digest[:]), Records: 2, Parts: parts,
		WorldMin: Vec2{0, 0}, WorldMax: Vec2{10, 10}})
}

func TestCompiledStaticSceneUsesAllEnclosuresAndRejectsUnknownScope(t *testing.T) {
	scene, err := loadStaticFixture(t, staticFixture(), 1)
	if err != nil {
		t.Fatal(err)
	}
	identity := scene.Identity()
	for _, query := range []struct {
		from, to Vec2
		radius   float32
		want     StaticSeparationLab
	}{
		{Vec2{1, 1}, Vec2{9, 1}, .5, StaticEnclosuresSeparatedLab},
		{Vec2{1, 5.5}, Vec2{9, 5.5}, .5, StaticEnclosureOverlapLab},
		{Vec2{4.5, 5.5}, Vec2{4.5, 5.5}, .5, StaticEnclosureOverlapLab},
		{Vec2{0, 1}, Vec2{9, 1}, .5, StaticSeparationUnknownLab},
		{Vec2{1, 1}, Vec2{9, 1}, 1.1, StaticSeparationUnknownLab},
		{Vec2{1, 1}, Vec2{9, 1}, float32(math.NaN()), StaticSeparationUnknownLab},
	} {
		if got := scene.SeparateSegment(identity, query.from, query.to, query.radius); got != query.want {
			t.Fatalf("query %+v = %v", query, got)
		}
		if got := scene.SeparateSegment(identity, query.to, query.from, query.radius); got != query.want {
			t.Fatalf("return query %+v = %v", query, got)
		}
	}
	changed := identity
	changed[0]++
	if scene.SeparateSegment(changed, Vec2{1, 1}, Vec2{9, 1}, .5) != StaticSeparationUnknownLab {
		t.Fatal("reused geometry under another scene identity")
	}
	var absent *CompiledStaticSceneLab
	if absent.SeparateSegment(identity, Vec2{1, 1}, Vec2{9, 1}, .5) != StaticSeparationUnknownLab {
		t.Fatal("missing scene became empty clearance")
	}
}

func TestCompiledStaticSceneRejectsIncompletePartsAndUnprovedIntervals(t *testing.T) {
	changes := []func(map[string]any){
		func(d map[string]any) { d["schema"] = "other" },
		func(d map[string]any) { d["source_records"] = 1 },
		func(d map[string]any) { d["unknown_records"] = 1 },
		func(d map[string]any) { d["conditional_terrain_records"] = 1 },
		func(d map[string]any) { d["model_errors"] = map[string]any{"one": "unresolved"} },
		func(d map[string]any) { d["radius_RNE32_bits"] = math.Float32bits(float32(math.Inf(1))) },
		func(d map[string]any) { d["additional_XY_margin_m"] = 0 },
		func(d map[string]any) {
			d["records"].([]any)[0].(map[string]any)["all_helpers_and_slots_retained"] = false
		},
		func(d map[string]any) { d["records"].([]any)[1].(map[string]any)["status"] = "unknown" },
		func(d map[string]any) { d["records"].([]any)[1].(map[string]any)["record_row"] = 1 },
		func(d map[string]any) {
			part := d["records"].([]any)[0].(map[string]any)["parts"].([]any)[0].(map[string]any)
			part["enclosure"].([]float64)[0] = 4
		},
		func(d map[string]any) {
			part := d["records"].([]any)[0].(map[string]any)["parts"].([]any)[0].(map[string]any)
			part["interval_bits"].([][]uint32)[0][0] = math.Float32bits(7)
		},
	}
	for i, change := range changes {
		fixture := staticFixture()
		change(fixture)
		if scene, err := loadStaticFixture(t, fixture, 1); err == nil || scene != nil {
			t.Fatalf("unproved fixture %d accepted", i)
		}
	}
	fixture := staticFixture()
	row := fixture["records"].([]any)[0].(map[string]any)
	part := row["parts"].([]any)[0]
	row["parts"] = []any{part, part}
	if _, err := loadStaticFixture(t, fixture, 2); err == nil {
		t.Fatal("duplicate binding can replace another part")
	}
}
