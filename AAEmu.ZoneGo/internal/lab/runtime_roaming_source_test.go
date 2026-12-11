package lab

import (
	"encoding/json"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
	"os"
	"path/filepath"
	"testing"
)

// Original source/route consumer, not a live actor or native RNG replay.
// 27103/3394 is an original fixed singleton3497 in XML179, origin14/13.
// Its cell014014 shares the already admitted physical/terrain source with142.
func TestRuntimeOriginalGroundRoaming3497SourceLab(t *testing.T) {
	root := os.Getenv("ZONEGO_ROAMING_NAV_INPUTS")
	if root == "" {
		t.Skip("optional original3497 navigation not supplied")
	}
	second := os.Getenv("ZONEGO_ROUTE142_INPUTS")
	sha := os.Getenv("ZONEGO_ROAMING_STATIC_SHA")
	config := &RuntimeSceneConfig{StaticSource: entity.NavigationAsset{Path: os.Getenv("ZONEGO_ROAMING_STATIC"), SHA256: sha},
		StaticSpec: geometry.StaticSceneSpecLab{PartSelectionProfile: geometry.StaticMotionAuxiliaryProfileLab, SHA256: sha, Records: 1757, Parts: 2858, WorldMin: geometry.Vec2{X: 14336, Y: 14336}, WorldMax: geometry.Vec2{X: 15360, Y: 15360}, QueryEntityMask: geometry.StaticMotionEntityMaskLab}}
	scene, _, err := prepareRuntimeSceneStaticSources(config)
	if err != nil {
		t.Fatal(err)
	}
	if !scene.ContainsSourcePartLab(1601, 69, 71, 70, 1) || !scene.ContainsSourcePartLab(1601, 40, 42, 41, 0) {
		t.Fatal("source tree/helper binding removed")
	}
	cat, err := catalog.Load(os.Getenv("ZONEGO_GUARD_CATALOG"), "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(cat)
	if err != nil {
		t.Fatal(err)
	}
	nav := &entity.NavigationConfig{
		NetMission: entity.NavigationAsset{Path: filepath.Join(root, "059_058/netmission0.bai"), SHA256: "781200b811513e302eadb0c858eea2db4ab929e42e5323a1270669d9179a90cf"},
		Vertices:   entity.NavigationAsset{Path: filepath.Join(root, "059_058/vertsmission0.bai"), SHA256: "4f4589ddd1b93d95a642c27d041d8785ae719416cc98367348744204fddb6515"},
		Terrain:    entity.NavigationAsset{Path: filepath.Join(second, "014_014/heightmap.dat"), SHA256: "9f5e5041a37ae877f8d2aa59a9967eb860530f0b34307b3ec524d407bf8348e0"},
		Models:     entity.NavigationAsset{Path: os.Getenv("ZONEGO_MOVEMENT_CATALOG"), SHA256: "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61"},
		Block:      [2]int{59, 58}, Cell: [2]int{14, 14}, Goals: []entity.NavigationGoal{{SpawnerID: 27103, X: 15151.012, Y: 14862.69}}}
	motion := entity.LabMotion{Navigation: nav}
	if err = motion.PrepareNavigation(content); err != nil {
		t.Fatal(err)
	}
	planner, err := nav.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	idle := [3]float32{float32(14336) + float32(815.012), float32(13312) + float32(1550.69), 151.477}
	descriptor := entity.Spawn{SpawnerID: 27103, SpawnerType: 3394, TemplateID: 3497, Scale: 1, X: 815.012, Y: 1550.69, Z: 151.477}
	if err := content.ValidateOriginalRoaming3497Lab(descriptor); err != nil {
		t.Fatal(err)
	}
	// Source-qualified delays and bound-scene wiring, using the same prepared
	// original navigation rather than a second test planner or synthetic route.
	for sourceType, seconds := range map[uint32]float32{9075: 10, 3394: 50, 1575: 85} {
		rules, e := content.SpawnerRules(sourceType)
		if e != nil || rules.DelayMin != seconds || rules.DelayMax != seconds {
			t.Fatal("original source delay changed", sourceType, rules, e)
		}
	}
	populationConfig := &RuntimeConfig{Scene: &RuntimeSceneConfig{Policy: runtimeReactiveRoaming3497Policy, DeathRespawn: true}, Zones: []RuntimeAssignment{{Spawns: []entity.Spawn{descriptor, descriptor}}}}
	populationRules, e := prepareScenePopulationRules(populationConfig, content)
	if e != nil || len(populationRules) != 1 || populationRules[3394].DelayMin != 50 {
		t.Fatal("original roaming population preflight", populationRules, e)
	}
	guardRule := spawn.Rules{Min: 0, Max: 1, DelayMin: 10, DelayMax: 10}
	guardEnv := &runtimeSceneEnvironment{config: &RuntimeSceneConfig{Navigation: nav}, populationRules: map[uint32]*spawn.Rules{9075: &guardRule}}
	roamingEnv := &runtimeSceneEnvironment{config: &RuntimeSceneConfig{Navigation: nav}, populationRules: populationRules}
	z := RuntimeAssignment{Capacity: 3, Spawns: []entity.Spawn{{SpawnerID: 100200, SpawnerType: 9075, TemplateID: 8172}, descriptor}, spawnEnvironments: map[uint32]*runtimeSceneEnvironment{descriptor.SpawnerID: roamingEnv}}
	for _, defaultEnabled := range []bool{true, false} {
		if !defaultEnabled {
			guardEnv.populationRules = nil
		}
		owner, e := newRuntimeSceneOwner(guardEnv, z)
		if e != nil {
			t.Fatal("mixed bound population rejected", e)
		}
		if owner.population.slots[1].controller == nil || (owner.population.slots[0].controller != nil) != defaultEnabled {
			t.Fatal("per-slot source selection lost")
		}
		owner.close()
	}
	badDescriptor := descriptor
	badDescriptor.TemplateID = 8172
	if err := content.ValidateOriginalRoaming3497Lab(badDescriptor); err == nil {
		t.Fatal("guard accepted as roaming source")
	}
	seed := uint32(1)
	config.Roaming = &RuntimeSceneRoamingConfig{IdleSource: entity.NavigationAsset{Path: filepath.Join("testdata", "roaming-idle-source3497.v1.json"), SHA256: runtimeRoaming3497IdleSourceSHA}, LuaSeed: &seed, CrySeed: &seed}
	config.Policy = runtimeRoaming3497Policy
	if err := prepareRuntimeRoaming3497(config, []RuntimeAssignment{{RuntimeMapping: RuntimeMapping{ZoneID: 179}, Spawns: []entity.Spawn{descriptor}}}, content); err != nil {
		t.Fatal(err)
	}
	controller := &runtimeSceneRun{env: &runtimeSceneEnvironment{config: config, scene: scene}, planner: planner, home: idle, phase: "roaming_idle", roaming: &runtimeSceneRoamingRun{streams: newRuntimeRoamingStreams(config)}}
	if err := controller.beginRoamingCycle(); err != nil {
		t.Fatal(err)
	}
	if controller.phase != "roaming_wait" || controller.roaming.cycle != 1 || controller.home != idle || controller.route != nil || controller.target != (entity.GoActorRef{}) {
		t.Fatal("original cycle construction changed authority/anchor")
	}
	if !controller.roaming.runGoalKnown || controller.roaming.event().RunUrgency != float32(.4) || controller.roaming.event().SpeedColumn != 1 {
		t.Fatal("original roaming_Base run0/Walk was not retained through cycle construction")
	}
	request := entity.GroundRouteRequestLab{UnitID: 1, SpawnerID: 27103, TemplateID: 3497, ModelID: 10, Scale: 1, Stance: 1, WorldStart: idle, MaxDistance: 100, StaticScene: scene}
	var reports []any
	for _, draws := range [][2]float64{{.5, .5}, {.25, .75}, {.75, .25}} {
		candidate, e := planner.PlanOriginalGroundRoamingLab(request, idle, [2]float64{1, 6}, draws)
		if e != nil {
			plain := request
			xy, xyerr := entity.OriginalGroundRoamingXYLab(idle, [2]float64{1, 6}, draws)
			plain.WorldGoal = geometry.Vec2{X: xy[0], Y: xy[1]}
			plain.StaticScene = nil
			raw, rawerr := planner.Plan(plain)
			t.Fatalf("source3497 original reference %v: %v; unfiltered Nav route=%v err=%v XYerr=%v", draws, e, raw != nil, rawerr, xyerr)
		}
		evidence := candidate.Route.Evidence()
		if evidence.Agent.ModelID != 10 || evidence.Agent.ActorModelID != 1 || evidence.Agent.Radius != float32(.55) {
			t.Fatal("source3497 ground model mismatch", evidence.Agent)
		}
		var qualified [][2]int
		for i := 1; i < candidate.Route.PointCount(); i++ {
			a, e := candidate.Route.Point(i - 1)
			if e != nil {
				t.Fatal(e)
			}
			b, e := candidate.Route.Point(i)
			if e != nil {
				t.Fatal(e)
			}
			pa, pb := geometry.Vec2{X: a[0], Y: a[1]}, geometry.Vec2{X: b[0], Y: b[1]}
			forward := scene.SeparateSegmentForQueryLab(scene.Identity(), pa, pb, evidence.Agent.Radius, geometry.StaticMotionEntityMaskLab)
			reverse := scene.SeparateSegmentForQueryLab(scene.Identity(), pb, pa, evidence.Agent.Radius, geometry.StaticMotionEntityMaskLab)
			if forward != geometry.StaticEnclosuresSeparatedLab || reverse != forward {
				t.Fatal("source3497 segment lacks configured physical separation", forward, reverse)
			}
			qualified = append(qualified, [2]int{int(forward), int(reverse)})
		}
		reports = append(reports, map[string]any{"Draws": draws, "Reference": candidate.Reference, "Evidence": evidence, "QualifiedSegments": qualified})
	}
	// Explicit canonical Player stimulus for the SAME scene's long-return
	// regression. This is not a roaming RNG draw or an NPC pose assignment.
	pullRequest := request
	pullRequest.WorldGoal = geometry.Vec2{X: idle[0] + 10, Y: idle[1]}
	pull, err := planner.Plan(pullRequest)
	if err != nil {
		t.Fatalf("long-return Player destination lacks source route: %v", err)
	}
	var pullPoints [][3]float32
	for i := 0; i < pull.PointCount(); i++ {
		point, e := pull.Point(i)
		if e != nil {
			t.Fatal(e)
		}
		if i > 0 {
			previous := pullPoints[i-1]
			a, b := geometry.Vec2{X: previous[0], Y: previous[1]}, geometry.Vec2{X: point[0], Y: point[1]}
			if scene.SeparateSegmentForQueryLab(scene.Identity(), a, b, pull.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab ||
				scene.SeparateSegmentForQueryLab(scene.Identity(), b, a, pull.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab {
				t.Fatal("long-return Player destination route lacks bidirectional physical separation")
			}
		}
		pullPoints = append(pullPoints, point)
	}
	// Recorded original-App136 EOF positions. Only proposal/geometry math is
	// exercised here; no simulated pose is claimed to be a World observation.
	returnRequest := request
	returnRequest.Stance = 0
	returnRequest.WorldStart = [3]float32{15156.908, 14863.381, 151.8208}
	returnRequest.WorldGoal = geometry.Vec2{X: 15153.0625, Y: 14863.756}
	returnRoute, err := planner.Plan(returnRequest)
	if err != nil {
		t.Fatalf("recorded original136 return source route: %v", err)
	}
	returnPoint, returnNext, returnSteps := returnRequest.WorldStart, 1, 0
	returnGoal := [3]float32{15153.0625, 14863.756, 151.5267}
	for sceneDistance(returnPoint, returnGoal) > 2 && returnSteps < 128 {
		step, e := returnRoute.StepFromWorldLab(returnPoint, returnNext, float32(float32(1.8)*float32(.05)))
		if e != nil || step.Arrived {
			t.Fatalf("recorded return stopped outside bound at%v next%d: arrived%v err%v", returnPoint, returnNext, step.Arrived, e)
		}
		returnPoint, returnNext = step.WorldPosition, step.NextPoint
		returnSteps++
	}
	if returnSteps == 0 || sceneDistance(returnPoint, returnGoal) > 2 {
		t.Fatal("recorded source return geometry did not reach Stop distance", returnPoint)
	}
	witness := map[string]any{"schema": "source3497-original-roaming-ground-routes-v1", "SpawnerID": 27103, "SpawnerType": 3394, "TemplateID": 3497,
		"Idle": idle, "ZoneOrigin": [2]int{14336, 13312}, "PathBlock": [2]int{59, 58}, "TerrainCell": [2]int{14, 14},
		"StaticSceneSHA": sha, "PartSelectionProfile": geometry.StaticMotionAuxiliaryProfileLab, "Reports": reports,
		"PlayerReturnPull":               map[string]any{"Purpose": "canonical CS Player input only, no NPC relocation or original roaming draw", "Points": pullPoints, "Evidence": pull.Evidence(), "BidirectionalStaticSeparation": true},
		"Recorded136ReturnProposalMath":  map[string]any{"Evidence": returnRoute.Evidence(), "Steps": returnSteps, "StopPoint": returnPoint, "WorldExecutionClaimed": false},
		"ObservedActorsOrWorldEncounter": false, "NativeRNGReplay": false, "GameplayReady": false}
	if path := os.Getenv("ZONEGO_ROAMING_RESULT"); path != "" {
		data, e := json.Marshal(witness)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, append(data, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}

// The same production preflight/planner on a different original NPC and cell.
// This proves source/route math, not a World-spawned actor or faction permission.
func TestRuntimeSharedSoloRoamingOriginalOtherCellSourceLab(t *testing.T) {
	path := os.Getenv("ZONEGO_SOLO_ROAMING_INPUTS")
	if path == "" {
		t.Skip("explicit qualified other-cell source inputs required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		Schema                string                            `json:"schema"`
		Owner                 int32                             `json:"owner_zone_id"`
		Origin                [2]float32                        `json:"zone_origin"`
		Block                 [2]int                            `json:"path_block"`
		Cell                  [2]int                            `json:"terrain_cell"`
		Spawn                 entity.Spawn                      `json:"spawn"`
		StaticSpec            geometry.StaticSceneSpecLab       `json:"static_spec"`
		Files                 map[string]entity.NavigationAsset `json:"files"`
		PopulationIdleOnly    bool                              `json:"population_idle_only"`
		OriginalSelfAreaBirth bool                              `json:"original_self_area_birth"`
		SourceCohort          []entity.Spawn                    `json:"source_cohort"`
	}
	if err = json.Unmarshal(data, &input); err != nil {
		t.Fatal(err)
	}
	protectedSource := input.Owner == 178 && input.Spawn.TemplateID == 3626 && input.Spawn.SpawnerID == 4643 && input.Spawn.SpawnerType == 3523 && input.Origin == [2]float32{14336, 13312} && input.Block == [2]int{59, 53} && input.Cell == [2]int{14, 13}
	monsterSource := input.Owner == 149 && input.Spawn.TemplateID == 1599 && (input.Spawn.SpawnerID == 36555 || input.Spawn.SpawnerID == 36552) && input.Spawn.SpawnerType == 1575 && input.Origin == [2]float32{11264, 9216} && input.Block == [2]int{50, 45} && input.Cell == [2]int{12, 11}
	unarmedSource := input.Owner == 133 && input.Spawn.TemplateID == 551 && input.Spawn.SpawnerID == 15386 && input.Spawn.SpawnerType == 530 && input.Origin == [2]float32{10240, 10240} && input.Block == [2]int{42, 48} && input.Cell == [2]int{10, 12}
	groundPointSource := input.Owner == 179 && input.Spawn == (entity.Spawn{SpawnerID: 26613, SpawnerType: 8503, TemplateID: 7648, X: 919.065, Y: 1579.15, Z: 144.64, Scale: .6}) && input.Origin == [2]float32{14336, 13312} && input.Block == [2]int{59, 58} && input.Cell == [2]int{14, 14} && input.Files["definition"].SHA256 == entity.SharedGroundSoloRoamingSourceSHA256Lab
	groundAreaBinding := input.Spawn.SpawnerID == 4905 && input.Block == ([2]int{59, 58}) ||
		input.Spawn.SpawnerID == 4904 && (input.Block == ([2]int{58, 58}) || input.Block == ([2]int{59, 58}))
	groundAreaSource := input.OriginalSelfAreaBirth && input.Owner == 179 && groundAreaBinding && input.Spawn.SpawnerType == 3712 && input.Spawn.TemplateID == 7648 && input.Origin == ([2]float32{14336, 13312}) && input.Cell == ([2]int{14, 14}) && input.Files["definition"].SHA256 == entity.SharedGroundSoloRoamingSourceSHA256Lab
	groundSource := groundPointSource || groundAreaSource
	if input.OriginalSelfAreaBirth != groundAreaSource {
		t.Fatal("explicit original self-area scope required")
	}
	groundBoarSource := input.Owner == 179 && input.Spawn == (entity.Spawn{SpawnerID: 134225, SpawnerType: 3372, TemplateID: 3475, X: 1296.18, Y: 1805.8, Z: 127.74, Scale: 1}) && input.Origin == [2]float32{14336, 13312} && input.Block == [2]int{61, 59} && input.Cell == [2]int{15, 14} && input.Files["definition"].SHA256 == entity.SharedGroundSoloRoamingSourceSHA256Lab
	if input.Schema != "source-qualified-solo-roaming-scene-v1" || !(protectedSource || monsterSource || unarmedSource || groundSource || groundBoarSource) {
		t.Fatal("different original source identity")
	}
	if input.PopulationIdleOnly && input.Spawn.SpawnerID != 36552 && !groundBoarSource && !groundAreaSource {
		t.Fatal("separately qualified original population source required")
	}
	if source, supplied := input.Files["placements"]; supplied || input.Spawn.SpawnerID == 36552 || groundSource || groundBoarSource {
		original, err := placement.Load(source.Path, source.SHA256)
		if err != nil {
			t.Fatal("original placement source required", err)
		}
		p, exists := original.Find(input.Spawn.SpawnerID)
		if !groundAreaSource && (!exists || p.SpawnerType != input.Spawn.SpawnerType || p.Area || p.PointCount != 1 || p.TriangleCount != 0 || p.PathCount != 0 || p.HasRoamingArea || input.Spawn.Member != 0 || input.Spawn.Part != 0 || input.Spawn.Table != 0) {
			t.Fatal("ordinary original singleton point required")
		}
		sourceRow, _ := original.FindRow(input.Spawn.SpawnerID)
		if _, present := original.CombatArea(sourceRow); present {
			t.Fatal("authored combat area requires its own contract")
		}
		point, exists := original.Point(int(p.PointStart))
		if !groundAreaSource && (!exists || point.Position != (placement.Vec3{X: input.Spawn.X, Y: input.Spawn.Y, Z: input.Spawn.Z}) || point.Heading != input.Spawn.Heading) {
			t.Fatal("configured descriptor differs from actual original parser point")
		}
	}
	cat, err := catalog.Load(os.Getenv("ZONEGO_GUARD_CATALOG"), "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(cat)
	if err != nil {
		t.Fatal(err)
	}
	idle := [3]float32{input.Origin[0] + input.Spawn.X, input.Origin[1] + input.Spawn.Y, input.Spawn.Z}
	nav := &entity.NavigationConfig{NetMission: input.Files["net"], Vertices: input.Files["vertices"], Terrain: input.Files["terrain"], Models: entity.NavigationAsset{Path: os.Getenv("ZONEGO_MOVEMENT_CATALOG"), SHA256: "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61"}, Block: input.Block, Cell: input.Cell, Goals: []entity.NavigationGoal{{SpawnerID: input.Spawn.SpawnerID, X: idle[0], Y: idle[1]}}}
	seed := uint32(1)
	sceneConfig := &RuntimeSceneConfig{Policy: runtimeRoaming3497Policy, Navigation: nav, StaticSource: input.Files["static"], StaticSpec: input.StaticSpec, MaxRouteDistance: 100, Roaming: &RuntimeSceneRoamingConfig{IdleSource: input.Files["definition"], LuaSeed: &seed, CrySeed: &seed}}
	if input.Files["definition"].SHA256 == entity.SharedSoloRoamingArmedSourceSHA256Lab {
		sceneConfig.Policy = runtimeReactiveRoaming3497Policy
		sceneConfig.BasicSkillID, sceneConfig.BasicMaxRange = 2, 4
	}
	if entity.IsSharedSoloRoamingFistSourceSHA256Lab(input.Files["definition"].SHA256) {
		sceneConfig.Policy = runtimeReactiveRoaming3497Policy
		sceneConfig.BasicSkillID, sceneConfig.BasicMaxRange = 2, 3
	}
	if groundAreaSource {
		sceneConfig.Roaming.SelfArea = &RuntimeSelfRoamingAreaConfig{Placements: input.Files["placements"], ZoneOrigin: input.Origin}
	}
	config := &RuntimeConfig{Profile: ZoneSceneProfile, Scene: sceneConfig, Zones: []RuntimeAssignment{{RuntimeMapping: RuntimeMapping{ZoneID: input.Owner, SpatialZoneID: uint32(input.Owner)}, Capacity: 2, Spawns: []entity.Spawn{input.Spawn}}}}
	if len(input.SourceCohort) > 0 {
		if !groundAreaSource {
			t.Fatal("source cohort requires the explicit original self-area profile")
		}
		found := false
		for _, s := range input.SourceCohort {
			if s == input.Spawn {
				found = true
			}
		}
		if !found {
			t.Fatal("qualified birth is absent from its source cohort")
		}
		config.Zones[0].Spawns = input.SourceCohort
		config.Zones[0].Capacity = len(input.SourceCohort) + 1
	}
	if err = prepareRuntimeSceneGroup(config, content); err != nil {
		t.Fatalf("actual shared source preflight: %v", err)
	}
	scene := config.sceneEnvironment.scene
	planner, err := nav.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	model, actor, radius := uint32(10), uint32(1), float32(.55)
	if groundSource {
		model, actor, radius = 219, 77, float32(2.2)*input.Spawn.Scale
	}
	if groundBoarSource {
		model, actor, radius = 312, 120, float32(1.1)*input.Spawn.Scale
	}
	request := entity.GroundRouteRequestLab{UnitID: 1, SpawnerID: input.Spawn.SpawnerID, TemplateID: input.Spawn.TemplateID, ModelID: model, Scale: input.Spawn.Scale, Stance: 1, WorldStart: idle, MaxDistance: 100, StaticScene: scene}

	drawCases := [][2]float64{{.5, .5}, {.25, .75}, {.75, .25}}
	if input.Spawn.SpawnerID == 36552 {
		if _, err := planner.PlanOriginalGroundRoamingLab(request, idle, [2]float64{1, 6}, [2]float64{.25, .75}); err == nil {
			t.Fatal("additional armed source crossed retained silo faces")
		}
		drawCases = [][2]float64{{.5, .5}, {.75, .5}, {.9, .5}}
	}
	if unarmedSource {
		// This source is outside a house. A draw towards its roof/walls MUST
		// remain blocked, although the unfiltered navigation graph has a route.
		// These explicit draw inputs test source geometry, not native RNG replay.
		if _, err := planner.PlanOriginalGroundRoamingLab(request, idle, [2]float64{1, 6}, [2]float64{.5, .5}); err == nil {
			t.Fatal("unarmed source crossed retained house faces")
		}
		drawCases = [][2]float64{{.5, .25}, {.75, .25}, {.9, .1}}
	}
	var selfArea *entity.SelfRoamingWorldAreaLab
	var outsideAreaWitness any
	if groundAreaSource {
		selfArea = config.sceneEnvironment.roamingAreas[input.Spawn.SpawnerID]
		if selfArea == nil {
			t.Fatal("original self-area was not prepared")
		}
		if scene.SeparateSegmentForQueryLab(scene.Identity(), geometry.Vec2{X: idle[0], Y: idle[1]}, geometry.Vec2{X: idle[0], Y: idle[1]}, radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab {
			t.Fatal("original self-area birth lacks qualified initial static clearance")
		}
		// Known outside source-box control, never an alternative NPC draw.
		negative := [3]float32{input.Origin[0] + 2048, input.Origin[1] + 2048, idle[2]}
		gate := &runtimeSceneRun{env: config.sceneEnvironment, spawn: input.Spawn, phase: "roaming_move", roaming: &runtimeSceneRoamingRun{reference: negative}}
		if e := gate.admitRoamingAreaDestination(); e != nil || gate.roaming.areaDecision != 1 || gate.route != nil || gate.phase != "roaming_wait_end" {
			t.Fatal("original area outside target got a route", e)
		}
		outsideAreaWitness = map[string]any{"Reference": negative, "Decision": gate.roaming.areaDecision, "NoRoute": gate.route == nil, "NativeRegistrationAccepted": false}
	}
	var reports []any
	positiveAreaRoutes := 0
	for _, draws := range drawCases {
		if selfArea != nil {
			ref, e := planner.OriginalGroundRoamingReferenceLab(idle, [2]float64{1, 6}, draws)
			if e != nil {
				t.Fatal(e)
			}
			inside, e := selfArea.ContainsWorld(ref)
			if e != nil {
				t.Fatal(e)
			}
			if !inside {
				reports = append(reports, map[string]any{"Draws": draws, "Reference": ref, "AreaDestinationDecision": 1, "NoRoute": true})
				continue
			}
		}
		candidate, e := planner.PlanOriginalGroundRoamingLab(request, idle, [2]float64{1, 6}, draws)
		if e != nil {
			diagnostic := request
			diagnostic.StaticScene = nil
			unfiltered, navigationOnlyError := planner.PlanOriginalGroundRoamingLab(diagnostic, idle, [2]float64{1, 6}, draws)
			if selfArea != nil && navigationOnlyError == nil && unfiltered.Route != nil {
				var blocked []int
				known := true
				for i := 1; i < unfiltered.Route.PointCount(); i++ {
					a, ea := unfiltered.Route.Point(i - 1)
					b, eb := unfiltered.Route.Point(i)
					if ea != nil || eb != nil {
						known = false
						break
					}
					forward := scene.SeparateSegmentForQueryLab(scene.Identity(), geometry.Vec2{X: a[0], Y: a[1]}, geometry.Vec2{X: b[0], Y: b[1]}, radius, geometry.StaticMotionEntityMaskLab)
					reverse := scene.SeparateSegmentForQueryLab(scene.Identity(), geometry.Vec2{X: b[0], Y: b[1]}, geometry.Vec2{X: a[0], Y: a[1]}, radius, geometry.StaticMotionEntityMaskLab)
					if forward == geometry.StaticSeparationUnknownLab || reverse != forward {
						known = false
						break
					}
					if forward == geometry.StaticEnclosureOverlapLab {
						blocked = append(blocked, i)
					}
				}
				if known && len(blocked) > 0 {
					// Original approach may fail against a real obstacle. Keep
					// that exact draw as a negative, never substitute a route.
					reports = append(reports, map[string]any{"Draws": draws, "Reference": unfiltered.Reference, "NoRoute": true, "QualifiedStaticOverlap": true, "BlockingSegmentIndices": blocked})
					continue
				}
			}
			if unfiltered.Route != nil && unfiltered.Route.PointCount() <= 64 {
				for i := 0; i < unfiltered.Route.PointCount(); i++ {
					point, _ := unfiltered.Route.Point(i)
					t.Logf("unfiltered diagnostic point%d=%v (not acceptance)", i, point)
				}
			}
			t.Fatalf("other original template draw%v: %v; diagnostic without static (not acceptance): %v", draws, e, navigationOnlyError)
		}
		if selfArea != nil {
			positiveAreaRoutes++
		}
		evidence := candidate.Route.Evidence()
		if evidence.Agent.ModelID != model || evidence.Agent.ActorModelID != actor || evidence.Agent.Radius != radius {
			t.Fatal("other original agent dimensions changed", evidence.Agent)
		}
		var points [][3]float32
		for i := 0; i < candidate.Route.PointCount(); i++ {
			point, e := candidate.Route.Point(i)
			if e != nil {
				t.Fatal(e)
			}
			if i > 0 {
				prev := points[i-1]
				a, b := geometry.Vec2{X: prev[0], Y: prev[1]}, geometry.Vec2{X: point[0], Y: point[1]}
				if scene.SeparateSegmentForQueryLab(scene.Identity(), a, b, evidence.Agent.Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab || scene.SeparateSegmentForQueryLab(scene.Identity(), b, a, evidence.Agent.Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab {
					t.Fatal("other-cell original route lacks bidirectional static separation")
				}
			}
			points = append(points, point)
		}
		reports = append(reports, map[string]any{"Draws": draws, "Reference": candidate.Reference, "Evidence": evidence, "Points": points, "BidirectionalStaticSeparation": true})
	}
	if selfArea != nil && positiveAreaRoutes == 0 {
		t.Fatal("original area has no admitted probe route")
	}
	annotateArea := func(witness map[string]any) {
		if groundAreaSource {
			witness["SelfArea"] = map[string]any{"Name": selfArea.Name(), "PositiveRoutes": positiveAreaRoutes, "OutsideNegative": outsideAreaWitness, "BorrowedOriginalVertices": true, "NativeRegistrationAccepted": false}
		}
		if len(input.SourceCohort) > 0 {
			witness["SourceCohort"] = input.SourceCohort
			witness["SourceCohortPrepared"] = true
			witness["SourceCohortSharedAreaBindings"] = len(config.sceneEnvironment.roamingAreas)
			witness["SourceCohortActualActors"] = 0
		}
	}
	if input.PopulationIdleOnly {
		// A population idle-source qualification does not need a Character
		// destination and MUST NOT be passed off as a translated-return witness.
		witness := map[string]any{"schema": "shared-solo-original-roaming-ground-routes-v1", "Spawn": input.Spawn, "OwnerZoneID": input.Owner, "Idle": idle, "ZoneOrigin": input.Origin, "PathBlock": input.Block, "TerrainCell": input.Cell, "StaticSceneSHA": input.Files["static"].SHA256, "SourcePolicy": sceneConfig.Policy, "DefinitionSHA": input.Files["definition"].SHA256, "Reports": reports, "PopulationIdleOnly": true, "PlayerReturnPull": nil, "OriginalPlacementVerified": true, "ObservedActorsOrWorldEncounter": false, "NativeRNGReplay": false, "GameplayReady": false}
		annotateArea(witness)
		if path := os.Getenv("ZONEGO_SOLO_ROAMING_RESULT"); path != "" {
			b, e := json.Marshal(witness)
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(path, append(b, '\n'), 0600); e != nil {
				t.Fatal(e)
			}
		}
		return
	}
	pullRequest := request
	pullRequest.WorldGoal = geometry.Vec2{X: idle[0] + 10, Y: idle[1]}
	pull, err := planner.Plan(pullRequest)
	var pullSourceNode int32
	if err != nil {
		// This is an explicit Player-input destination, never a substituted
		// native NPC draw. Select a bounded nearby ORIGINAL graph center;
		// every proposal still passes the unchanged ground/static planner.
		graph, e := geometry.LoadNetMission(input.Files["net"].Path, input.Files["net"].SHA256)
		if e != nil {
			t.Fatal(e)
		}
		attempts := 0
		minPull, maxPull := float64(16), float64(20)
		if unarmedSource || input.Spawn.SpawnerID == 36552 {
			// Bounded Player stimulus in this narrow street, still beyond the
			// native 2m return Stop band. Actual translated return must also be
			// demonstrated by World; this source witness grants no acceptance.
			minPull, maxPull = 8, 12
		}
		for row := 0; row < graph.NodeCount() && attempts < 64; row++ {
			node, e := graph.Node(row)
			if e != nil {
				t.Fatal(e)
			}
			if node.Type != 2 {
				continue
			}
			goal := geometry.Vec2{X: float32(input.Block[0]*256) + node.Pos.X, Y: float32(input.Block[1]*256) + node.Pos.Y}
			dx, dy := float64(goal.X-idle[0]), float64(goal.Y-idle[1])
			if d := dx*dx + dy*dy; d < minPull*minPull || d > maxPull*maxPull {
				continue
			}
			attempts++
			pullRequest.WorldGoal = goal
			pull, err = planner.Plan(pullRequest)
			if err == nil {
				pullSourceNode = node.ID
				break
			}
		}
	}
	if err != nil {
		t.Fatalf("bounded original-node Player destination lacks source route: %v", err)
	}
	var pullPoints [][3]float32
	for i := 0; i < pull.PointCount(); i++ {
		point, e := pull.Point(i)
		if e != nil {
			t.Fatal(e)
		}
		if i > 0 {
			previous := pullPoints[i-1]
			a, b := geometry.Vec2{X: previous[0], Y: previous[1]}, geometry.Vec2{X: point[0], Y: point[1]}
			if scene.SeparateSegmentForQueryLab(scene.Identity(), a, b, pull.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab ||
				scene.SeparateSegmentForQueryLab(scene.Identity(), b, a, pull.Agent().Radius, geometry.StaticMotionEntityMaskLab) != geometry.StaticEnclosuresSeparatedLab {
				t.Fatal("long-return Player destination route lacks bidirectional physical separation")
			}
		}
		pullPoints = append(pullPoints, point)
	}
	witness := map[string]any{"schema": "shared-solo-original-roaming-ground-routes-v1", "Spawn": input.Spawn, "OwnerZoneID": input.Owner, "Idle": idle, "ZoneOrigin": input.Origin, "PathBlock": input.Block, "TerrainCell": input.Cell, "StaticSceneSHA": input.Files["static"].SHA256, "SourcePolicy": sceneConfig.Policy, "DefinitionSHA": input.Files["definition"].SHA256, "PlayerReturnPull": map[string]any{"Points": pullPoints, "Evidence": pull.Evidence(), "BidirectionalStaticSeparation": true, "Purpose": "canonical Player input only; no NPC pose or native RNG replay", "SourceNativeNodeID": pullSourceNode}, "Reports": reports, "ObservedActorsOrWorldEncounter": false, "NativeRNGReplay": false, "GameplayReady": false}
	annotateArea(witness)
	if path := os.Getenv("ZONEGO_SOLO_ROAMING_RESULT"); path != "" {
		b, e := json.Marshal(witness)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
