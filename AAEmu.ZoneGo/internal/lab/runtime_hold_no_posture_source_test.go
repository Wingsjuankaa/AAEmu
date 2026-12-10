package lab

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func TestRuntimeOriginalHoldNoPosture3597SourceLab(t *testing.T) {
	root := os.Getenv("ZONEGO_NO_POSTURE_NAV_INPUTS")
	if root == "" {
		t.Skip("explicit original3597 geometry required")
	}
	c, content := originalHoldRuntimeConfigLab(t)
	s := c.Scene
	s.Policy = runtimeHoldNoPosture3597Policy
	s.BasicMaxRange = 3
	s.HoldPosition.Definition = entity.NavigationAsset{Path: filepath.Join("..", "entity", "testdata", "hold-position-no-posture3597-source.v1.json"), SHA256: entity.SharedHoldNoPostureSourceSHA256Lab}
	p := entity.Spawn{SpawnerID: 4859, SpawnerType: 3494, TemplateID: 3597, X: 1226.45, Y: 2042.32, Z: 127.965, Heading: -1.02974, Scale: 1}
	c.Zones[0].Spawns = []entity.Spawn{p}
	home := [3]float32{14336 + p.X, 13312 + p.Y, p.Z}
	n := s.Navigation
	n.NetMission = entity.NavigationAsset{Path: filepath.Join(root, "060_059/netmission0.bai"), SHA256: "f2002efb0844a4cdf495774651937ff2abb12899c20d02d79c5229d0965b68bf"}
	n.Vertices = entity.NavigationAsset{Path: filepath.Join(root, "060_059/vertsmission0.bai"), SHA256: "50af42dd0daa04148642cbca79254aff794b875c48fa386259b2a04fb19eeaa7"}
	n.Terrain = entity.NavigationAsset{Path: os.Getenv("ZONEGO_NO_POSTURE_TERRAIN"), SHA256: "a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5"}
	n.Block, n.Cell = [2]int{60, 59}, [2]int{15, 14}
	n.Goals = []entity.NavigationGoal{{SpawnerID: p.SpawnerID, X: home[0], Y: home[1]}}
	s.StaticSource = entity.NavigationAsset{Path: os.Getenv("ZONEGO_NO_POSTURE_STATIC"), SHA256: "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b"}
	s.StaticSpec = geometry.StaticSceneSpecLab{SHA256: s.StaticSource.SHA256, Records: 580, Parts: 1024, WorldMin: geometry.Vec2{X: 15360, Y: 14336}, WorldMax: geometry.Vec2{X: 16384, Y: 15360}}
	if err := prepareRuntimeSceneGroup(c, content); err != nil {
		t.Fatal("original3597 source admission", err)
	}
	for _, change := range []func(*RuntimeSceneConfig){func(s *RuntimeSceneConfig) { s.DeathRespawn = true }, func(s *RuntimeSceneConfig) { s.BasicMaxRange = 4 }, func(s *RuntimeSceneConfig) { s.Navigation.Block = [2]int{59, 58} }} {
		bad := *s
		nav := *n
		bad.Navigation = &nav
		change(&bad)
		if prepareRuntimeHoldNoPosture3597(&bad, c.Zones, content) == nil {
			t.Fatal("unqualified no-posture scenario admitted")
		}
	}
	planner, err := n.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	r := entity.GroundRouteRequestLab{UnitID: 1, SpawnerID: p.SpawnerID, TemplateID: p.TemplateID, ModelID: 10, Scale: 1, Stance: 1,
		WorldStart: home, WorldGoal: geometry.Vec2{X: home[0] + 2, Y: home[1]}, MaxDistance: 100, StaticScene: c.sceneEnvironment.scene}
	path, err := planner.Plan(r)
	if err != nil {
		t.Fatal("original3597 source route", err)
	}
	end, err := path.Point(path.PointCount() - 1)
	if err != nil {
		t.Fatal(err)
	}
	r.WorldStart, r.WorldGoal = end, geometry.Vec2{X: home[0], Y: home[1]}
	back, err := planner.Plan(r)
	if err != nil {
		t.Fatal("original3597 source return route", err)
	}
	for _, candidate := range []*entity.GroundRouteCandidateLab{path, back} {
		for i := 1; i < candidate.PointCount(); i++ {
			a, _ := candidate.Point(i - 1)
			b, _ := candidate.Point(i)
			if c.sceneEnvironment.scene.SeparateSegmentForQueryLab(c.sceneEnvironment.scene.Identity(), geometry.Vec2{X: a[0], Y: a[1]},
				geometry.Vec2{X: b[0], Y: b[1]}, candidate.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab {
				t.Fatal("retained source blocks proposed route")
			}
		}
	}
	witness := map[string]any{"schema": "original-no-default-posture3597-source-v1", "Spawn": p, "Idle": home,
		"DefinitionSHA": entity.SharedHoldNoPostureSourceSHA256Lab, "StaticSceneSHA": s.StaticSource.SHA256, "PlacementSHA": runtimeHoldPosition179PlacementSHA,
		"DefaultPostureDefined": false, "DefaultPostureChangesExpected": 0, "Outbound": path.Evidence(), "Return": back.Evidence(),
		"PlayerCandidateScope":      "NPC-model10 geometry candidate only; actual Character source/faction/entry still require World verification",
		"OriginalPlacementVerified": true, "ObservedActorsOrWorldEncounter": false, "GameplayReady": false}
	if output := os.Getenv("ZONEGO_NO_POSTURE_RESULT"); output != "" {
		b, e := json.Marshal(witness)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(output, append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
