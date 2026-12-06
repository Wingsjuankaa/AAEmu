package entity

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

func populationScene(t *testing.T, raw string) *placement.Scene {
	t.Helper()
	p := filepath.Join(t.TempDir(), "npc_spawners.g")
	if err := os.WriteFile(p, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(raw))
	s, err := placement.Load(p, hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func pointPlacement(id, template int) string {
	return fmt.Sprintf("spawner\n    spawnerId %d\n    spawnAreaType point\n    spawnerType %d\n    points\n        point\n            pos ( x 1.25, y -2.5, z 30 )\n            zRot -0.5\n        point\n            pos ( x 9.5, y 4.25, z -1 )\n            zRot 0.25\n", id, template)
}
func TestPopulationReportsEveryPlacementWithoutGuessingUnsupportedActors(t *testing.T) {
	raw, err := os.ReadFile("testdata/population.zgpack")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	pack, err := catalog.Load("testdata/population.zgpack", hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	content, err := NewContent(pack)
	if err != nil {
		t.Fatal(err)
	}
	text := ""
	for i := 1; i <= 20; i++ {
		text += pointPlacement(i, i)
	}
	// Polygon vertices must remain geometry, not additional requests.
	text += "spawner\n    spawnerId 21\n    spawnAreaType area\n    spawnerType 1\n    points\n        point\n            pos ( x 0, y 0, z 1 )\n            zRot 0\n    triInfos\n        triInfo\n            v1 ( x 0, y 0, z 1 )\n            v2 ( x 2, y 0, z 1 )\n            v3 ( x 0, y 2, z 1 )\n            areaRate 1\n"
	scene := populationScene(t, text)
	plan := content.PlanOrdinaryPopulation(scene, 179)
	want := []string{"eligible", "invalid_activation_field", "activation_signal_pending", "invalid_time_field", "timed_lifecycle_pending", "missing_member", "weighted_members_pending", "invalid_member_type", "group_bindings_pending", "unknown_member_type", "nonpositive_or_missing_weight", "invalid_population_field", "population_indices_pending", "invalid_npc_identity", "missing_npc_template", "invalid_npc_scale", "eligible", "timed_lifecycle_pending", "population_indices_pending", "missing_spawner_template", "area_placement_pending"}
	if len(plan.Decisions) != len(want) || plan.Summary.Placements != 21 || plan.Summary.SourcePoints != 41 || plan.Summary.SourceTriangles != 1 || plan.Summary.PointPlacements != 20 || plan.Summary.AreaPlacements != 1 || plan.Summary.Eligible != 2 || plan.Summary.Excluded != 19 || len(plan.Spawns) != 2 {
		t.Fatalf("coverage %+v", plan.Summary)
	}
	total := 0
	for _, n := range plan.Summary.Reasons {
		total += n
	}
	if total != 21 || plan.Summary.Actors != 2 || plan.Summary.PopulationUnits != 2 {
		t.Fatal("placement lost from decision ledger")
	}
	for i, reason := range want {
		if d := plan.Decisions[i]; d.SpawnerID != uint32(i+1) || d.Reason != reason {
			t.Fatalf("decision %d: %+v want %s", i, d, reason)
		}
	}
	for _, s := range plan.Spawns {
		if s.TemplateID != 700 || s.Scale != 1.25 || s.Member != 0 || s.Part != 0 || s.Table != 0 || s.GroupID != 0 || s.GroupType != 0 || s.GroupMember != 0 {
			t.Fatal("guessed actor identity", s)
		}
		if !((s.X == 1.25 && s.Y == -2.5 && s.Z == 30 && s.Heading == -.5) || (s.X == 9.5 && s.Y == 4.25 && s.Z == -1 && s.Heading == .25)) {
			t.Fatal("invented candidate", s)
		}
	}
	if replay := content.PlanOrdinaryPopulation(scene, 179); !reflect.DeepEqual(plan, replay) {
		t.Fatal("same seed changed plan")
	}
	plan.Spawns[0].X = 999
	plan.Summary.Reasons["eligible"] = 999
	plan.Decisions[0].Reason = "changed"
	if fresh := content.PlanOrdinaryPopulation(scene, 179); fresh.Spawns[0].X == 999 || fresh.Summary.Reasons["eligible"] != 2 || fresh.Decisions[0].Reason != "eligible" {
		t.Fatal("mutable plan polluted shared inputs")
	}
	// Other seeds can select the second source point without multiplying actors.
	seen := map[float32]bool{}
	for seed := uint64(0); seed < 64; seed++ {
		p := content.PlanOrdinaryPopulation(scene, seed)
		if len(p.Spawns) != 2 {
			t.Fatal("candidate count became population")
		}
		seen[p.Spawns[0].X] = true
	}
	if len(seen) != 2 {
		t.Fatal("candidate selection is fixed to first point")
	}
}
