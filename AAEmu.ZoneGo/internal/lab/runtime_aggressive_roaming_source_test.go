package lab

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

// Reuses the production placement, content, ground and static readers. This
// source proof grants no live acquisition, actor or World combat acceptance.
func TestRuntimeAggressiveRoaming1598OriginalGroundSourceLab(t *testing.T) {
	path := os.Getenv("ZONEGO_AGGRESSIVE_ROAMING_INPUTS")
	if path == "" {
		t.Skip("explicit original aggressive source inputs required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		Schema     string                            `json:"schema"`
		Owner      int32                             `json:"owner_zone_id"`
		Origin     [2]float32                        `json:"zone_origin"`
		Block      [2]int                            `json:"path_block"`
		Cell       [2]int                            `json:"terrain_cell"`
		Spawn      entity.Spawn                      `json:"spawn"`
		StaticSpec geometry.StaticSceneSpecLab       `json:"static_spec"`
		Files      map[string]entity.NavigationAsset `json:"files"`
	}
	if err := json.Unmarshal(data, &input); err != nil {
		t.Fatal(err)
	}
	spawn := input.Spawn
	if input.Schema != "source-qualified-aggressive-solo-roaming-scene-v1" || input.Owner != 149 ||
		input.Origin != [2]float32{11264, 9216} || input.Block != [2]int{50, 45} || input.Cell != [2]int{12, 11} ||
		spawn.TemplateID != 1598 || (spawn.SpawnerID != 36553 && spawn.SpawnerID != 36554) || spawn.SpawnerType != 1574 ||
		spawn.Member != 0 || spawn.Part != 0 || spawn.Table != 0 {
		t.Fatal("different original representative")
	}
	source := input.Files["placements"]
	placements, err := placement.Load(source.Path, source.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	p, found := placements.Find(spawn.SpawnerID)
	if !found || p.SpawnerType != spawn.SpawnerType || p.Area || p.PointCount != 1 || p.TriangleCount != 0 || p.PathCount != 0 || p.HasRoamingArea {
		t.Fatal("ordinary original singleton required")
	}
	point, found := placements.Point(int(p.PointStart))
	if !found || point.Position != (placement.Vec3{X: spawn.X, Y: spawn.Y, Z: spawn.Z}) || point.Heading != spawn.Heading {
		t.Fatal("descriptor differs from original parsed point")
	}
	cat, err := catalog.Load(os.Getenv("ZONEGO_GUARD_CATALOG"), "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(cat)
	if err != nil {
		t.Fatal(err)
	}
	definitions, err := content.LoadSharedSoloRoamingSourceLab(input.Files["definition"])
	if err != nil || !definitions.Aggressive() || definitions.BasicMaxRange() != 4 {
		t.Fatal("qualified aggressive armed definitions", err)
	}
	if err := content.ValidateSharedSoloRoamingSpawnLab(spawn, definitions); err != nil {
		t.Fatal(err)
	}
	idle := [3]float32{input.Origin[0] + spawn.X, input.Origin[1] + spawn.Y, spawn.Z}
	nav := &entity.NavigationConfig{NetMission: input.Files["net"], Vertices: input.Files["vertices"], Terrain: input.Files["terrain"], Models: entity.NavigationAsset{Path: os.Getenv("ZONEGO_MOVEMENT_CATALOG"), SHA256: "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61"}, Block: input.Block, Cell: input.Cell, Goals: []entity.NavigationGoal{{SpawnerID: spawn.SpawnerID, X: idle[0], Y: idle[1]}}}
	motion := entity.LabMotion{Navigation: nav}
	if err := motion.PrepareNavigation(content); err != nil {
		t.Fatal(err)
	}
	if err := nav.ValidateSpawns([]entity.Spawn{spawn}); err != nil {
		t.Fatal(err)
	}
	scene, err := geometry.LoadCompiledStaticSceneLab(input.Files["static"].Path, input.StaticSpec)
	if err != nil {
		t.Fatal(err)
	}
	planner, err := nav.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	request := entity.GroundRouteRequestLab{UnitID: 1, SpawnerID: spawn.SpawnerID, TemplateID: spawn.TemplateID, ModelID: 10, Scale: spawn.Scale, Stance: 1, WorldStart: idle, MaxDistance: 100, StaticScene: scene}
	var reports []any
	accepted, physicalRejected := 0, 0
	for _, x := range []float64{.1, .25, .5, .75, .9} {
		for _, y := range []float64{.1, .25, .5, .75, .9} {
			draws := [2]float64{x, y}
			candidate, err := planner.PlanOriginalGroundRoamingLab(request, idle, [2]float64{1, 6}, draws)
			if err != nil {
				unfiltered := request
				unfiltered.StaticScene = nil
				_, noStaticErr := planner.PlanOriginalGroundRoamingLab(unfiltered, idle, [2]float64{1, 6}, draws)
				if noStaticErr == nil {
					physicalRejected++
				}
				reports = append(reports, map[string]any{"draws": draws, "rejected": err.Error(), "navigation_without_static_passed": noStaticErr == nil})
				continue
			}
			accepted++
			reports = append(reports, map[string]any{"draws": draws, "evidence": candidate.Route.Evidence()})
		}
	}
	witness := map[string]any{"schema": "source1598-original-roaming-ground-routes-v1", "spawn": spawn, "idle": idle, "accepted": accepted, "physical_rejected": physicalRejected, "reports": reports, "actually_simulated_actors": 0, "world_execution_claimed": false, "gameplay_ready": false, "native_RNG_replay": false}
	if output := os.Getenv("ZONEGO_AGGRESSIVE_ROAMING_RESULT"); output != "" {
		raw, err := json.Marshal(witness)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(output, append(raw, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if spawn.SpawnerID == 36553 {
		// Retain the measured negative: the current conservative silo enclosure
		// overlaps this original start. This is not a Native-unwalkable claim.
		if accepted != 0 || physicalRejected == 0 {
			t.Fatal("retained silo enclosure no longer rejects the negative start", accepted, physicalRejected)
		}
	} else if accepted == 0 {
		t.Fatal("original representative has no qualified roaming draw; retain rejection diagnostics")
	}
	t.Logf("original1598 source routes: %d accepted, %d additionally rejected by retained static geometry; no actors", accepted, physicalRejected)
}

func TestAggressiveRoamingCannotUsePassiveScenePolicyLab(t *testing.T) {
	for _, policy := range []string{runtimeRoaming3497Policy, runtimeReactiveRoaming3497Policy} {
		config := &RuntimeSceneConfig{Policy: policy, Roaming: &RuntimeSceneRoamingConfig{IdleSource: entity.NavigationAsset{SHA256: entity.SharedAggressiveSoloRoamingSourceSHA256Lab}}}
		if err := prepareRuntimeRoaming3497(config, nil, nil); err == nil {
			t.Fatal("aggressive source gained passive scene permission", policy)
		}
	}
}
