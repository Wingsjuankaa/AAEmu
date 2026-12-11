package lab

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
)

// Original data/complete geometry qualification only; actor acceptance is World.
func TestRuntimeOriginalArmedNonePopulationGeometryLab(t *testing.T) {
	output := os.Getenv("ZONEGO_ARMED_NONE_POPULATION_RESULT")
	if output == "" {
		t.Skip("explicit original10584 population witness required")
	}
	c, content := originalHoldRuntimeConfigLab(t)
	s := c.Scene
	s.HoldPosition.Definition = entity.NavigationAsset{Path: filepath.Join("..", "entity", "testdata", "hold-position-no-posture10584-source.v1.json"), SHA256: entity.SharedHoldNoPostureArmedSourceSHA256Lab}
	s.HoldPosition.Placements = entity.NavigationAsset{Path: os.Getenv("ZONEGO_NO_POSTURE_ARMED_PLACEMENTS"), SHA256: "7a0cd4c243fbbec0e7501da525fa0141215c1b4d180a4fbdca77ffa992becd5e"}
	authored, err := placement.Load(s.HoldPosition.Placements.Path, s.HoldPosition.Placements.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	definition, err := content.LoadSharedHoldPositionSourceLab(s.HoldPosition.Definition)
	if err != nil {
		t.Fatal(err)
	}
	if action, known := definition.DefaultPostureActionLab(10584); !known || action != 0 {
		t.Fatal("explicit original absent posture required")
	}
	n := s.Navigation
	n.Block, n.Cell = [2]int{57, 53}, [2]int{14, 13}
	n.NetMission = entity.NavigationAsset{Path: filepath.Join(os.Getenv("ZONEGO_NO_POSTURE_ARMED_NAV_INPUTS"), "057_053/netmission0.bai"), SHA256: "db006633948cd117d69d75b18c8bf38dd3a45247c53e9714f6027fa83ce2d65d"}
	n.Vertices = entity.NavigationAsset{Path: filepath.Join(os.Getenv("ZONEGO_NO_POSTURE_ARMED_NAV_INPUTS"), "057_053/vertsmission0.bai"), SHA256: "ad3fdfc146199d2479e2e745994ebe8830a9ffb00685188616e69881345948a7"}
	n.Terrain = entity.NavigationAsset{Path: os.Getenv("ZONEGO_NO_POSTURE_ARMED_TERRAIN"), SHA256: "ce3bae96df9e10e132ccef5fcbf9b39e7ce99e0c3bbe94ccd14f5d81a19b3e4f"}
	root := os.Getenv("ZONEGO_CROSSARM_POPULATION_NAV")
	n.AdditionalBlocks = []entity.NavigationBlock{{Block: [2]int{57, 52}, NetMission: entity.NavigationAsset{Path: filepath.Join(root, "netmission0.bai"), SHA256: "eca4c88db66f00c318ffefbdbac453997d903b1714401758b5128fa17ea08cd7"}, Vertices: entity.NavigationAsset{Path: filepath.Join(root, "vertsmission0.bai"), SHA256: "4f831cf94bb041a72e3019b45cd3dce340b10b33c03dc885c53ba99dc2710411"}, SpawnerIDs: []uint32{66018}}}
	n.Goals = nil
	spawns := []entity.Spawn{}
	for _, id := range []uint32{66016, 66020, 66018} {
		p, ok := authored.Find(id)
		if !ok || p.SpawnerType != 11752 || p.Area || p.PointCount != 1 || p.TriangleCount != 0 || p.PathCount != 0 || p.HasRoamingArea {
			t.Fatal("original10584 singleton required", id)
		}
		point, ok := authored.Point(int(p.PointStart))
		if !ok {
			t.Fatal(id)
		}
		spawn := entity.Spawn{SpawnerID: id, SpawnerType: 11752, TemplateID: 10584, X: point.Position.X, Y: point.Position.Y, Z: point.Position.Z, Heading: point.Heading, Scale: 1}
		if err := content.ValidateSharedHoldPositionSpawnLab(spawn, definition); err != nil {
			t.Fatal(err)
		}
		spawns = append(spawns, spawn)
		n.Goals = append(n.Goals, entity.NavigationGoal{SpawnerID: id, X: 12288 + spawn.X, Y: 13312 + spawn.Y})
	}
	motion := entity.LabMotion{Navigation: n}
	if err := motion.PrepareNavigation(content); err != nil {
		t.Fatal(err)
	}
	planner, err := n.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	variants := []any{}
	for _, asset := range []entity.NavigationAsset{
		{Path: os.Getenv("ZONEGO_NO_POSTURE_ARMED_STATIC"), SHA256: "dd9d394d3ea1a8aaab7d2ac7a613bb0c0bfdc7818dba531195a0f74f59a5c9e2"},
		{Path: os.Getenv("ZONEGO_CROSSARM_STATIC"), SHA256: "1907ebd5f1f4c2f6baf510b22dc0a871c914b2124cab5d7bbc73f4ffc3380b78"},
	} {
		spec := geometry.StaticSceneSpecLab{SHA256: asset.SHA256, Records: 3183, Parts: 4227, QueryEntityMask: geometry.StaticMotionEntityMaskLab, WorldMin: geometry.Vec2{X: 14336, Y: 13312}, WorldMax: geometry.Vec2{X: 15360, Y: 14336}}
		scene, err := geometry.LoadCompiledStaticSceneLab(asset.Path, spec)
		if err != nil {
			t.Fatal(err)
		}
		qualified, rejected := []any{}, []any{}
		for _, spawn := range spawns {
			home := [3]float32{12288 + spawn.X, 13312 + spawn.Y, spawn.Z}
			failures := []string{}
			var out, back *entity.GroundRouteCandidateLab
			for _, delta := range []geometry.Vec2{{X: 10}, {X: -10}, {Y: 10}, {Y: -10}} {
				request := entity.GroundRouteRequestLab{UnitID: spawn.SpawnerID, SpawnerID: spawn.SpawnerID, TemplateID: 10584, ModelID: 10, Scale: 1, Stance: 1, WorldStart: home, WorldGoal: geometry.Vec2{X: home[0] + delta.X, Y: home[1] + delta.Y}, MaxDistance: 100, StaticScene: scene}
				out, err = planner.Plan(request)
				if err != nil {
					failures = append(failures, err.Error())
					continue
				}
				end, e := out.Point(out.PointCount() - 1)
				if e != nil {
					t.Fatal(e)
				}
				request.WorldStart, request.WorldGoal = end, geometry.Vec2{X: home[0], Y: home[1]}
				back, err = planner.Plan(request)
				if err != nil {
					failures = append(failures, err.Error())
					continue
				}
				break
			}
			if err != nil || out == nil || back == nil {
				rejected = append(rejected, map[string]any{"Spawn": spawn, "Home": home, "reasons": failures})
				t.Log("unqualified", spawn.SpawnerID, failures)
				continue
			}
			for _, route := range []*entity.GroundRouteCandidateLab{out, back} {
				for i := 1; i < route.PointCount(); i++ {
					a, _ := route.Point(i - 1)
					b, _ := route.Point(i)
					if scene.SeparateSegmentForQueryLab(scene.Identity(), geometry.Vec2{X: a[0], Y: a[1]}, geometry.Vec2{X: b[0], Y: b[1]}, route.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab {
						t.Fatal("original physical separation lost", spawn.SpawnerID)
					}
				}
			}
			qualified = append(qualified, map[string]any{"Spawn": spawn, "Home": home, "Agent": out.Agent(), "Outbound": out.Evidence(), "Return": back.Evidence()})
			t.Log("qualified", spawn.SpawnerID)
		}

		variants = append(variants, map[string]any{"StaticSceneSHA": asset.SHA256, "qualified": qualified, "rejected": rejected})
	}
	s.Policy = runtimeHoldNoPosture10584Policy
	s.BasicSkillID = 2
	s.BasicMaxRange = 4
	s.DeathRespawn = false
	s.StaticSource = entity.NavigationAsset{Path: os.Getenv("ZONEGO_CROSSARM_STATIC"), SHA256: "1907ebd5f1f4c2f6baf510b22dc0a871c914b2124cab5d7bbc73f4ffc3380b78"}
	s.StaticSpec = geometry.StaticSceneSpecLab{SHA256: s.StaticSource.SHA256, Records: 3183, Parts: 4227, QueryEntityMask: geometry.StaticMotionEntityMaskLab, WorldMin: geometry.Vec2{X: 14336, Y: 13312}, WorldMax: geometry.Vec2{X: 15360, Y: 14336}}
	c.Zones[0].ZoneID = 142
	c.Zones[0].Capacity = 6
	c.Zones[0].Spawns = append([]entity.Spawn(nil), spawns...)
	bytes, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var cross RuntimeSceneConfig
	if err = json.Unmarshal(bytes, &cross); err != nil {
		t.Fatal(err)
	}
	cross.Policy = runtimeHoldPositionBasic4Policy
	cross.HoldPosition.Definition = entity.NavigationAsset{Path: filepath.Join("..", "entity", "testdata", "hold-position-basic4-crossarm-source.v1.json"), SHA256: entity.SharedHoldCrossarmSourceSHA256Lab}
	cross.Navigation.Goals = nil
	cross.Navigation.AdditionalBlocks[0].SpawnerIDs = []uint32{32641}
	for _, id := range []uint32{32643, 32641} {
		p, ok := authored.Find(id)
		if !ok {
			t.Fatal(id)
		}
		point, ok := authored.Point(int(p.PointStart))
		if !ok {
			t.Fatal(id)
		}
		spawn := entity.Spawn{SpawnerID: id, SpawnerType: 8524, TemplateID: 7669, X: point.Position.X, Y: point.Position.Y, Z: point.Position.Z, Heading: point.Heading, Scale: 1}
		c.Zones[0].Spawns = append(c.Zones[0].Spawns, spawn)
		cross.Navigation.Goals = append(cross.Navigation.Goals, entity.NavigationGoal{SpawnerID: id, X: 12288 + spawn.X, Y: 13312 + spawn.Y})
		c.Zones[0].SpawnScenes = append(c.Zones[0].SpawnScenes, RuntimeSpawnSceneBinding{SpawnerID: id, Scene: &cross})
	}
	// Reproduce actual JSON bindings, not shared Go pointers supplied by a test.
	for _, id := range []uint32{66020, 66018} {
		encoded, _ := json.Marshal(s)
		var alias RuntimeSceneConfig
		if err = json.Unmarshal(encoded, &alias); err != nil {
			t.Fatal(err)
		}
		c.Zones[0].SpawnScenes = append(c.Zones[0].SpawnScenes, RuntimeSpawnSceneBinding{SpawnerID: id, Scene: &alias})
	}
	encoded, _ := json.Marshal(c)
	var decoded RuntimeConfig
	if err = json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	c = &decoded
	if err = prepareRuntimeScene(c, content); err != nil {
		t.Fatal("source population admission", err)
	}
	base, other := c.Zones[0].sceneEnvironment, c.Zones[0].spawnEnvironments[32643]
	if c.Zones[0].spawnEnvironments[66020] != base || c.Zones[0].spawnEnvironments[66018] != base {
		t.Fatal("equivalent JSON None bindings allocate distinct environments")
	}
	if base == other || base.scene != other.scene {
		t.Fatal("different source profiles must share only immutable physical source, not simulation environment")
	}
	for _, change := range []func(*RuntimeSceneConfig, *RuntimeAssignment){
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) { s.DeathRespawn = true },
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) { s.Navigation.AdditionalBlocks = nil },
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) {
			s.Navigation.AdditionalBlocks[0].SpawnerIDs = []uint32{66020}
		},
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) {
			s.Navigation.AdditionalBlocks[0].NetMission.SHA256 = "0"
		},
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) { z.Spawns[1].X += .01 },
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) { z.Spawns[1].Scale = 1.1 },
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) { z.Spawns[1].SpawnerID = 66022 },
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) { z.Spawns[1] = z.Spawns[0] },
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) { s.StaticSpec.Parts-- },
	} {
		bytes, _ := json.Marshal(s)
		var bad RuntimeSceneConfig
		if err = json.Unmarshal(bytes, &bad); err != nil {
			t.Fatal(err)
		}
		z := c.Zones[0]
		z.Spawns = append([]entity.Spawn(nil), spawns...)
		change(&bad, &z)
		if prepareRuntimeHoldNoPostureScene(&bad, []RuntimeAssignment{z}, content) == nil {
			t.Fatal("unqualified original10584 population admitted")
		}
	}
	report := map[string]any{"schema": "source10584-original-population-geometry-v1", "variants": variants, "DefinitionSHA": s.HoldPosition.Definition.SHA256, "PlacementSHA": s.HoldPosition.Placements.SHA256, "OriginalPlacementVerified": true, "SharedPhysicalSourceVerified": true, "DifferentStateEnvironmentsVerified": true, "ObservedActorsOrWorldEncounter": false, "GameplayReady": false}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(output, append(data, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
}
