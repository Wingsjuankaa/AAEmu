package lab

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func TestRuntimeOriginalHoldNoPosture10584SourceLab(t *testing.T) {
	root := os.Getenv("ZONEGO_NO_POSTURE_ARMED_NAV_INPUTS")
	if root == "" {
		t.Skip("explicit original10584 geometry required")
	}
	c, content := originalHoldRuntimeConfigLab(t)
	s := c.Scene
	s.Policy = runtimeHoldNoPosture10584Policy
	s.BasicMaxRange = 4
	s.HoldPosition.Definition = entity.NavigationAsset{Path: filepath.Join("..", "entity", "testdata", "hold-position-no-posture10584-source.v1.json"), SHA256: entity.SharedHoldNoPostureArmedSourceSHA256Lab}
	s.HoldPosition.Placements = entity.NavigationAsset{Path: os.Getenv("ZONEGO_NO_POSTURE_ARMED_PLACEMENTS"), SHA256: "7a0cd4c243fbbec0e7501da525fa0141215c1b4d180a4fbdca77ffa992becd5e"}
	p := entity.Spawn{SpawnerID: 66016, SpawnerType: 11752, TemplateID: 10584, X: 2529.73, Y: 267.693, Z: 101.259, Heading: 1.8675, Scale: 1}
	c.Zones[0].ZoneID = 142
	c.Zones[0].Spawns = []entity.Spawn{p}
	home := [3]float32{12288 + p.X, 13312 + p.Y, p.Z}
	n := s.Navigation
	n.NetMission = entity.NavigationAsset{Path: filepath.Join(root, "057_053/netmission0.bai"), SHA256: "db006633948cd117d69d75b18c8bf38dd3a45247c53e9714f6027fa83ce2d65d"}
	n.Vertices = entity.NavigationAsset{Path: filepath.Join(root, "057_053/vertsmission0.bai"), SHA256: "ad3fdfc146199d2479e2e745994ebe8830a9ffb00685188616e69881345948a7"}
	n.Terrain = entity.NavigationAsset{Path: os.Getenv("ZONEGO_NO_POSTURE_ARMED_TERRAIN"), SHA256: "ce3bae96df9e10e132ccef5fcbf9b39e7ce99e0c3bbe94ccd14f5d81a19b3e4f"}
	n.Block, n.Cell = [2]int{57, 53}, [2]int{14, 13}
	n.Goals = []entity.NavigationGoal{{SpawnerID: p.SpawnerID, X: home[0], Y: home[1]}}
	s.StaticSource = entity.NavigationAsset{Path: os.Getenv("ZONEGO_NO_POSTURE_ARMED_STATIC"), SHA256: "dd9d394d3ea1a8aaab7d2ac7a613bb0c0bfdc7818dba531195a0f74f59a5c9e2"}
	s.StaticSpec = geometry.StaticSceneSpecLab{SHA256: s.StaticSource.SHA256, Records: 3183, Parts: 4227, QueryEntityMask: geometry.StaticMotionEntityMaskLab, WorldMin: geometry.Vec2{X: 14336, Y: 13312}, WorldMax: geometry.Vec2{X: 15360, Y: 14336}}
	if err := prepareRuntimeSceneGroup(c, content); err != nil {
		t.Fatal("original10584 source admission", err)
	}
	// The checked source catalog supplies the queue interval; enabling lifecycle
	// cannot substitute a guard10s, hold45s or roaming50s delay.
	s.DeathRespawn = true
	if err := prepareRuntimeHoldNoPostureScene(s, c.Zones, content); err != nil {
		t.Fatal("original10584 lifecycle source admission", err)
	}
	rules, err := prepareScenePopulationRules(c, content)
	if err != nil || len(rules) != 1 || rules[11752] == nil || rules[11752].DelayMin != 54 || rules[11752].DelayMax != 54 {
		t.Fatal("original10584 all-day singleton population source", rules, err)
	}
	for _, change := range []func(*RuntimeSceneConfig){
		func(s *RuntimeSceneConfig) { s.BasicMaxRange = 3 },
		func(s *RuntimeSceneConfig) { s.Navigation.Cell = [2]int{15, 14} }, func(s *RuntimeSceneConfig) { s.StaticSpec.Parts-- },
		func(s *RuntimeSceneConfig) {
			s.HoldPosition.Definition.SHA256 = entity.SharedHoldNoPostureSourceSHA256Lab
		},
	} {
		bad := *s
		nav := *n
		hold := *s.HoldPosition
		bad.Navigation = &nav
		bad.HoldPosition = &hold
		change(&bad)
		if prepareRuntimeHoldNoPostureScene(&bad, c.Zones, content) == nil {
			t.Fatal("unqualified armed no-posture scenario admitted")
		}
	}
	planner, err := n.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	r := entity.GroundRouteRequestLab{UnitID: 1, SpawnerID: p.SpawnerID, TemplateID: p.TemplateID, ModelID: 10, Scale: 1, Stance: 1, WorldStart: home, WorldGoal: geometry.Vec2{X: home[0] + 10, Y: home[1]}, MaxDistance: 100, StaticScene: c.sceneEnvironment.scene}
	path, err := planner.Plan(r)
	if err != nil {
		t.Fatal("original10584 source route", err)
	}
	end, err := path.Point(path.PointCount() - 1)
	if err != nil {
		t.Fatal(err)
	}
	r.WorldStart, r.WorldGoal = end, geometry.Vec2{X: home[0], Y: home[1]}
	back, err := planner.Plan(r)
	if err != nil {
		t.Fatal("original10584 source return route", err)
	}
	for _, candidate := range []*entity.GroundRouteCandidateLab{path, back} {
		for i := 1; i < candidate.PointCount(); i++ {
			a, _ := candidate.Point(i - 1)
			b, _ := candidate.Point(i)
			if c.sceneEnvironment.scene.SeparateSegmentForQueryLab(c.sceneEnvironment.scene.Identity(), geometry.Vec2{X: a[0], Y: a[1]}, geometry.Vec2{X: b[0], Y: b[1]}, candidate.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab {
				t.Fatal("retained source blocks proposed10584 route")
			}
		}
	}
	points := make([][3]float32, path.PointCount())
	for i := range points {
		points[i], err = path.Point(i)
		if err != nil {
			t.Fatal(err)
		}
	}
	start, err := path.StepFromWorldLab(home, 1, 1.5)
	if err != nil {
		t.Fatal(err)
	}
	witness := map[string]any{"schema": "source10584-original-hold-ground-routes-v1", "Spawn": p, "Idle": home, "PlayerCandidate": end, "PlayerStart": start.WorldPosition,
		"OriginalRespawnDelaySeconds": rules[p.SpawnerType].DelayMin,
		"PlayerReturnPull":            map[string]any{"Points": points, "Evidence": path.Evidence(), "BidirectionalStaticSeparation": true},
		"DefinitionSHA":               entity.SharedHoldNoPostureArmedSourceSHA256Lab, "StaticSceneSHA": s.StaticSource.SHA256, "PlacementSHA": s.HoldPosition.Placements.SHA256,
		"DefaultPostureDefined": false, "DefaultPostureChangesExpected": 0, "Outbound": path.Evidence(), "Return": back.Evidence(),
		"PlayerCandidateScope":      "NPC-model10 source geometry only; actual ordinary Character model/entry/faction and live combat still require World",
		"OriginalPlacementVerified": true, "ObservedActorsOrWorldEncounter": false, "GameplayReady": false}
	if output := os.Getenv("ZONEGO_NO_POSTURE_ARMED_RESULT"); output != "" {
		data, e := json.Marshal(witness)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(output, append(data, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
