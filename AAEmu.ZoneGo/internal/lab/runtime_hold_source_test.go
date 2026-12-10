package lab

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func originalHoldRuntimeConfigLab(t *testing.T) (*RuntimeConfig, *entity.Content) {
	t.Helper()
	placements := os.Getenv("ZONEGO_HOLD_PLACEMENTS")
	if placements == "" {
		t.Skip("explicit original3484 placement source required")
	}
	cat, err := catalog.Load(os.Getenv("ZONEGO_GUARD_CATALOG"), "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(cat)
	if err != nil {
		t.Fatal(err)
	}
	spawn := entity.Spawn{SpawnerID: 4795, SpawnerType: 3381, TemplateID: 3484, Scale: 1, X: 805.88, Y: 1544.13, Z: 151.743, Heading: -0.2618}
	home := [3]float32{14336 + spawn.X, 13312 + spawn.Y, spawn.Z}
	root, second, sha := os.Getenv("ZONEGO_ROAMING_NAV_INPUTS"), os.Getenv("ZONEGO_ROUTE142_INPUTS"), os.Getenv("ZONEGO_ROAMING_STATIC_SHA")
	nav := &entity.NavigationConfig{
		NetMission: entity.NavigationAsset{Path: filepath.Join(root, "059_058/netmission0.bai"), SHA256: "781200b811513e302eadb0c858eea2db4ab929e42e5323a1270669d9179a90cf"},
		Vertices:   entity.NavigationAsset{Path: filepath.Join(root, "059_058/vertsmission0.bai"), SHA256: "4f4589ddd1b93d95a642c27d041d8785ae719416cc98367348744204fddb6515"},
		Terrain:    entity.NavigationAsset{Path: filepath.Join(second, "014_014/heightmap.dat"), SHA256: "9f5e5041a37ae877f8d2aa59a9967eb860530f0b34307b3ec524d407bf8348e0"},
		Models:     entity.NavigationAsset{Path: os.Getenv("ZONEGO_MOVEMENT_CATALOG"), SHA256: "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61"},
		Block:      [2]int{59, 58}, Cell: [2]int{14, 14}, Goals: []entity.NavigationGoal{{SpawnerID: 4795, X: home[0], Y: home[1]}},
	}
	s := &RuntimeSceneConfig{Policy: runtimeHoldPosition3484Policy, Navigation: nav, BasicSkillID: 2, BasicMaxRange: 4, MaxRouteDistance: 100,
		StaticSource: entity.NavigationAsset{Path: os.Getenv("ZONEGO_ROAMING_STATIC"), SHA256: sha},
		StaticSpec:   geometry.StaticSceneSpecLab{PartSelectionProfile: geometry.StaticMotionAuxiliaryProfileLab, SHA256: sha, Records: 1757, Parts: 2858, WorldMin: geometry.Vec2{X: 14336, Y: 14336}, WorldMax: geometry.Vec2{X: 15360, Y: 15360}, QueryEntityMask: geometry.StaticMotionEntityMaskLab},
		HoldPosition: &RuntimeSceneHoldPositionConfig{Definition: entity.NavigationAsset{Path: filepath.Join("..", "entity", "testdata", "hold-position3484-source.v1.json"), SHA256: entity.SharedHoldPositionSourceSHA256Lab}, Placements: entity.NavigationAsset{Path: placements, SHA256: runtimeHoldPosition179PlacementSHA}},
	}
	c := &RuntimeConfig{Profile: ZoneSceneProfile, Scene: s, Zones: []RuntimeAssignment{{RuntimeMapping: RuntimeMapping{ZoneID: 179, SpatialZoneID: 179}, Capacity: 2, Spawns: []entity.Spawn{spawn}}}}
	return c, content
}

func TestRuntimeOriginalHoldPosition3484SourceLab(t *testing.T) {
	c, content := originalHoldRuntimeConfigLab(t)
	s, spawn := c.Scene, c.Zones[0].Spawns[0]
	nav, sha := s.Navigation, s.StaticSource.SHA256
	home := [3]float32{14336 + spawn.X, 13312 + spawn.Y, spawn.Z}
	var err error
	if err = prepareRuntimeSceneGroup(c, content); err != nil {
		t.Fatal("actual hold source preflight", err)
	}
	// The catalog supplies45s to the existing singleton population contract.
	// Enabling it cannot substitute the guard10s or roaming50s interval.
	s.DeathRespawn = true
	rules, err := prepareScenePopulationRules(c, content)
	if err != nil || len(rules) != 1 || rules[3381] == nil || rules[3381].DelayMin != 45 || rules[3381].DelayMax != 45 {
		t.Fatal("original3484 all-day singleton population source", rules, err)
	}
	planner, err := nav.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	// Destination is the already-qualified original3497 anchor in this cell,
	// now only a geometric Player-location candidate, not another invented NPC.
	goal := geometry.Vec2{X: 15151.012, Y: 14862.69}
	request := entity.GroundRouteRequestLab{UnitID: 1, SpawnerID: 4795, TemplateID: 3484, ModelID: 10, Scale: 1, Stance: 1, WorldStart: home, WorldGoal: goal, MaxDistance: 100, StaticScene: c.sceneEnvironment.scene}
	path, err := planner.Plan(request)
	if err != nil {
		t.Fatal("original3484 source route", err)
	}
	endpoint, err := path.Point(path.PointCount() - 1)
	if err != nil {
		t.Fatal(err)
	}
	request.WorldStart, request.WorldGoal = endpoint, geometry.Vec2{X: home[0], Y: home[1]}
	back, err := planner.Plan(request)
	if err != nil {
		t.Fatal("original3484 source return", err)
	}
	for _, p := range []*entity.GroundRouteCandidateLab{path, back} {
		for i := 1; i < p.PointCount(); i++ {
			a, e := p.Point(i - 1)
			if e != nil {
				t.Fatal(e)
			}
			b, e := p.Point(i)
			if e != nil {
				t.Fatal(e)
			}
			if c.sceneEnvironment.scene.SeparateSegmentForQueryLab(c.sceneEnvironment.scene.Identity(), geometry.Vec2{X: a[0], Y: a[1]}, geometry.Vec2{X: b[0], Y: b[1]}, p.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab {
				t.Fatal("retained static source blocks proposed segment")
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
	witness := map[string]any{"schema": "source3484-original-hold-ground-routes-v1", "Spawn": spawn, "Idle": home, "PlayerCandidate": endpoint, "PlayerStart": start.WorldPosition, "PlayerReturnPull": map[string]any{"Points": points, "Evidence": path.Evidence(), "BidirectionalStaticSeparation": true}, "IdleDirectionRadians": [3]float32{0, 0, spawn.Heading}, "DefinitionSHA": entity.SharedHoldPositionSourceSHA256Lab, "PlacementSHA": runtimeHoldPosition179PlacementSHA, "StaticSceneSHA": sha, "Outbound": path.Evidence(), "Return": back.Evidence(), "OriginalPlacementVerified": true, "ObservedActorsOrWorldEncounter": false, "GameplayReady": false}
	if output := os.Getenv("ZONEGO_HOLD_RESULT"); output != "" {
		witness["OriginalRespawnDelaySeconds"] = rules[3381].DelayMin
		raw, e := json.Marshal(witness)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(output, append(raw, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
