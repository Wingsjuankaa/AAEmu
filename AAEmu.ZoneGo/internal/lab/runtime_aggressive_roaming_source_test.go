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
	var neighborWitness map[string]any
	if spawn.SpawnerID == 36554 {
		seed := uint32(1)
		config := &RuntimeSceneConfig{Policy: runtimeAggressiveRoamingPolicy, Navigation: nav, StaticSource: input.Files["static"], StaticSpec: input.StaticSpec, BasicSkillID: 2, BasicMaxRange: 4, MaxRouteDistance: 100, Roaming: &RuntimeSceneRoamingConfig{IdleSource: input.Files["definition"], LuaSeed: &seed, CrySeed: &seed}}
		zones := []RuntimeAssignment{{RuntimeMapping: RuntimeMapping{ZoneID: 149, SpatialZoneID: 149}, Capacity: 2, Spawns: []entity.Spawn{spawn}}}
		if err := prepareRuntimeSceneGroup(&RuntimeConfig{Profile: ZoneSceneProfile, Scene: config, Zones: zones}, content); err != nil {
			t.Fatal("actual aggressive preflight", err)
		}
		bad := zones[0]
		bad.Capacity = 3
		if err := prepareRuntimeRoaming3497(config, []RuntimeAssignment{bad}, content); err == nil {
			t.Fatal("unqualified extra Player admitted")
		}
		bad = zones[0]
		bad.Spawns = []entity.Spawn{spawn}
		bad.Spawns[0].SpawnerID = 36553
		if err := prepareRuntimeRoaming3497(config, []RuntimeAssignment{bad}, content); err == nil {
			t.Fatal("negative source placement admitted by membership")
		}
		// Both originals already have independent World acceptance. Exercise the
		// actual JSON/partition/preparation path before granting their coexistence.
		t.Run("mixed_original1598_and1599", func(t *testing.T) {
			neighbor := entity.Spawn{SpawnerID: 36555, SpawnerType: 1575, TemplateID: 1599, X: 1700.55, Y: 2384.93, Z: 132.64, Heading: .837758, Scale: 1}
			original, ok := placements.Find(neighbor.SpawnerID)
			if !ok || original.SpawnerType != neighbor.SpawnerType || original.Area || original.PointCount != 1 || original.PathCount != 0 || original.TriangleCount != 0 || original.HasRoamingArea {
				t.Fatal("neighbor must retain an original ordinary ungrouped point")
			}
			position, ok := placements.Point(int(original.PointStart))
			if !ok || position.Position != (placement.Vec3{X: neighbor.X, Y: neighbor.Y, Z: neighbor.Z}) || position.Heading != neighbor.Heading {
				t.Fatal("neighbor differs from original placement")
			}
			neighborNav := *nav
			neighborNav.Goals = []entity.NavigationGoal{{SpawnerID: neighbor.SpawnerID, X: input.Origin[0] + neighbor.X, Y: input.Origin[1] + neighbor.Y}}
			neighborScene := *config
			neighborScene.Policy, neighborScene.Navigation = runtimeReactiveRoaming3497Policy, &neighborNav
			neighborScene.Roaming = &RuntimeSceneRoamingConfig{IdleSource: entity.NavigationAsset{Path: "../entity/testdata/solo-roaming-model10-basic4-source.v1.json", SHA256: entity.SharedSoloRoamingArmedSourceSHA256Lab}, LuaSeed: &seed, CrySeed: &seed}
			mixed := RuntimeConfig{Profile: ZoneSceneProfile, Scene: config, Zones: []RuntimeAssignment{{RuntimeMapping: zones[0].RuntimeMapping, Capacity: 3, Spawns: []entity.Spawn{spawn, neighbor}, SpawnScenes: []RuntimeSpawnSceneBinding{{SpawnerID: neighbor.SpawnerID, Scene: &neighborScene}}}}}
			encoded, err := json.Marshal(mixed)
			if err != nil {
				t.Fatal(err)
			}
			var decoded RuntimeConfig
			if err := json.Unmarshal(encoded, &decoded); err != nil {
				t.Fatal(err)
			}
			if err := prepareRuntimeScene(&decoded, content); err != nil {
				t.Fatal("mixed original owner preflight", err)
			}
			z := decoded.Zones[0]
			other := z.spawnEnvironments[neighbor.SpawnerID]
			if other == nil || other == z.sceneEnvironment || other.scene != z.sceneEnvironment.scene {
				t.Fatal("mixed policies must share only the exact immutable physical scene")
			}
			owner, err := newRuntimeSceneOwner(z.sceneEnvironment, z)
			if err != nil {
				t.Fatal(err)
			}
			defer owner.close()
			binding := owner.spawnBindings[neighbor.SpawnerID]
			if binding == nil || binding.planner == owner.planner || binding.roaming == owner.roaming || len(owner.slots) != 2 || len(owner.states) != 0 {
				t.Fatal("mixed originals require separate controller workspaces and streams, no fabricated actors")
			}
			neighborWitness = map[string]any{"Spawn": neighbor, "DefinitionSHA": entity.SharedSoloRoamingArmedSourceSHA256Lab, "OriginalPlacementVerified": true, "PopulationIdleOnly": true, "PlayerReturnPull": nil, "ObservedActorsOrWorldEncounter": false, "SharedImmutableStatic": true, "SeparateControllersAndStreams": true, "JSONRoundtripPrepared": true}
			for _, mutate := range []func(*RuntimeConfig){
				func(c *RuntimeConfig) { c.Zones[0].Spawns[1].SpawnerID++ },
				func(c *RuntimeConfig) { c.Zones[0].Spawns[1].X++ },
				func(c *RuntimeConfig) { c.Zones[0].Capacity++ },
				func(c *RuntimeConfig) {
					c.Zones[0].SpawnScenes[0].Scene.Roaming.IdleSource = c.Scene.Roaming.IdleSource
				},
			} {
				var invalid RuntimeConfig
				if err := json.Unmarshal(encoded, &invalid); err != nil {
					t.Fatal(err)
				}
				mutate(&invalid)
				if err := prepareRuntimeScene(&invalid, content); err == nil {
					t.Fatal("unqualified mixed source/capacity admitted")
				}
			}
		})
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
	var pursuit any
	entryGoal := geometry.Vec2{X: idle[0] + 2, Y: idle[1]}
	if spawn.SpawnerID == 36554 {
		entryRequest := request
		entryRequest.WorldGoal = entryGoal
		entry, err := planner.Plan(entryRequest)
		if err != nil {
			t.Fatal("canonical entry source route", err)
		}
		start, err := entry.Point(entry.PointCount() - 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, dy := range []float32{-24, -16, -12, -8, 8, 12, 16, 24} {
			if pursuit != nil {
				break
			}
			for _, dx := range []float32{-24, -16, -12, -8, 0, 8, 12, 16, 24} {
				goal := geometry.Vec2{X: idle[0] + dx, Y: idle[1] + dy}
				if scene.SeparateSegmentForQueryLab(scene.Identity(), entryGoal, goal, entry.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosureOverlapLab {
					continue
				}
				q := request
				q.WorldStart = start
				q.WorldGoal = goal
				route, err := planner.Plan(q)
				if err != nil || route.PointCount() < 3 {
					continue
				}
				last, err := route.Point(route.PointCount() - 1)
				if err != nil {
					t.Fatal(err)
				}
				back := q
				back.WorldStart = last
				back.WorldGoal = entryGoal
				if _, err := planner.Plan(back); err != nil {
					continue
				}
				var points [][3]float32
				for i := 0; i < route.PointCount(); i++ {
					point, err := route.Point(i)
					if err != nil {
						t.Fatal(err)
					}
					if i > 0 {
						previous := points[i-1]
						a, b := geometry.Vec2{X: previous[0], Y: previous[1]}, geometry.Vec2{X: point[0], Y: point[1]}
						if scene.SeparateSegmentForQueryLab(scene.Identity(), a, b, route.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab || scene.SeparateSegmentForQueryLab(scene.Identity(), b, a, route.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab {
							t.Fatal("pursuit segment not bidirectionally separated")
						}
					}
					points = append(points, point)
				}
				pursuit = map[string]any{"Points": points, "Evidence": route.Evidence(), "BidirectionalStaticSeparation": true, "DirectConservativeEnclosureOverlap": true, "WorldExecutionClaimed": false}
				break
			}
		}
		if pursuit == nil {
			t.Fatal("no source-qualified pursuit around a retained obstacle; do not replace with a straight line")
		}
	}
	witness := map[string]any{"schema": "source1598-original-roaming-ground-routes-v1", "Spawn": spawn, "OwnerZoneID": input.Owner, "Idle": idle, "ZoneOrigin": input.Origin, "PathBlock": input.Block, "TerrainCell": input.Cell, "StaticSceneSHA": input.Files["static"].SHA256, "DefinitionSHA": input.Files["definition"].SHA256, "OriginalPlacementVerified": true, "SourcePolicy": runtimeAggressiveRoamingPolicy, "PlayerEntryGoal": [2]float32{entryGoal.X, entryGoal.Y}, "PlayerPursuit": pursuit, "accepted": accepted, "physical_rejected": physicalRejected, "Reports": reports, "actually_simulated_actors": 0, "ObservedActorsOrWorldEncounter": false, "GameplayReady": false, "NativeRNGReplay": false}
	witness["MixedNeighbor"] = neighborWitness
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
