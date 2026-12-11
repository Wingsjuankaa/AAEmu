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

func TestRuntimeOriginalHoldNoPosture10584SourceLab(t *testing.T) {
	checkRuntimeOriginalHoldArmedSourceLab(t, false)
}
func TestRuntimeOriginalHoldCrossarm7669SourceLab(t *testing.T) {
	if os.Getenv("ZONEGO_CROSSARM_RESULT") == "" {
		t.Skip("explicit crossarm source witness output required")
	}
	checkRuntimeOriginalHoldArmedSourceLab(t, true)
}
func checkRuntimeOriginalHoldArmedSourceLab(t *testing.T, crossarm bool) {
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
	if crossarm {
		s.Policy = runtimeHoldPositionBasic4Policy
		s.HoldPosition.Definition = entity.NavigationAsset{Path: filepath.Join("..", "entity", "testdata", "hold-position-basic4-crossarm-source.v1.json"), SHA256: entity.SharedHoldCrossarmSourceSHA256Lab}
		authored, e := placement.Load(s.HoldPosition.Placements.Path, s.HoldPosition.Placements.SHA256)
		if e != nil {
			t.Fatal(e)
		}
		selected := uint32(32643)
		switch os.Getenv("ZONEGO_CROSSARM_SPAWNER") {
		case "32642":
			selected = 32642
		case "", "32643":
			selected = 32643
		case "32640":
			selected = 32640
		default:
			t.Fatal("unqualified original7669 descriptor selection")
		}
		descriptor, ok := authored.Find(selected)
		if !ok {
			t.Fatal("original32642 missing")
		}
		point, ok := authored.Point(int(descriptor.PointStart))
		if !ok {
			t.Fatal("original32642 point missing")
		}
		p = entity.Spawn{SpawnerID: selected, SpawnerType: 8524, TemplateID: 7669, X: point.Position.X, Y: point.Position.Y, Z: point.Position.Z, Heading: point.Heading, Scale: 1}
	}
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
	if crossarm {
		s.StaticSource = entity.NavigationAsset{Path: os.Getenv("ZONEGO_CROSSARM_STATIC"), SHA256: "1907ebd5f1f4c2f6baf510b22dc0a871c914b2124cab5d7bbc73f4ffc3380b78"}
		s.StaticSpec.SHA256 = s.StaticSource.SHA256
	}
	if err := prepareRuntimeSceneGroup(c, content); err != nil {
		t.Fatal("original10584 source admission", err)
	}
	var originalDelay int
	if crossarm {
		s.DeathRespawn = true
		if err := prepareRuntimeHoldCrossarm(s, c.Zones, content); err != nil {
			t.Fatal(err)
		}
		rules, err := prepareScenePopulationRules(c, content)
		if err != nil || len(rules) != 1 || rules[8524] == nil || rules[8524].DelayMin != 56 || rules[8524].DelayMax != 56 {
			t.Fatal("original7669 all-day singleton population source", rules, err)
		}
		originalDelay = int(rules[8524].DelayMin)
	} else {
		// Existing10584 lifecycle proof retains its exact54s source deadline.
		s.DeathRespawn = true
		if err := prepareRuntimeHoldNoPostureScene(s, c.Zones, content); err != nil {
			t.Fatal(err)
		}
		rules, err := prepareScenePopulationRules(c, content)
		if err != nil || len(rules) != 1 || rules[11752] == nil || rules[11752].DelayMin != 54 || rules[11752].DelayMax != 54 {
			t.Fatal("original10584 all-day singleton population source", rules, err)
		}
		originalDelay = int(rules[11752].DelayMin)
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
		if prepareRuntimeHoldPosition3484(&bad, c.Zones, content) == nil {
			t.Fatal("unqualified armed no-posture scenario admitted")
		}
	}
	planner, err := n.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	r := entity.GroundRouteRequestLab{UnitID: 1, SpawnerID: p.SpawnerID, TemplateID: p.TemplateID, ModelID: 10, Scale: 1, Stance: 1, WorldStart: home, WorldGoal: geometry.Vec2{X: home[0] + 10, Y: home[1]}, MaxDistance: 100, StaticScene: c.sceneEnvironment.scene}
	path, err := planner.Plan(r)
	if crossarm && err != nil {
		for _, delta := range []geometry.Vec2{{X: -10}, {Y: 10}, {Y: -10}} {
			r.WorldGoal = geometry.Vec2{X: home[0] + delta.X, Y: home[1] + delta.Y}
			path, err = planner.Plan(r)
			if err == nil {
				break
			}
		}
	}
	if err != nil {
		if crossarm {
			mesh := r
			mesh.StaticScene = nil
			_, meshErr := planner.Plan(mesh)
			status := c.sceneEnvironment.scene.SeparateSegmentForQueryLab(c.sceneEnvironment.scene.Identity(), geometry.Vec2{X: home[0], Y: home[1]}, geometry.Vec2{X: home[0], Y: home[1]}, .55, geometry.StaticMotionEntityMaskLab)
			t.Log("source7669 diagnostic", p.SpawnerID, "meshOnly", meshErr, "staticHome", status)
		}
		t.Fatal("original source route", p.SpawnerID, err)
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
		"OriginalRespawnDelaySeconds": originalDelay,
		"PlayerReturnPull":            map[string]any{"Points": points, "Evidence": path.Evidence(), "BidirectionalStaticSeparation": true},
		"DefinitionSHA":               entity.SharedHoldNoPostureArmedSourceSHA256Lab, "StaticSceneSHA": s.StaticSource.SHA256, "PlacementSHA": s.HoldPosition.Placements.SHA256,
		"DefaultPostureDefined": false, "DefaultPostureChangesExpected": 0, "Outbound": path.Evidence(), "Return": back.Evidence(),
		"PlayerCandidateScope":      "NPC-model10 source geometry only; actual ordinary Character model/entry/faction and live combat still require World",
		"OriginalPlacementVerified": true, "ObservedActorsOrWorldEncounter": false, "GameplayReady": false}
	output := os.Getenv("ZONEGO_NO_POSTURE_ARMED_RESULT")
	if crossarm {
		witness["schema"] = "source7669-original-hold-ground-routes-v1"
		witness["DefinitionSHA"] = entity.SharedHoldCrossarmSourceSHA256Lab
		witness["DefaultPostureDefined"], witness["DefaultAnimActionID"], witness["DefaultPostureSetID"] = true, 50, 5
		delete(witness, "DefaultPostureChangesExpected")
		output = os.Getenv("ZONEGO_CROSSARM_RESULT")
	}
	if output != "" {
		data, e := json.Marshal(witness)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(output, append(data, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
