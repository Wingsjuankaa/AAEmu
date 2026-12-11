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

// Uses the production navigation/physical readers, without admitting an AI,
// moving a World actor or crediting idle-only population as combat coverage.
func TestOriginalHoldDefinedFist3GeometrySourceLab(t *testing.T) {
	path := os.Getenv("ZONEGO_HOLD_DEFINED_FIST3_INPUTS")
	if path == "" {
		t.Skip("explicit original source geometry inputs required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		Catalog    entity.NavigationAsset
		Placements entity.NavigationAsset
		Candidates []struct {
			Spawn entity.Spawn
			Model uint32
			Scene RuntimeSceneConfig
		}
	}
	if err = strictRuntimeJSON(data, 256<<10, &input); err != nil || len(input.Candidates) != 8 {
		t.Fatal("eight original source points", err)
	}
	cat, err := catalog.Load(input.Catalog.Path, input.Catalog.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(cat)
	if err != nil {
		t.Fatal(err)
	}
	authored, err := placement.Load(input.Placements.Path, input.Placements.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	source, err := content.LoadSharedHoldPositionSourceLab(entity.NavigationAsset{Path: "../entity/testdata/hold-position-defined-fist3-source.v1.json", SHA256: entity.SharedHoldDefinedFist3SourceSHA256Lab})
	if err != nil {
		t.Fatal(err)
	}
	results := make([]map[string]any, 0, len(input.Candidates))
	for _, row := range input.Candidates {
		s := row.Spawn
		if err = content.ValidateSharedHoldPositionSpawnLab(s, source); err != nil {
			t.Fatal(err)
		}
		p, ok := authored.Find(s.SpawnerID)
		if !ok || p.SpawnerType != s.SpawnerType || p.Area || p.PointCount != 1 || p.TriangleCount != 0 || p.PathCount != 0 || p.HasRoamingArea {
			t.Fatal("authored original point required", s.SpawnerID)
		}
		point, ok := authored.Point(int(p.PointStart))
		if !ok || point.Position.X != s.X || point.Position.Y != s.Y || point.Position.Z != s.Z || point.Heading != s.Heading {
			t.Fatal("altered authored point", s.SpawnerID)
		}
		m := entity.LabMotion{Navigation: row.Scene.Navigation}
		if err = m.PrepareNavigation(content); err != nil {
			t.Fatal(err)
		}
		static, _, e := prepareRuntimeSceneStaticSources(&row.Scene)
		if e != nil {
			t.Fatal(e)
		}
		planner, e := m.Navigation.NewGroundRoutePlannerLab()
		if e != nil {
			t.Fatal(e)
		}
		agent, e := planner.CurrentGroundAgentLab(s.TemplateID, row.Model, s.Scale, 1)
		if e != nil {
			t.Fatal(e)
		}
		home := [3]float32{14336 + s.X, 13312 + s.Y, s.Z}
		xy := geometry.Vec2{X: home[0], Y: home[1]}
		separation := static.SeparateSegmentForQueryLab(static.Identity(), xy, xy, agent.Radius, geometry.StaticMotionEntityMaskLab)
		result := map[string]any{"SpawnerID": s.SpawnerID, "TemplateID": s.TemplateID, "Home": home, "Agent": agent, "StaticSpec": row.Scene.StaticSpec, "Navigation": m.Navigation.Evidence(), "HomeSeparation": separation, "HomeSeparated": separation == geometry.StaticEnclosuresSeparatedLab}
		attempts := []map[string]any{}
		for _, delta := range [][2]float32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
			goal := geometry.Vec2{X: home[0] + delta[0], Y: home[1] + delta[1]}
			route, e := planner.Plan(entity.GroundRouteRequestLab{UnitID: 1, SpawnerID: s.SpawnerID, TemplateID: s.TemplateID, ModelID: row.Model, Scale: s.Scale, Stance: 1, WorldStart: home, WorldGoal: goal, MaxDistance: 10, StaticScene: static})
			a := map[string]any{"Goal": goal, "Passed": e == nil}
			if e != nil {
				a["Rejection"] = e.Error()
			} else {
				a["Evidence"] = route.Evidence()
			}
			attempts = append(attempts, a)
		}
		result["Routes"] = attempts
		results = append(results, result)
	}
	if out := os.Getenv("ZONEGO_HOLD_DEFINED_FIST3_RESULT"); out != "" {
		b, e := json.Marshal(map[string]any{"Candidates": results, "ActorsSimulated": 0, "WorldEncounter": false, "GameplayReady": false})
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(out, append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestOriginalHoldDefinedFist3AdmissionLab(t *testing.T) {
	path := os.Getenv("ZONEGO_HOLD_DEFINED_FIST3_INPUTS")
	if path == "" {
		t.Skip("explicit original source geometry inputs required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		Catalog    entity.NavigationAsset
		Placements entity.NavigationAsset
		Candidates []struct {
			Spawn entity.Spawn
			Model uint32
			Scene RuntimeSceneConfig
		}
	}
	if err = strictRuntimeJSON(data, 256<<10, &input); err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Load(input.Catalog.Path, input.Catalog.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(cat)
	if err != nil {
		t.Fatal(err)
	}
	accepted := 0
	for _, row := range input.Candidates {
		s := row.Scene
		s.Policy = runtimeHoldDefinedFist3Policy
		s.BasicMaxRange = 3
		s.HoldPosition.Qualification = &entity.NavigationAsset{Path: "testdata/hold-defined-fist3-qualification.v1.json", SHA256: runtimeHoldDefinedFist3QualificationSHA}
		config := RuntimeConfig{Profile: ZoneSceneProfile, Scene: &s, Zones: []RuntimeAssignment{{RuntimeMapping: RuntimeMapping{ZoneID: 179}, Capacity: 4, Spawns: []entity.Spawn{row.Spawn}}}}
		e := prepareRuntimeSceneGroup(&config, content)
		// The production certificate itself, rather than a second template switch,
		// identifies which original point/physical source pairs were qualified.
		var cert struct {
			Groups []holdDefinedFistQualificationGroup
		}
		b, _ := os.ReadFile(s.HoldPosition.Qualification.Path)
		if err = json.Unmarshal(b, &cert); err != nil {
			t.Fatal(err)
		}
		qualified := false
		for _, g := range cert.Groups {
			for _, spawn := range g.Spawns {
				if spawn == row.Spawn {
					qualified = true
				}
			}
		}
		if (e == nil) != qualified {
			t.Fatal("placement qualification boundary changed", row.Spawn.SpawnerID, e)
		}
		if !qualified {
			continue
		}
		accepted++
		for _, change := range []func(*RuntimeSceneConfig, *RuntimeAssignment){
			func(s *RuntimeSceneConfig, z *RuntimeAssignment) { s.BasicMaxRange = 4 },
			func(s *RuntimeSceneConfig, z *RuntimeAssignment) { s.DeathRespawn = true },
			func(s *RuntimeSceneConfig, z *RuntimeAssignment) { s.StaticSpec.QueryEntityMask++ },
			func(s *RuntimeSceneConfig, z *RuntimeAssignment) { s.Navigation.Block[0]++ },
			func(s *RuntimeSceneConfig, z *RuntimeAssignment) { s.Navigation.NetMission.SHA256 = "" },
			func(s *RuntimeSceneConfig, z *RuntimeAssignment) {
				s.HoldPosition.Definition.SHA256 = entity.SharedHoldNoPostureSourceSHA256Lab
			},
			func(s *RuntimeSceneConfig, z *RuntimeAssignment) { s.HoldPosition.Qualification = nil },
			func(s *RuntimeSceneConfig, z *RuntimeAssignment) { z.ZoneID = 142 },
			func(s *RuntimeSceneConfig, z *RuntimeAssignment) { z.Spawns[0].X += .01 },
			func(s *RuntimeSceneConfig, z *RuntimeAssignment) { z.Spawns[0].GroupID = 1 },
		} {
			raw, _ := json.Marshal(s)
			var bad RuntimeSceneConfig
			if err = json.Unmarshal(raw, &bad); err != nil {
				t.Fatal(err)
			}
			z := config.Zones[0]
			z.Spawns = append([]entity.Spawn(nil), z.Spawns...)
			change(&bad, &z)
			if prepareRuntimeHoldDefinedFist3(&bad, []RuntimeAssignment{z}, content) == nil {
				t.Fatal("changed original placement/physics admitted")
			}
		}
	}
	if accepted != 3 {
		t.Fatal("exact source geometry qualification count", accepted)
	}
}
