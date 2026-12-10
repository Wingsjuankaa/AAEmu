package lab

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func TestRuntimeOriginalHoldBasic4PopulationSourceLab(t *testing.T) {
	c, content := originalHoldRuntimeConfigLab(t)
	static := os.Getenv("ZONEGO_HOLD_POPULATION_STATIC")
	if static == "" {
		t.Skip("explicit original oak-refined population geometry required")
	}
	s := c.Scene
	s.StaticSource = entity.NavigationAsset{Path: static, SHA256: runtimeHoldBasic4StaticSHA}
	s.StaticSpec.SHA256 = runtimeHoldBasic4StaticSHA
	s.Policy = runtimeHoldPositionBasic4Policy
	s.HoldPosition.Definition = entity.NavigationAsset{Path: filepath.Join("..", "entity", "testdata", "hold-position-basic4-source.v1.json"), SHA256: entity.SharedHoldBasic4SourceSHA256Lab}
	spawns := append([]entity.Spawn(nil), c.Zones[0].Spawns...)
	spawns = append(spawns, entity.Spawn{SpawnerID: 15755, SpawnerType: 3426, TemplateID: 3529, X: 914.014, Y: 1601.98, Z: 143.063, Heading: 1.01229, Scale: 1},
		entity.Spawn{SpawnerID: 15821, SpawnerType: 8506, TemplateID: 7651, X: 914.503, Y: 1604.6, Z: 142.571, Heading: 1.22173, Scale: 1})
	c.Zones[0].Spawns = spawns
	c.Zones[0].Capacity = 6
	homes := make([][3]float32, len(spawns))
	for i, p := range spawns {
		homes[i] = [3]float32{14336 + p.X, 13312 + p.Y, p.Z}
		if i > 0 {
			s.Navigation.Goals = append(s.Navigation.Goals, entity.NavigationGoal{SpawnerID: p.SpawnerID, X: homes[i][0], Y: homes[i][1]})
		}
	}
	if err := prepareRuntimeSceneGroup(c, content); err != nil {
		t.Fatal("original shared hold source", err)
	}
	// Refinement retains the original tree part and a physical-triangle negative.
	// It clears only disjoint source enclosures, never the entire tree/cell.
	staticScene := c.sceneEnvironment.scene
	if !staticScene.ContainsSourcePartLab(1649, 24, 26, 25, 0) ||
		staticScene.SeparateSegmentForQueryLab(staticScene.Identity(), geometry.Vec2{X: 15250, Y: 14909.4},
			geometry.Vec2{X: 15250, Y: 14909.4}, .5775, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosureOverlapLab {
		t.Fatal("original tree part or retained triangle negative disappeared")
	}
	for _, change := range []func(*entity.Spawn){func(p *entity.Spawn) { p.X += .01 }, func(p *entity.Spawn) { p.Heading = 0 }, func(p *entity.Spawn) { p.GroupID = 1 }, func(p *entity.Spawn) { p.SpawnerID = 4795 }} {
		bad := *c
		z := c.Zones[0]
		z.Spawns = append([]entity.Spawn(nil), spawns...)
		change(&z.Spawns[1])
		bad.Zones = []RuntimeAssignment{z}
		if prepareRuntimeHoldBasic4(s, bad.Zones, content) == nil {
			t.Fatal("altered original descriptor acquired admission")
		}
	}
	planner, err := s.Navigation.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]*entity.GroundRouteCandidateLab, 2)
	for i, pair := range [][2]int{{1, 2}, {2, 1}} {
		from, to := pair[0], pair[1]
		p := spawns[from]
		paths[i], err = planner.Plan(entity.GroundRouteRequestLab{UnitID: uint32(i + 1), SpawnerID: p.SpawnerID, TemplateID: p.TemplateID,
			ModelID: 10, Scale: 1, Stance: 1, WorldStart: homes[from], WorldGoal: geometry.Vec2{X: homes[to][0], Y: homes[to][1]},
			MaxDistance: 100, StaticScene: c.sceneEnvironment.scene})
		if err != nil {
			t.Fatal("original neighboring hold source route", p.TemplateID, err)
		}
		for j := 1; j < paths[i].PointCount(); j++ {
			a, e := paths[i].Point(j - 1)
			if e != nil {
				t.Fatal(e)
			}
			b, e := paths[i].Point(j)
			if e != nil {
				t.Fatal(e)
			}
			if c.sceneEnvironment.scene.SeparateSegmentForQueryLab(c.sceneEnvironment.scene.Identity(), geometry.Vec2{X: a[0], Y: a[1]},
				geometry.Vec2{X: b[0], Y: b[1]}, paths[i].Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab {
				t.Fatal("retained source blocks neighboring hold route")
			}
		}
	}
	start, err := paths[0].StepFromWorldLab(homes[1], 1, 1.2)
	if err != nil {
		t.Fatal(err)
	}
	witness := map[string]any{"schema": "source-original-hold-basic4-population-v1", "Spawns": spawns, "Homes": homes,
		"DefinitionSHA": entity.SharedHoldBasic4SourceSHA256Lab, "PlacementSHA": runtimeHoldPosition179PlacementSHA,
		"StaticSceneSHA": s.StaticSource.SHA256, "Outbound": paths[0].Evidence(), "Return": paths[1].Evidence(),
		"PlayerStartCandidate": start.WorldPosition, "PlayerCandidateScope": "Position along source-qualified NPC-model10 route; actual ordinary Character model/entry/faction require World verification, not a Player collision or client replay proof.",
		"OriginalPlacementVerified": true, "ObservedActorsOrWorldEncounter": false, "GameplayReady": false}
	if output := os.Getenv("ZONEGO_HOLD_POPULATION_RESULT"); output != "" {
		b, e := json.Marshal(witness)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(output, append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
