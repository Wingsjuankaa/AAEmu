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
	checkOriginalHoldDefinedFistGeometryLab(t, "ZONEGO_HOLD_DEFINED_FIST3_INPUTS", "ZONEGO_HOLD_DEFINED_FIST3_RESULT", 8, [2]float32{14336, 13312})
}

func TestOriginalHoldDefinedFist3Geometry133SourceLab(t *testing.T) {
	checkOriginalHoldDefinedFistGeometryLab(t, "ZONEGO_HOLD_DEFINED_FIST3_133_INPUTS", "ZONEGO_HOLD_DEFINED_FIST3_133_RESULT", 4, [2]float32{10240, 10240})
}

func checkOriginalHoldDefinedFistGeometryLab(t *testing.T, inputEnv, resultEnv string, count int, origin [2]float32) {
	t.Helper()
	checkOriginalSourcePointGeometryLab(t, inputEnv, resultEnv, count, origin, func(content *entity.Content, s entity.Spawn) error {
		source, err := content.LoadSharedHoldPositionSourceLab(entity.NavigationAsset{Path: "../entity/testdata/hold-position-defined-fist3-source.v1.json", SHA256: entity.SharedHoldDefinedFist3SourceSHA256Lab})
		if err != nil {
			return err
		}
		return content.ValidateSharedHoldPositionSpawnLab(s, source)
	})
}

func TestOriginalGroundRoamingBodyGeometrySourceLab(t *testing.T) {
	// Geometry only: exact original point/body joins, without AI admission.
	checkOriginalSourcePointGeometryLab(t, "ZONEGO_GROUND_ROAMING_GEOMETRY_INPUTS", "ZONEGO_GROUND_ROAMING_GEOMETRY_RESULT", 6, [2]float32{14336, 13312}, func(content *entity.Content, s entity.Spawn) error { return content.ValidateSpawn(s) })
}

func checkOriginalSourcePointGeometryLab(t *testing.T, inputEnv, resultEnv string, count int, origin [2]float32, validate func(*entity.Content, entity.Spawn) error) {
	t.Helper()
	path := os.Getenv(inputEnv)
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
	if err = strictRuntimeJSON(data, 256<<10, &input); err != nil || len(input.Candidates) != count {
		t.Fatal("expected original source point count", err)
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
	results := make([]map[string]any, 0, len(input.Candidates))
	for _, row := range input.Candidates {
		s := row.Spawn
		if err = validate(content, s); err != nil {
			t.Fatal(err)
		}
		p, ok := authored.Find(s.SpawnerID)
		if !ok || p.SpawnerType != s.SpawnerType || p.Area || p.PointCount != 1 || p.TriangleCount != 0 || p.PathCount != 0 || p.HasRoamingArea {
			t.Fatal("authored original point required", s.SpawnerID)
		}
		index, _ := authored.FindRow(s.SpawnerID)
		if _, present := authored.CombatArea(index); present {
			t.Fatal("authored combat area requires another qualified contract", s.SpawnerID)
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
		home := [3]float32{origin[0] + s.X, origin[1] + s.Y, s.Z}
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
	if out := os.Getenv(resultEnv); out != "" {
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
	checkOriginalHoldDefinedFistAdmissionLab(t, "ZONEGO_HOLD_DEFINED_FIST3_INPUTS", "testdata/hold-defined-fist3-qualification.v1.json", runtimeHoldDefinedFist3QualificationSHA, 179, 3)
}

func TestOriginalHoldDefinedFist3Admission133Lab(t *testing.T) {
	checkOriginalHoldDefinedFistAdmissionLab(t, "ZONEGO_HOLD_DEFINED_FIST3_133_INPUTS", "testdata/hold-defined-fist3-qualification.v2.json", runtimeHoldDefinedFist3MultiOwnerQualificationSHA, 133, 2)
}

func checkOriginalHoldDefinedFistAdmissionLab(t *testing.T, inputEnv, qualificationPath, qualificationSHA string, owner int32, expected int) {
	t.Helper()
	path := os.Getenv(inputEnv)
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
		if s.HoldPosition == nil {
			s.HoldPosition = &RuntimeSceneHoldPositionConfig{Definition: entity.NavigationAsset{Path: "../entity/testdata/hold-position-defined-fist3-source.v1.json", SHA256: entity.SharedHoldDefinedFist3SourceSHA256Lab}, Placements: input.Placements}
		}
		s.HoldPosition.Qualification = &entity.NavigationAsset{Path: qualificationPath, SHA256: qualificationSHA}
		config := RuntimeConfig{Profile: ZoneSceneProfile, Scene: &s, Zones: []RuntimeAssignment{{RuntimeMapping: RuntimeMapping{ZoneID: owner}, Capacity: 4, Spawns: []entity.Spawn{row.Spawn}}}}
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
	if accepted != expected {
		t.Fatal("exact source geometry qualification count", accepted)
	}
}
