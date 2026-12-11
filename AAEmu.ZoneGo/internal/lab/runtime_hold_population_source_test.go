package lab

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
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

// This queries original502 geometry through the existing planner. It grants no
// AI/runtime membership and does not claim a simulated actor or Native collision.
func TestRuntimeOriginalHold502GeometrySourceLab(t *testing.T) {
	certificate := os.Getenv("ZONEGO_HOLD_502_RADIUS_STATIC")
	output := os.Getenv("ZONEGO_HOLD_502_RESULT")
	t.Run("old_radius_is_not_collision_permission", func(t *testing.T) {
		t.Setenv("ZONEGO_HOLD_502_RADIUS_STATIC", "")
		if output != "" {
			t.Setenv("ZONEGO_HOLD_502_RESULT", output+".old-radius-negative.json")
		}
		checkRuntimeOriginalHold502GeometrySourceLab(t)
	})
	if certificate != "" {
		t.Run("original_actor_radius_source", func(t *testing.T) {
			t.Setenv("ZONEGO_HOLD_502_RADIUS_STATIC", certificate)
			checkRuntimeOriginalHold502GeometrySourceLab(t)
		})
	}
}

func checkRuntimeOriginalHold502GeometrySourceLab(t *testing.T) {
	t.Helper()
	c, content := originalHoldRuntimeConfigLab(t)
	if err := prepareRuntimeSceneGroup(c, content); err != nil {
		t.Fatal(err)
	}
	alternate := os.Getenv("ZONEGO_HOLD_502_ALTERNATE_NET") != ""
	largerCertificate := os.Getenv("ZONEGO_HOLD_502_RADIUS_STATIC") != ""
	id := uint32(4846)
	if alternate {
		id = 4818
	}
	authored, err := placement.Load(c.Scene.HoldPosition.Placements.Path, runtimeHoldPosition179PlacementSHA)
	if err != nil {
		t.Fatal(err)
	}
	row, ok := authored.Find(id)
	if !ok || row.SpawnerType != 481 || row.PointCount != 1 || row.Area || row.HasRoamingArea || row.PathCount != 0 || row.TriangleCount != 0 {
		t.Fatal("original502 singleton4846 missing")
	}
	point, ok := authored.Point(int(row.PointStart))
	if !ok {
		t.Fatal("original502 point missing")
	}
	spawn := entity.Spawn{SpawnerID: id, SpawnerType: 481, TemplateID: 502, X: point.Position.X, Y: point.Position.Y, Z: point.Position.Z, Heading: point.Heading, Scale: 1.1}
	if err := content.ValidateSpawn(spawn); err != nil {
		t.Fatal(err)
	}
	home := [3]float32{14336 + spawn.X, 13312 + spawn.Y, spawn.Z}
	c.Scene.Navigation.Goals = append(c.Scene.Navigation.Goals, entity.NavigationGoal{SpawnerID: spawn.SpawnerID, X: home[0], Y: home[1]})
	if alternate {
		n := c.Scene.Navigation
		n.NetMission = entity.NavigationAsset{Path: os.Getenv("ZONEGO_HOLD_502_ALTERNATE_NET"), SHA256: "a7c645b249fc4ed637923cbe2c79cc21d0026e257ef6590c301bb9e7aff44fca"}
		n.Vertices = entity.NavigationAsset{Path: os.Getenv("ZONEGO_HOLD_502_ALTERNATE_VERTICES"), SHA256: "85fed777559c5481bfb02ac6119dfe3f4cd5f23246325d807305862a73f8e2a6"}
		n.Terrain = entity.NavigationAsset{Path: os.Getenv("ZONEGO_HOLD_502_ALTERNATE_TERRAIN"), SHA256: "a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5"}
		n.Block, n.Cell = [2]int{61, 58}, [2]int{15, 14}
		n.Goals = []entity.NavigationGoal{{SpawnerID: id, X: home[0], Y: home[1]}}
		c.Scene.StaticSource = entity.NavigationAsset{Path: os.Getenv("ZONEGO_HOLD_502_ALTERNATE_STATIC"), SHA256: "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b"}
		c.Scene.StaticSpec = geometry.StaticSceneSpecLab{SHA256: c.Scene.StaticSource.SHA256, Records: 580, Parts: 1024, WorldMin: geometry.Vec2{X: 15360, Y: 14336}, WorldMax: geometry.Vec2{X: 16384, Y: 15360}}
		scene, e := geometry.LoadCompiledStaticSceneLab(c.Scene.StaticSource.Path, c.Scene.StaticSpec)
		if e != nil {
			t.Fatal(e)
		}
		c.sceneEnvironment.scene = scene
	}
	if largerCertificate {
		c.Scene.StaticSource = entity.NavigationAsset{Path: os.Getenv("ZONEGO_HOLD_502_RADIUS_STATIC"), SHA256: "8b74db58865477f87ef7259ed6b2267b85e319c1af61f99de1616f82bcc46940"}
		c.Scene.StaticSpec.SHA256 = c.Scene.StaticSource.SHA256
		scene, e := geometry.LoadCompiledStaticSceneLab(c.Scene.StaticSource.Path, c.Scene.StaticSpec)
		if e != nil {
			t.Fatal(e)
		}
		c.sceneEnvironment.scene = scene
	}
	if largerCertificate {
		s := c.Scene
		s.Policy = runtimeHoldPositionBasic4Policy
		s.HoldPosition.Definition = entity.NavigationAsset{Path: filepath.Join("..", "entity", "testdata", "hold-position-basic4-priest-source.v1.json"), SHA256: entity.SharedHoldPriestSourceSHA256Lab}
		s.Navigation.Goals = []entity.NavigationGoal{{SpawnerID: spawn.SpawnerID, X: home[0], Y: home[1]}}
		c.Zones[0].Spawns = []entity.Spawn{spawn}
		c.Zones[0].Capacity = 2
		if e := prepareRuntimeSceneGroup(c, content); e != nil {
			t.Fatal("original502 source preflight", e)
		}
		for _, change := range []func(*RuntimeSceneConfig, *entity.Spawn){
			func(s *RuntimeSceneConfig, p *entity.Spawn) { p.Scale = 1 }, func(s *RuntimeSceneConfig, p *entity.Spawn) { p.X += .01 },
			func(s *RuntimeSceneConfig, p *entity.Spawn) { p.SpawnerID = 4818 }, func(s *RuntimeSceneConfig, p *entity.Spawn) { p.GroupID = 1 },
			func(s *RuntimeSceneConfig, p *entity.Spawn) { s.DeathRespawn = true }, func(s *RuntimeSceneConfig, p *entity.Spawn) { s.BasicMaxRange = 3 },
			func(s *RuntimeSceneConfig, p *entity.Spawn) {
				s.StaticSource.SHA256 = runtimeHoldBasic4StaticSHA
				s.StaticSpec.SHA256 = runtimeHoldBasic4StaticSHA
			},
			func(s *RuntimeSceneConfig, p *entity.Spawn) {
				s.HoldPosition.Definition.SHA256 = entity.SharedHoldBasic4SourceSHA256Lab
			},
		} {
			bad := *s
			definition := *s.HoldPosition
			bad.HoldPosition = &definition
			z := c.Zones[0]
			z.Spawns = []entity.Spawn{spawn}
			change(&bad, &z.Spawns[0])
			if e := prepareRuntimeHoldBasic4(&bad, []RuntimeAssignment{z}, content); e == nil {
				t.Fatal("unqualified502 source/scale/placement/policy admitted")
			}
		}
	}
	queryMotion := entity.LabMotion{Navigation: c.Scene.Navigation}
	if err := queryMotion.PrepareNavigation(content); err != nil {
		t.Fatal(err)
	}
	planner, err := c.Scene.Navigation.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	request := entity.GroundRouteRequestLab{UnitID: 1, SpawnerID: id, TemplateID: 502, ModelID: 11, Scale: 1.1, Stance: 1, WorldStart: home, WorldGoal: geometry.Vec2{X: home[0] + 4, Y: home[1]}, MaxDistance: 100, StaticScene: c.sceneEnvironment.scene}
	out, err := planner.Plan(request)
	if err != nil {
		checkedError := err.Error()
		meshRequest := request
		meshRequest.StaticScene = nil
		meshOnly, meshError := planner.Plan(meshRequest)
		radius := float32(.55) * float32(1.1)
		startXY := geometry.Vec2{X: home[0], Y: home[1]}
		separation := c.sceneEnvironment.scene.SeparateSegmentForQueryLab(c.sceneEnvironment.scene.Identity(), startXY, startXY, radius, geometry.StaticMotionEntityMaskLab)
		report := map[string]any{"schema": "source502-original-geometry-negative-v2", "Spawn": spawn, "Home": home, "PlacementSHA": runtimeHoldPosition179PlacementSHA, "StaticSceneSHA": c.Scene.StaticSource.SHA256, "rejected": true, "reason": checkedError, "mesh_only_route_exists": meshError == nil, "start_static_separated": separation == geometry.StaticEnclosuresSeparatedLab, "start_static_status": separation, "mesh_only_is_not_collision_clearance": true, "ObservedActorsOrWorldEncounter": false, "GameplayReady": false}
		if meshError != nil {
			report["mesh_only_error"] = meshError.Error()
		} else {
			report["mesh_only_query"] = meshOnly.Evidence()
		}
		t.Log("original502 rejection", id, "meshOnly", meshError, "staticAtHome", separation)
		if output := os.Getenv("ZONEGO_HOLD_502_RESULT"); output != "" {
			body, _ := json.MarshalIndent(report, "", "  ")
			if e := os.WriteFile(output, append(body, '\n'), 0644); e != nil {
				t.Fatal(e)
			}
		}
		if largerCertificate {
			t.Fatal("original502 remains blocked with source-radius certificate", err)
		}
		if !strings.Contains(checkedError, "no supported route inside navigation coverage") {
			t.Fatal("unexpected source query rejection", err)
		}
		return
	}
	if !alternate && !largerCertificate {
		if err == nil || !strings.Contains(err.Error(), "no supported route inside navigation coverage") {
			t.Fatal("original4846 outside current coverage must remain rejected", err)
		}
		if output := os.Getenv("ZONEGO_HOLD_502_RESULT"); output != "" {
			body, _ := json.MarshalIndent(map[string]any{"schema": "source502-original-geometry-negative-v1", "Spawn": spawn, "Home": home, "PlacementSHA": runtimeHoldPosition179PlacementSHA, "rejected": true, "reason": err.Error(), "ObservedActorsOrWorldEncounter": false, "GameplayReady": false}, "", "  ")
			if e := os.WriteFile(output, append(body, '\n'), 0644); e != nil {
				t.Fatal(e)
			}
		}
		return
	}
	if err != nil {
		t.Fatal("original502 geometric query", err)
	}
	end, err := out.Point(out.PointCount() - 1)
	if err != nil {
		t.Fatal(err)
	}
	request.WorldStart, request.WorldGoal = end, geometry.Vec2{X: home[0], Y: home[1]}
	back, err := planner.Plan(request)
	if err != nil {
		t.Fatal("original502 geometric return query", err)
	}
	if out.Agent().ModelID != 11 || out.Agent().ActorModelID != 2 || out.Agent().Radius != float32(.55)*float32(1.1) || out.Agent().Height != float32(1.5)*float32(1.1) {
		t.Fatal("original model11/actor2 capsule changed", out.Agent())
	}
	for _, path := range []*entity.GroundRouteCandidateLab{out, back} {
		for i := 1; i < path.PointCount(); i++ {
			a, _ := path.Point(i - 1)
			b, _ := path.Point(i)
			if c.sceneEnvironment.scene.SeparateSegmentForQueryLab(c.sceneEnvironment.scene.Identity(), geometry.Vec2{X: a[0], Y: a[1]}, geometry.Vec2{X: b[0], Y: b[1]}, path.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab {
				t.Fatal("retained static part intersects original502 route")
			}
		}
	}
	if output := os.Getenv("ZONEGO_HOLD_502_RESULT"); output != "" {
		body, err := json.MarshalIndent(map[string]any{"schema": "source502-original-geometry-query-v1", "Spawn": spawn, "Home": home, "Agent": out.Agent(), "Outbound": out.Evidence(), "Return": back.Evidence(), "PlacementSHA": runtimeHoldPosition179PlacementSHA, "StaticSceneSHA": c.Scene.StaticSource.SHA256, "OriginalPlacementVerified": true, "ObservedActorsOrWorldEncounter": false, "GameplayReady": false}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(output, append(body, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
}
