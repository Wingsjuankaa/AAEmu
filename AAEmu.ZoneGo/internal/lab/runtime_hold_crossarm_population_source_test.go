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

// Additional original placements are geometric candidates until their own
// source membership, complete physical query and later World life are proven.
func TestRuntimeOriginalHoldCrossarmPopulationGeometryLab(t *testing.T) {
	root := os.Getenv("ZONEGO_CROSSARM_POPULATION_NAV")
	output := os.Getenv("ZONEGO_CROSSARM_POPULATION_RESULT")
	if root == "" || output == "" {
		t.Skip("explicit original057052 source and witness output required")
	}
	c, content := originalHoldRuntimeConfigLab(t)
	s := c.Scene
	s.Policy = runtimeHoldPositionBasic4Policy
	s.HoldPosition.Definition = entity.NavigationAsset{Path: filepath.Join("..", "entity", "testdata", "hold-position-basic4-crossarm-source.v1.json"), SHA256: entity.SharedHoldCrossarmSourceSHA256Lab}
	s.HoldPosition.Placements = entity.NavigationAsset{Path: os.Getenv("ZONEGO_NO_POSTURE_ARMED_PLACEMENTS"), SHA256: "7a0cd4c243fbbec0e7501da525fa0141215c1b4d180a4fbdca77ffa992becd5e"}
	authored, err := placement.Load(s.HoldPosition.Placements.Path, s.HoldPosition.Placements.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	definition, err := content.LoadSharedHoldPositionSourceLab(s.HoldPosition.Definition)
	if err != nil {
		t.Fatal(err)
	}
	s.StaticSource = entity.NavigationAsset{Path: os.Getenv("ZONEGO_CROSSARM_STATIC"), SHA256: "1907ebd5f1f4c2f6baf510b22dc0a871c914b2124cab5d7bbc73f4ffc3380b78"}
	s.StaticSpec = geometry.StaticSceneSpecLab{SHA256: s.StaticSource.SHA256, Records: 3183, Parts: 4227, QueryEntityMask: geometry.StaticMotionEntityMaskLab, WorldMin: geometry.Vec2{X: 14336, Y: 13312}, WorldMax: geometry.Vec2{X: 15360, Y: 14336}}
	scene, err := geometry.LoadCompiledStaticSceneLab(s.StaticSource.Path, s.StaticSpec)
	if err != nil {
		t.Fatal(err)
	}
	n := s.Navigation
	n.Block, n.Cell = [2]int{57, 53}, [2]int{14, 13}
	n.NetMission = entity.NavigationAsset{Path: filepath.Join(os.Getenv("ZONEGO_NO_POSTURE_ARMED_NAV_INPUTS"), "057_053/netmission0.bai"), SHA256: "db006633948cd117d69d75b18c8bf38dd3a45247c53e9714f6027fa83ce2d65d"}
	n.Vertices = entity.NavigationAsset{Path: filepath.Join(os.Getenv("ZONEGO_NO_POSTURE_ARMED_NAV_INPUTS"), "057_053/vertsmission0.bai"), SHA256: "ad3fdfc146199d2479e2e745994ebe8830a9ffb00685188616e69881345948a7"}
	n.Terrain = entity.NavigationAsset{Path: os.Getenv("ZONEGO_NO_POSTURE_ARMED_TERRAIN"), SHA256: "ce3bae96df9e10e132ccef5fcbf9b39e7ce99e0c3bbe94ccd14f5d81a19b3e4f"}
	n.AdditionalBlocks = []entity.NavigationBlock{{Block: [2]int{57, 52}, NetMission: entity.NavigationAsset{Path: filepath.Join(root, "netmission0.bai"), SHA256: "eca4c88db66f00c318ffefbdbac453997d903b1714401758b5128fa17ea08cd7"}, Vertices: entity.NavigationAsset{Path: filepath.Join(root, "vertsmission0.bai"), SHA256: "4f831cf94bb041a72e3019b45cd3dce340b10b33c03dc885c53ba99dc2710411"}, SpawnerIDs: []uint32{32641}}}
	n.Goals = nil
	spawns := []entity.Spawn{}
	for _, id := range []uint32{32643, 32641} {
		p, ok := authored.Find(id)
		if !ok || p.SpawnerType != 8524 || p.Area || p.PointCount != 1 || p.TriangleCount != 0 || p.PathCount != 0 || p.HasRoamingArea {
			t.Fatal("original7669 singleton required", id)
		}
		point, ok := authored.Point(int(p.PointStart))
		if !ok {
			t.Fatal(id)
		}
		spawn := entity.Spawn{SpawnerID: id, SpawnerType: 8524, TemplateID: 7669, X: point.Position.X, Y: point.Position.Y, Z: point.Position.Z, Heading: point.Heading, Scale: 1}
		if err := content.ValidateSharedHoldPositionSpawnLab(spawn, definition); err != nil {
			t.Fatal(id, err)
		}
		spawns = append(spawns, spawn)
		n.Goals = append(n.Goals, entity.NavigationGoal{SpawnerID: id, X: 12288 + spawn.X, Y: 13312 + spawn.Y})
	}
	c.Zones[0].ZoneID = 142
	c.Zones[0].Capacity = 3
	c.Zones[0].Spawns = spawns
	// A JSON-equivalent second binding must use the same immutable environment,
	// not allocate another actor owner, static source or definition.
	encoded, e := json.Marshal(s)
	if e != nil {
		t.Fatal(e)
	}
	var alias RuntimeSceneConfig
	if e = json.Unmarshal(encoded, &alias); e != nil {
		t.Fatal(e)
	}
	c.Zones[0].SpawnScenes = []RuntimeSpawnSceneBinding{{SpawnerID: 32641, Scene: &alias}}
	if e = prepareRuntimeScene(c, content); e != nil {
		t.Fatal("source population preflight", e)
	}
	if c.Zones[0].spawnEnvironments[32641] != c.Zones[0].sceneEnvironment {
		t.Fatal("identical source population allocated separate environments")
	}
	for _, change := range []func(*RuntimeSceneConfig, *RuntimeAssignment){
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) { s.Navigation.AdditionalBlocks = nil },
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) {
			s.Navigation.AdditionalBlocks[0].NetMission.SHA256 = "0"
		},
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) {
			s.Navigation.AdditionalBlocks[0].SpawnerIDs = []uint32{32643}
		},
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) { z.Spawns[1].SpawnerID = 32640 },
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) { z.Spawns[1].X += .01 },
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) { z.Spawns[1].Scale = 1.1 },
		func(s *RuntimeSceneConfig, z *RuntimeAssignment) { s.DeathRespawn = true },
	} {
		data, _ := json.Marshal(s)
		var bad RuntimeSceneConfig
		if e := json.Unmarshal(data, &bad); e != nil {
			t.Fatal(e)
		}
		z := c.Zones[0]
		z.Spawns = append([]entity.Spawn(nil), spawns...)
		change(&bad, &z)
		if e := prepareRuntimeHoldCrossarm(&bad, []RuntimeAssignment{z}, content); e == nil {
			t.Fatal("unqualified source population admitted")
		}
	}
	motion := entity.LabMotion{Navigation: n}
	if err := motion.PrepareNavigation(content); err != nil {
		t.Fatal(err)
	}
	planner, err := n.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	qualified, rejected := []any{}, []any{}
	for _, spawn := range spawns {
		home := [3]float32{12288 + spawn.X, 13312 + spawn.Y, spawn.Z}
		failures := []string{}
		var out, back *entity.GroundRouteCandidateLab
		for _, delta := range []geometry.Vec2{{X: 10}, {X: -10}, {Y: 10}, {Y: -10}} {
			request := entity.GroundRouteRequestLab{UnitID: spawn.SpawnerID, SpawnerID: spawn.SpawnerID, TemplateID: 7669, ModelID: 10, Scale: 1, Stance: 1, WorldStart: home, WorldGoal: geometry.Vec2{X: home[0] + delta.X, Y: home[1] + delta.Y}, MaxDistance: 100, StaticScene: scene}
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
	report := map[string]any{"schema": "source7669-original-population-geometry-v1", "qualified": qualified, "rejected": rejected, "DefinitionSHA": s.HoldPosition.Definition.SHA256, "PlacementSHA": s.HoldPosition.Placements.SHA256, "StaticSceneSHA": s.StaticSource.SHA256, "OriginalPlacementVerified": true, "SharedEnvironmentVerified": true, "ObservedActorsOrWorldEncounter": false, "GameplayReady": false}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(output, append(data, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
}
