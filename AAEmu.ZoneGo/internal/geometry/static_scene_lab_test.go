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

func loadStaticFixture(t *testing.T, fixture map[string]any, parts int, masks ...uint32) (*CompiledStaticSceneLab, error) {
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
	var mask uint32
	if len(masks) != 0 {
		mask = masks[0]
	}
	return LoadCompiledStaticSceneLab(path, StaticSceneSpecLab{SHA256: hex.EncodeToString(digest[:]), Records: len(fixture["records"].([]any)), Parts: parts,
		WorldMin: Vec2{0, 0}, WorldMax: Vec2{10, 10}, QueryEntityMask: mask})
}

func staticMotionFixture() map[string]any {
	d := staticFixture()
	d["schema"] = "aa10-compiled-static-motion-enclosure-v2"
	d["query_entity_mask"] = StaticMotionEntityMaskLab
	d["activation_profile"] = "aa10-initial-water2-road13-v1"
	rows := d["records"].([]any)
	rows[0].(map[string]any)["record_row"] = 0
	rows[1].(map[string]any)["record_row"] = 1
	d["records"] = append(rows,
		map[string]any{"record_row": 2, "kind": 9, "key": "original-decal-reference", "status": "RenderDecalOutsideCompiledCollisionProfile"},
		map[string]any{"record_row": 3, "kind": 11, "key": "original-water2-reference", "status": "PhysicalAreaExcludedByMotionEntityMask", "excluded_physical_class": 5, "volume_type": 2},
		map[string]any{"record_row": 4, "kind": 13, "key": "original-road13-reference", "status": "NoArchivedRoadCollision_FreshCompiledProfile"})
	d["source_records"] = 5
	return d
}

func TestCompiledStaticMotionSourceBindsExclusionsToExactQueryChannel(t *testing.T) {
	scene, err := loadStaticFixture(t, staticMotionFixture(), 1, StaticMotionEntityMaskLab)
	if err != nil {
		t.Fatal(err)
	}
	id, from, to := scene.Identity(), (Vec2{1, 1}), (Vec2{9, 1})
	if scene.SeparateSegment(id, from, to, .5) != StaticSeparationUnknownLab {
		t.Fatal("channel-qualified exclusions escaped through the unqualified API")
	}
	for _, mask := range []uint32{0, StaticMotionEntityMaskLab | 1<<5, StaticMotionEntityMaskLab ^ 1} {
		if scene.SeparateSegmentForQueryLab(id, from, to, .5, mask) != StaticSeparationUnknownLab {
			t.Fatalf("unqualified mask%x became clearance", mask)
		}
	}
	if scene.SeparateSegmentForQueryLab(id, from, to, .5, StaticMotionEntityMaskLab) != StaticEnclosuresSeparatedLab ||
		scene.SeparateSegmentForQueryLab(id, to, from, .5, StaticMotionEntityMaskLab) != StaticEnclosuresSeparatedLab {
		t.Fatal("qualified forward/reverse source separation failed")
	}
	if scene.SeparateSegmentForQueryLab(id, Vec2{1, 5.5}, Vec2{9, 5.5}, .5, StaticMotionEntityMaskLab) != StaticEnclosureOverlapLab {
		t.Fatal("query class exclusion also removed an unrelated compiled part")
	}
	if _, err := loadStaticFixture(t, staticMotionFixture(), 1); err == nil {
		t.Fatal("v2 source installed without an explicit caller query channel")
	}
	legacy, err := loadStaticFixture(t, staticFixture(), 1)
	if err != nil || legacy.SeparateSegmentForQueryLab(legacy.Identity(), from, to, .5, StaticMotionEntityMaskLab) != StaticEnclosuresSeparatedLab {
		t.Fatal("legacy all-part enclosure source no longer supports its motion caller", err)
	}
}

func TestCompiledStaticMotionSourceRejectsUnqualifiedReferencesAndMissingRows(t *testing.T) {
	changes := []func(map[string]any){
		func(d map[string]any) { d["activation_profile"] = "arbitrary-world" },
		func(d map[string]any) { d["query_entity_mask"] = StaticMotionEntityMaskLab | 1<<5 },
		func(d map[string]any) { d["records"].([]any)[3].(map[string]any)["excluded_physical_class"] = 4 },
		func(d map[string]any) { d["records"].([]any)[3].(map[string]any)["volume_type"] = 1 },
		func(d map[string]any) { d["records"].([]any)[3].(map[string]any)["status"] = "NoGeometry" },
		func(d map[string]any) { d["records"].([]any)[3].(map[string]any)["record_row"] = 4 },
		func(d map[string]any) {
			d["records"].([]any)[4].(map[string]any)["status"] = "unknown_deferred_consumer"
		},
		func(d map[string]any) { d["records"].([]any)[4].(map[string]any)["kind"] = 14 },
		func(d map[string]any) { d["records"].([]any)[2].(map[string]any)["status"] = "unknown" },
		func(d map[string]any) { d["records"].([]any)[0].(map[string]any)["excluded_physical_class"] = 5 },
		func(d map[string]any) { d["records"] = d["records"].([]any)[:4] },
		func(d map[string]any) {
			rows := d["records"].([]any)
			rows[3].(map[string]any)["parts"] = rows[0].(map[string]any)["parts"]
		},
	}
	for index, change := range changes {
		d := staticMotionFixture()
		change(d)
		if scene, err := loadStaticFixture(t, d, 1, StaticMotionEntityMaskLab); err == nil || scene != nil {
			t.Fatalf("unqualified motion source%d published", index)
		}
	}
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

func TestCompiledStaticMotionRiver3RequiresExactFreshProfileContourAndQueryMask(t *testing.T) {
	fixture := func() map[string]any {
		d := staticMotionFixture()
		d["activation_profile"] = "aa10-initial-water2-river3-road13-v1"
		row := d["records"].([]any)[3].(map[string]any)
		row["status"] = "NoArchivedRiverPhysicsContour_FreshCompiledProfile"
		row["excluded_physical_class"] = 0
		row["volume_type"] = 3
		row["primary_points"] = 4
		row["archived_physics_points"] = 0
		return d
	}
	for _, count := range []int{0, 138, 214} {
		d := fixture()
		r := d["records"].([]any)[3].(map[string]any)
		if count > 0 {
			r["status"] = "PhysicalAreaExcludedByMotionEntityMask"
			r["excluded_physical_class"] = 5
			r["archived_physics_points"] = count
		}
		scene, err := loadStaticFixture(t, d, 1, StaticMotionEntityMaskLab)
		if err != nil {
			t.Fatal("qualified river source", count, err)
		}
		if scene.SeparateSegmentForQueryLab(scene.Identity(), Vec2{1, 1}, Vec2{9, 1}, .5, StaticMotionEntityMaskLab) != StaticEnclosuresSeparatedLab || scene.SeparateSegmentForQueryLab(scene.Identity(), Vec2{1, 5.5}, Vec2{9, 5.5}, .5, StaticMotionEntityMaskLab) != StaticEnclosureOverlapLab {
			t.Fatal("river handling changed actual compiled obstacle")
		}
		if scene.SeparateSegmentForQueryLab(scene.Identity(), Vec2{1, 1}, Vec2{9, 1}, .5, StaticMotionEntityMaskLab|1<<5) != StaticSeparationUnknownLab {
			t.Fatal("river exclusion escaped its query channel")
		}
	}
	changes := []func(map[string]any, map[string]any){
		func(d, r map[string]any) { d["activation_profile"] = "aa10-initial-water2-road13-v1" },
		func(d, r map[string]any) { delete(r, "primary_points") }, func(d, r map[string]any) { delete(r, "archived_physics_points") },
		func(d, r map[string]any) { r["primary_points"] = 3 }, func(d, r map[string]any) { r["archived_physics_points"] = 4 },
		func(d, r map[string]any) { r["volume_type"] = 1 }, func(d, r map[string]any) { r["status"] = "NoGeometry" },
		func(d, r map[string]any) {
			r["status"] = "PhysicalAreaExcludedByMotionEntityMask"
			r["excluded_physical_class"] = 5
			r["archived_physics_points"] = 3
		},
		func(d, r map[string]any) {
			r["status"] = "PhysicalAreaExcludedByMotionEntityMask"
			r["excluded_physical_class"] = 5
			r["archived_physics_points"] = 139
		},
		func(d, r map[string]any) {
			r["status"] = "PhysicalAreaExcludedByMotionEntityMask"
			r["excluded_physical_class"] = 5
			r["archived_physics_points"] = 4098
		},
	}
	for i, change := range changes {
		d := fixture()
		change(d, d["records"].([]any)[3].(map[string]any))
		if _, err := loadStaticFixture(t, d, 1, StaticMotionEntityMaskLab); err == nil {
			t.Fatal("unsupported river source became clearance", i)
		}
	}
}

func indexedStaticFixture() map[string]any {
	d := staticMotionFixture()
	part := d["records"].([]any)[0].(map[string]any)["parts"].([]any)[0].(map[string]any)
	part["indexed_triangles"] = &staticIndexedTrianglesLab{
		Profile: "aa10-all-mapped-triangle-enclosures-rne-v1", BlobSHA: "7964c7e83712f260b54c0901f72fe1c222ce8ffd2f46adef29bb8f554e7bc52c", Count: 2,
		Bits: [][][]uint32{
			{{math.Float32bits(5), math.Float32bits(5.1)}, {math.Float32bits(5), math.Float32bits(6)}, {0, math.Float32bits(10)}},
			{{math.Float32bits(5.9), math.Float32bits(6)}, {math.Float32bits(5), math.Float32bits(6)}, {0, math.Float32bits(10)}},
		},
	}
	return d
}

func TestCompiledStaticIndexedTrianglesKeepEveryFaceAndBroadPart(t *testing.T) {
	scene, err := loadStaticFixture(t, indexedStaticFixture(), 1, StaticMotionEntityMaskLab)
	if err != nil {
		t.Fatal(err)
	}
	query := func(x, radius float32) StaticSeparationLab {
		a, b := Vec2{x, 1}, Vec2{x, 9}
		forward := scene.SeparateSegmentForQueryLab(scene.Identity(), a, b, radius, StaticMotionEntityMaskLab)
		if reverse := scene.SeparateSegmentForQueryLab(scene.Identity(), b, a, radius, StaticMotionEntityMaskLab); reverse != forward {
			t.Fatal("indexed separation changed with direction")
		}
		return forward
	}
	if query(5.5, .1) != StaticEnclosuresSeparatedLab || query(5.05, .1) != StaticEnclosureOverlapLab || query(5.95, .1) != StaticEnclosureOverlapLab || query(5.5, .5) != StaticEnclosureOverlapLab {
		t.Fatal("indexed faces lost collision or radius inflation")
	}
	if !scene.ContainsSourcePartLab(0, 20, 22, 21, 0) || len(scene.parts) != 1 {
		t.Fatal("indexed refinement removed original binding")
	}
	for _, mutate := range []func(*staticIndexedTrianglesLab){
		func(p *staticIndexedTrianglesLab) { p.Count++ },
		func(p *staticIndexedTrianglesLab) { p.Bits = p.Bits[:1] },
		func(p *staticIndexedTrianglesLab) { p.Count, p.Bits = 0, nil },
		func(p *staticIndexedTrianglesLab) { p.Profile = "unknown" },
		func(p *staticIndexedTrianglesLab) { p.BlobSHA = "unchecked" },
		func(p *staticIndexedTrianglesLab) { p.Bits[0][0][0] = math.Float32bits(4) },
		func(p *staticIndexedTrianglesLab) { p.Bits[0][2][1] = math.Float32bits(11) },
		func(p *staticIndexedTrianglesLab) { p.Bits[0][0][0] = 0x7fc00000 },
		func(p *staticIndexedTrianglesLab) { p.Bits[0] = p.Bits[0][:2] },
	} {
		d := indexedStaticFixture()
		p := d["records"].([]any)[0].(map[string]any)["parts"].([]any)[0].(map[string]any)["indexed_triangles"].(*staticIndexedTrianglesLab)
		mutate(p)
		if _, e := loadStaticFixture(t, d, 1, StaticMotionEntityMaskLab); e == nil {
			t.Fatal("malformed indexed source accepted")
		}
	}
}
