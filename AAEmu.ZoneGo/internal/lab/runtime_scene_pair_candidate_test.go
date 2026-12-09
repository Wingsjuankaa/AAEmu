package lab

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func TestRuntimeStaticPartCandidateFencesCanonicalActorPairLab(t *testing.T) {
	if os.Getenv("ZONEGO_STATIC_PART_CELL") == "" || os.Getenv("ZONEGO_OBSTACLE_CGF") == "" {
		t.Skip("optional original static part sources not supplied")
	}
	source, err := geometry.LoadFreshStaticMeshPart137Lab(geometry.FreshStaticMeshPartFilesLab{Cell: os.Getenv("ZONEGO_STATIC_PART_CELL"), CGF: os.Getenv("ZONEGO_OBSTACLE_CGF"), Material: "../geometry/testdata/aa10-obstacle-material-source.mtl", Surfaces: "../geometry/testdata/aa10-obstacle-surface-source.xml"})
	if err != nil {
		t.Fatal(err)
	}
	f := newPopulationFixtureProfile(t, false, wire.GoActorProfileWorldSceneV6, wire.GoActorWorldSceneFeaturesV6)
	f.request(t, 0)
	npc := f.commit(t, 1, 0)
	data, err := os.ReadFile("../wire/testdata/player-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var players struct {
		Fixtures []struct {
			Hex string `json:"body_hex"`
		}
	}
	if err = json.Unmarshal(data, &players); err != nil || len(players.Fixtures) == 0 {
		t.Fatal(err)
	}
	body, err := hex.DecodeString(players.Fixtures[0].Hex)
	if err != nil {
		t.Fatal(err)
	}
	p, err := wire.DecodeUnitStatePlayer(body)
	if err != nil {
		t.Fatal(err)
	}
	ctx := wire.GoActorContext{Epoch: f.ticket.ActorEpoch, Token: 2, Revision: 1, ID: p.ID, Kind: wire.GoActorCharacter, Operation: wire.GoActorBegin, SnapshotSHA256: sha256.Sum256(body)}
	cbytes, err := wire.EncodeGoActorContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, frame := range []wire.Frame{{Opcode: wire.GoActorContextOpcode, Body: cbytes[:]}, {Opcode: 7, Body: body}} {
		if _, err = f.owner.Handle(f.ticket, runtimeowner.SideActor, frame, 0); err != nil {
			t.Fatal(err)
		}
	}
	player, ok := f.owner.Lookup(p.ID)
	if !ok {
		t.Fatal("canonical Player absent")
	}
	info, _ := source.Info()
	center := info.Frame.Position
	positions := [2][3]float32{{float32(center.X + 40), center.Y, center.Z}, {float32(center.X - 40), center.Y, center.Z}}
	observe := func(a entity.GoActorView, sequence, revision, previous uint64, position [3]float32) {
		obs := wire.ActorObservation{Epoch: f.ticket.ActorEpoch, ZoneID: f.ticket.ZoneID, InstanceID: f.ticket.ActorInstanceID, Sequence: sequence, WorldStateRevision: revision, PreviousStateRevision: previous,
			Actor: wire.WorldThreatLife{Token: a.Context.Token, ID: a.Ref.ID, Kind: a.Ref.Kind, SnapshotSHA256: a.Context.SnapshotSHA256}, State: wire.ActorObservationState{RuntimeWorldID: f.ticket.RuntimeWorldID, CoordinateFrame: wire.ActorObservationWorldFrame, Flags: wire.ActorObservationVisible, HP: 100, MP: 100, Scale: 1, WorldPosition: position}}
		b, err := wire.EncodeActorObservation(obs)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.owner.Handle(f.ticket, runtimeowner.SideActor, wire.Frame{Opcode: wire.ActorObservationOpcode, Body: b[:]}, 0); err != nil {
			t.Fatal(err)
		}
	}
	observe(npc, 1, 1, 0, positions[0])
	observe(player, 2, 1, 0, positions[1])
	pair, err := f.owner.CaptureScenePairLab(f.ticket, npc.Ref, player.Ref)
	if err != nil {
		t.Fatal(err)
	}
	f.scene.environment = &runtimeSceneEnvironment{scene: staticPartTestSourceSetLab(t), staticRaySource: source}
	if err = f.scene.installStaticPart(f.ticket); err != nil {
		t.Fatal(err)
	}
	defer f.scene.close()
	//Controlled RAW positional ray, explicitly not an original native Aim ray.
	//This test demonstrates identity/revision fencing with original geometry;
	//it does not qualify spheres, range/modifiers, World collision or AI use.
	q := geometry.FreshStaticMeshPartQueryLab{Ray: geometry.PhysicalRayIEEE{Origin: geometry.Vec3{X: positions[0][0], Y: positions[0][1], Z: positions[0][2]}, Delta: geometry.Vec3{X: -80}}, RayFlags: 0x2048f, RetainedDistance32: 80, TriangleBudget: 1724}
	result, found, err := f.scene.staticPart.pairCandidate(f.owner, f.ticket, pair, q)
	if err != nil || !found || result.Pair.Caster != npc.Ref || result.Pair.Target != player.Ref || result.ExcludedActors != ([2]entity.GoActorRef{npc.Ref, player.Ref}) || result.Pair.Witness != pair.Witness() {
		t.Fatal("current pair candidate not bound", result, found, err)
	}
	// Same canonical owner and original installed obstacle; the World response
	// below is an explicit controlled transport fixture, not a live capture.
	state := &runtimeSceneRun{npc: npc.Ref, staticPart: f.scene.staticPart}
	f.scene.states = map[entity.GoActorRef]*runtimeSceneRun{npc.Ref: state}
	readFrame, sent, ready, blocked, err := state.prepareAim(f.owner, f.ticket, player.Ref, 0)
	if err != nil || !sent || ready || blocked || readFrame.Opcode != wire.AimPairRequestOpcodeLab {
		t.Fatal("controller must request the actual World Aim pair", sent, ready, blocked, err)
	}
	if _, sent, ready, blocked, err := state.prepareAim(f.owner, f.ticket, player.Ref, 0); err != nil || sent || ready || blocked {
		t.Fatal("controller duplicated its pending read", sent, ready, blocked, err)
	}
	if err != nil {
		t.Fatal(err)
	}
	request, err := wire.DecodeAimPairRequestLab(readFrame.Body)
	if err != nil {
		t.Fatal(err)
	}
	sphere := func(pos [3]float32, model, actor uint32) wire.AimSphereLab {
		return wire.AimSphereLab{ModelID: model, ActorModelID: actor, DefinitionHeightWord: 0x3fc00000, DefinitionRadiusWord: 0x3f000000,
			XWord: math.Float32bits(pos[0]), YWord: math.Float32bits(pos[1]), ZWord: math.Float32bits(pos[2] + 1.5), RadiusWord: 0x3f000000, PoseDomain: 1}
	}
	response := wire.AimPairResponseLab{Request: request, RequestSHA256: sha256.Sum256(readFrame.Body), Available: true, CasterSphere: sphere(positions[0], 10, 1), TargetSphere: sphere(positions[1], 18, 9)}
	responseBytes, err := wire.EncodeAimPairResponseLab(response)
	if err != nil {
		t.Fatal(err)
	}
	step, err := f.owner.Handle(f.ticket, runtimeowner.SideActor, wire.Frame{Opcode: wire.AimPairResponseOpcodeLab, Body: responseBytes[:]}, 0)
	if err != nil || !step.HasAimPairRead || !step.AimPairRead.Available {
		t.Fatal(step, err)
	}
	f.scene.acceptAimRead(step.AimPairRead)
	for i := 0; i < 2; i++ {
		_, sent, ready, blocked, err := state.prepareAim(f.owner, f.ticket, player.Ref, 0)
		if err != nil || sent || !ready || !blocked || !state.aimChecked {
			t.Fatal("controller must consume the positive without inventing skill range", sent, ready, blocked, err)
		}
	}
	if _, pending := f.owner.ActionDeadline(); pending {
		t.Fatal("read/query issued a gameplay action")
	}
	// Controlled effective range/angle, not inferred from a template. A bogus
	// caller shape must not replace the qualified read's exact sphere values.
	input := entity.AISphereGeometryInputLab{Source: entity.AIAimSphereLab{Radius: float32(math.NaN())}, RangeKnown: true, RangeWords: entity.AISequenceRangeWordsLab{Maximum32: 100},
		DefinitionKnown: true, Definition: entity.AISkillGeometryDefinitionLab{SkillType: 1, CheckObstacle: true, SourceRowSHA256: [32]byte{1}}, AngleKnown: true, EffectiveAngle32: 360}
	aimResult, err := f.scene.staticPart.aimGeometryCandidate(f.owner, f.ticket, step.AimPairRead.Binding, input, 80, 1724)
	if err != nil || !aimResult.HasQuery || !aimResult.HasCandidate || !aimResult.Geometry.Known || aimResult.Geometry.NativeGeometryCode != 0x0c || aimResult.Static.Candidate.Route.Length == 0 || !aimResult.Static.Candidate.Selection.Opaque ||
		aimResult.Query.Origin[2] != positions[0][2]+1.5 || aimResult.Query.Delta[0] != -79.5 || aimResult.Static.Pair.Witness != pair.Witness() ||
		aimResult.Query.EntityMask != 7 || !aimResult.Query.ExcludeSourceAndTarget {
		t.Fatal("current original static source must block the Aim surface query", aimResult, err)
	}
	// Incomplete geometry coverage/budget cannot be called Clear. These
	// controls reuse the same live pair; no substitute ray/shape is injected.
	missing := *f.scene.staticPart
	missing.lease = nil
	for _, control := range []struct {
		part   *runtimeSceneStaticPart
		budget int
	}{{&missing, 1724}, {f.scene.staticPart, 1}} {
		rejected, e := control.part.aimGeometryCandidate(f.owner, f.ticket, step.AimPairRead.Binding, input, 80, control.budget)
		if !errors.Is(e, entity.ErrAISequenceUnsupportedLab) || rejected.Geometry.Known || rejected.HasCandidate {
			t.Fatal("unknown/missing geometry became a verdict", rejected, e)
		}
	}
	observe(player, 3, 2, 1, positions[1])
	if result, err := f.scene.staticPart.aimGeometryCandidate(f.owner, f.ticket, step.AimPairRead.Binding, input, 80, 1724); err == nil || result != (runtimeSceneAimStaticCandidate{}) {
		t.Fatal("stale Aim reused", result, err)
	}
	if result, found, err := f.scene.staticPart.pairCandidate(f.owner, f.ticket, pair, q); err == nil || found || result != (runtimeScenePairStaticCandidate{}) {
		t.Fatal("stale pair published a candidate", result, found, err)
	}
	// A newer H4 invalidates even an unchanged pose and cached positive.
	newRead, sent, ready, blocked, err := state.prepareAim(f.owner, f.ticket, player.Ref, 0)
	if err != nil || !sent || ready || blocked || state.aimBlocked {
		t.Fatal("controller reused an older positive", sent, ready, blocked, err)
	}
	newRequest, err := wire.DecodeAimPairRequestLab(newRead.Body)
	if err != nil {
		t.Fatal(err)
	}
	unavailableBytes, err := wire.EncodeAimPairResponseLab(wire.AimPairResponseLab{Request: newRequest, RequestSHA256: sha256.Sum256(newRead.Body)})
	if err != nil {
		t.Fatal(err)
	}
	unavailable, err := f.owner.Handle(f.ticket, runtimeowner.SideActor, wire.Frame{Opcode: wire.AimPairResponseOpcodeLab, Body: unavailableBytes[:]}, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.scene.acceptAimRead(unavailable.AimPairRead)
	for i := 0; i < 2; i++ {
		if _, sent, ready, blocked, err := state.prepareAim(f.owner, f.ticket, player.Ref, 0); err != nil || sent || ready || blocked {
			t.Fatal("unavailable read must wait for a new witness", sent, ready, blocked, err)
		}
	}
	current, err := f.owner.CaptureScenePairLab(f.ticket, npc.Ref, player.Ref)
	if err != nil {
		t.Fatal(err)
	}
	ctx.Operation, ctx.Revision = wire.GoActorRetire, 2
	cbytes, err = wire.EncodeGoActorContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.owner.Handle(f.ticket, runtimeowner.SideActor, wire.Frame{Opcode: wire.GoActorContextOpcode, Body: cbytes[:]}, 0); err != nil {
		t.Fatal(err)
	}
	f.scene.forget(player.Ref)
	if state.aimRequested.Available || state.aimTarget != (entity.GoActorRef{}) || state.aimRead.Available || state.aimBlocked {
		t.Fatal("retired target retained its Aim read")
	}
	if result, found, err := f.scene.staticPart.pairCandidate(f.owner, f.ticket, current, q); err == nil || found || result != (runtimeScenePairStaticCandidate{}) {
		t.Fatal("retired counterpart produced a candidate", result, found, err)
	}
}

// Original source preparation only, not observed actors or World movement.
// The actual application must recapture Aim/height and retain its normal gates.
func TestRuntimeSceneOriginal142MotionCorridorLab(t *testing.T) {
	root := os.Getenv("ZONEGO_ROUTE142_INPUTS")
	if root == "" {
		// This existing proof runner supplies the original second sources when
		// their opt-in scene is under validation; ordinary source-free tests do not.
		t.Skip("optional original142 motion source not supplied")
	}
	staticSHA := os.Getenv("ZONEGO_ROUTE142_STATIC_SHA")
	config := &RuntimeSceneConfig{StaticSource: entity.NavigationAsset{Path: os.Getenv("ZONEGO_ROUTE142_STATIC"), SHA256: staticSHA},
		StaticSpec: geometry.StaticSceneSpecLab{PartSelectionProfile: os.Getenv("ZONEGO_ROUTE142_PART_SELECTION_PROFILE"), SHA256: staticSHA, Records: 1757, Parts: 2858,
			WorldMin: geometry.Vec2{X: 14336, Y: 14336}, WorldMax: geometry.Vec2{X: 15360, Y: 15360}, QueryEntityMask: geometry.StaticMotionEntityMaskLab}}
	scene, raySource, err := prepareRuntimeSceneStaticSources(config)
	if err != nil || raySource != nil || scene == nil {
		t.Fatal("actual second Scene source preparation", err)
	}
	c, err := catalog.Load(os.Getenv("ZONEGO_GUARD_CATALOG"), "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(c)
	if err != nil {
		t.Fatal(err)
	}
	nav := &entity.NavigationConfig{
		NetMission: entity.NavigationAsset{Path: filepath.Join(root, "056_058/netmission0.bai"), SHA256: "2e79f6470321fec5c1ecc4a827d1802fd41b3731be8126530244376225119df8"},
		Vertices:   entity.NavigationAsset{Path: filepath.Join(root, "056_058/vertsmission0.bai"), SHA256: "84a9b8c7ccb20e722ef5b47eac6f5b2c74c06b25bddb0320152907a75e4fcccd"},
		Terrain:    entity.NavigationAsset{Path: filepath.Join(root, "014_014/heightmap.dat"), SHA256: "9f5e5041a37ae877f8d2aa59a9967eb860530f0b34307b3ec524d407bf8348e0"},
		Models:     entity.NavigationAsset{Path: os.Getenv("ZONEGO_MOVEMENT_CATALOG"), SHA256: "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61"},
		Block:      [2]int{56, 58}, Cell: [2]int{14, 14}, Goals: []entity.NavigationGoal{{SpawnerID: 100203, X: 14461, Y: 14934}}}
	motion := entity.LabMotion{Navigation: nav}
	if err := motion.PrepareNavigation(content); err != nil {
		t.Fatal(err)
	}
	planner, err := nav.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	request := entity.GroundRouteRequestLab{UnitID: 1, SpawnerID: 100203, TemplateID: 8172, ModelID: 10, Scale: 1.05, Stance: 1,
		WorldStart: [3]float32{14451, 14934, 161.64755249023438}, WorldGoal: geometry.Vec2{X: 14461, Y: 14934}, MaxDistance: 100, StaticScene: scene}
	forward, err := planner.Plan(request)
	if err != nil {
		t.Fatal("actual second Scene planner did not admit original source", err)
	}
	last, err := forward.Point(forward.PointCount() - 1)
	if err != nil {
		t.Fatal(err)
	}
	backRequest := request
	backRequest.WorldStart, backRequest.WorldGoal = last, (geometry.Vec2{X: request.WorldStart[0], Y: request.WorldStart[1]})
	back, err := planner.Plan(backRequest)
	if err != nil {
		t.Fatal("actual second Scene return planner", err)
	}
	var grounded [][3]float32
	for i := 0; i < forward.PointCount(); i++ {
		p, err := forward.Point(i)
		if err != nil {
			t.Fatal(err)
		}
		grounded = append(grounded, p)
	}
	evidence, returned := forward.Evidence(), back.Evidence()
	if len(evidence.Route.NodeIDs) == 0 || evidence.Route.Distance > 100 || returned.Route.Distance > 100 || evidence.Agent.Radius != float32(.5775) {
		t.Fatal("second source route/agent mismatch", evidence, returned)
	}
	var f, b []int
	for i := 1; i < len(evidence.Route.Points); i++ {
		a, z := evidence.Route.Points[i-1], evidence.Route.Points[i]
		ff := scene.SeparateSegmentForQueryLab(scene.Identity(), a, z, evidence.Agent.Radius, geometry.StaticMotionEntityMaskLab)
		bb := scene.SeparateSegmentForQueryLab(scene.Identity(), z, a, evidence.Agent.Radius, geometry.StaticMotionEntityMaskLab)
		if ff != geometry.StaticEnclosuresSeparatedLab || bb != ff {
			t.Fatal("second source WORLD rounded segment unqualified", ff, bb)
		}
		f, b = append(f, int(ff)), append(b, int(bb))
	}
	witness := map[string]any{"schema": "source142-scene-motion-corridor-v1", "Input": map[string]any{
		"Start": request.WorldStart, "Goal": last, "Radius": evidence.Agent.Radius, "TemplateID": 8172, "ModelID": 10, "SpawnerID": 100203,
		"PathBlock": [2]int{56, 58}, "TerrainCell": [2]int{14, 14}, "ZoneOrigin": [3]int{12288, 13312, 0}, "StaticSceneSHA": staticSHA,
		"NetSHA": nav.NetMission.SHA256, "VertexSHA": nav.Vertices.SHA256, "TerrainSHA": nav.Terrain.SHA256},
		"Evidence": evidence, "ReturnRoute": returned.Route, "TerrainPoints": grounded, "Forward": f, "Reverse": b,
		"ConfiguredStaticSetSeparated": true, "QueryEntityMask": geometry.StaticMotionEntityMaskLab, "ObservedActorsOrWorldEncounter": false, "GameplayReady": false}
	if path := os.Getenv("ZONEGO_ROUTE142_RESULT"); path != "" {
		data, err := json.Marshal(witness)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(data, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRuntimeSceneOriginal137CorridorLab(t *testing.T) {
	root := os.Getenv("ZONEGO_ROUTE137_INPUTS")
	if root == "" {
		t.Skip("optional original137 corridor sources not supplied")
	}
	g, err := geometry.LoadNetMission(filepath.Join(root, "netmission0.bai"), "3d96b098c8cfb072cb1f9edf8590cfcd175a3c62c7ac8e81da72150a0580b8c8")
	if err != nil {
		t.Fatal(err)
	}
	vertices, err := geometry.LoadVertices(filepath.Join(root, "vertsmission0.bai"), "9241f45e471989b5f65056a41787b00ccb3dd5c16adfc2a04847f3b97ca36ceb")
	if err != nil {
		t.Fatal(err)
	}
	mesh, coverage, err := geometry.NewTriangleProfile(g, vertices)
	if err != nil {
		t.Fatal(err)
	}
	if coverage.TriangleNodes != 1248 || coverage.ExcludedInvalidCenters != 2 {
		t.Fatal(coverage)
	}
	staticSHA := "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b"
	staticConfig := &RuntimeSceneConfig{StaticSource: entity.NavigationAsset{Path: filepath.Join(root, "static.json"), SHA256: staticSHA}, StaticSpec: geometry.StaticSceneSpecLab{SHA256: staticSHA, Records: 580, Parts: 1024, WorldMin: geometry.Vec2{X: 15360, Y: 14336}, WorldMax: geometry.Vec2{X: 16384, Y: 15360}}, FreshStaticPart137: &geometry.FreshStaticMeshPartFilesLab{Cell: os.Getenv("ZONEGO_STATIC_PART_CELL"), CGF: os.Getenv("ZONEGO_OBSTACLE_CGF"), Material: "../geometry/testdata/aa10-obstacle-material-source.mtl", Surfaces: "../geometry/testdata/aa10-obstacle-surface-source.xml"}}
	scene, source, err := prepareRuntimeSceneStaticSources(staticConfig)
	if err != nil {
		t.Fatal("actual Scene source preparation failed", err)
	}
	if source == nil || scene.SeparateSegment(scene.Identity(), geometry.Vec2{X: 15572, Y: 14918}, geometry.Vec2{X: 15572, Y: 14918}, .5775) != geometry.StaticEnclosuresSeparatedLab {
		t.Fatal("actual Scene omitted its installed source footprint")
	}
	bad := *staticConfig
	bad.StaticSpec.SHA256 = "bad"
	if sc, src, e := prepareRuntimeSceneStaticSources(&bad); e == nil || sc != nil || src != nil {
		t.Fatal("source mismatch published partial geometry")
	}

	heights, err := geometry.LoadHeightmap(filepath.Join(root, "heightmap.dat"), "a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5")
	if err != nil {
		t.Fatal(err)
	}
	terrain, err := geometry.NewTerrainSurface(heights)
	if err != nil {
		t.Fatal(err)
	}
	scope := [32]byte{1}
	lease, err := geometry.NewFreshStaticMeshPartLeaseLab(source, scope)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	testOriginalSceneRouteFailureRecovery(t, root, scene, terrain, staticConfig)
	origin := geometry.Vec2{X: 15360, Y: 14848}
	q := mesh.NewQuery()
	foundRoute := false
	// Fixed original source pair: both directed corridors are admitted.
	pairs := [][2]geometry.Vec2{{{X: 15572, Y: 14918}, {X: 15582, Y: 14920}}}
	positiveCount := 0
	for _, pair := range pairs {
		a, b := pair[0], pair[1]
		ah, aok := terrain.At(a.X-15360, a.Y-14336)
		bh, bok := terrain.At(b.X-15360, b.Y-14336)
		if !aok || !bok {
			t.Fatal("candidate terrain unavailable", pair)
		}
		// Definitions1.5/.55 and scales1.05/1 are the original World captures113;
		// these derived setup spheres are NOT claimed as a live actor read.
		modelHeight := float32(float64(float32(1.5)) * float64(float32(1.05)))
		caster := entity.AIAimSphereLab{Center: [3]float32{a.X, a.Y, float32(float64(modelHeight) + float64(ah.Height))}, Radius: float32(float32(.55) * float32(1.05))}
		target := entity.AIAimSphereLab{Center: [3]float32{b.X, b.Y, bh.Height + 1.5}, Radius: .55}
		ray, hasRay, re := entity.BuildAIAimSurfaceRayLab(caster, target, false)
		if re != nil || !hasRay {
			t.Fatal(ray, hasRay, re)
		}
		hit, positive, he := lease.Candidate(scope, geometry.FreshStaticMeshPartQueryLab{Ray: geometry.PhysicalRayIEEE{Origin: geometry.Vec3{X: ray.Origin[0], Y: ray.Origin[1], Z: ray.Origin[2]}, Delta: geometry.Vec3{X: ray.Delta[0], Y: ray.Delta[1], Z: ray.Delta[2]}}, RayFlags: ray.RayFlags, RetainedDistance32: geometry.InitialSkillRayRetainedDistanceIEEELab(), TriangleBudget: 1724})
		if he != nil {
			t.Fatal(he)
		}
		if !positive {
			continue
		}
		route, pe := q.RouteOnMeshSeparatedLab(mesh, geometry.Vec2{X: a.X - origin.X, Y: a.Y - origin.Y}, geometry.Vec2{X: b.X - origin.X, Y: b.Y - origin.Y}, geometry.RoutePolicy{Radius: .5775, MaxVisited: coverage.TriangleNodes}, scene, origin)
		if positive {
			positiveCount++
			t.Logf("positive candidate=%v heights=%g/%g triangle=%d route=%g/%v nodes=%v points=%v", pair, ah.Height, bh.Height, hit.Contact.Candidate.Triangle, route.Distance, pe, route.NodeIDs, route.Points)
		}
		feetDistance := sceneDistance([3]float32{a.X, a.Y, ah.Height}, [3]float32{b.X, b.Y, bh.Height})
		if pe == nil && route.Distance <= 100 && positive && he == nil && feetDistance <= 25 {
			if !hit.Selection.Opaque || hit.Route.Length == 0 || hit.Contact.Candidate.Triangle != 321 {
				t.Fatal("original static positive changed", hit)
			}
			back, err := q.RouteOnMeshSeparatedLab(mesh, geometry.Vec2{X: b.X - origin.X, Y: b.Y - origin.Y}, geometry.Vec2{X: a.X - origin.X, Y: a.Y - origin.Y}, geometry.RoutePolicy{Radius: .5775, MaxVisited: coverage.TriangleNodes}, scene, origin)
			if err != nil || back.Distance > 100 {
				t.Fatal("fixed original return corridor not admitted", back.Distance, err)
			}
			worldRoute := func(route geometry.Route2D) (geometry.Route2D, [][3]float32, []int, []int) {
				var grounded [][3]float32
				for i := range route.Points {
					p := &route.Points[i]
					p.X += origin.X
					p.Y += origin.Y
					h, ok := terrain.At(p.X-15360, p.Y-14336)
					if !ok {
						t.Fatal("route leaves supported original terrain")
					}
					grounded = append(grounded, [3]float32{p.X, p.Y, h.Height})
				}
				var forward, reverse []int
				for i := 1; i < len(route.Points); i++ {
					f := scene.SeparateSegment(scene.Identity(), route.Points[i-1], route.Points[i], .5775)
					r := scene.SeparateSegment(scene.Identity(), route.Points[i], route.Points[i-1], .5775)
					if f != geometry.StaticEnclosuresSeparatedLab || r != geometry.StaticEnclosuresSeparatedLab {
						t.Fatal("WORLD rounding invalidated corridor", i, f, r)
					}
					forward = append(forward, int(f))
					reverse = append(reverse, int(r))
				}
				return route, grounded, forward, reverse
			}
			world, grounded, forward, reverse := worldRoute(route)
			returnWorld, returnGrounded, _, _ := worldRoute(back)
			witness := map[string]any{
				"schema":   "source137-scene-corridor-v1",
				"Input":    map[string]any{"Start": [3]float32{a.X, a.Y, ah.Height}, "Goal": [3]float32{b.X, b.Y, bh.Height}, "Radius": float32(.5775), "Height": modelHeight, "Scale": float32(1.05), "TemplateID": 8172, "ModelID": 10, "SpawnerID": 100200, "PathBlock": [2]int{60, 58}, "TerrainCell": [2]int{15, 14}, "ZoneOrigin": [3]int{14336, 13312, 0}, "StaticSceneSHA": "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b", "NetSHA": "3d96b098c8cfb072cb1f9edf8590cfcd175a3c62c7ac8e81da72150a0580b8c8", "VertexSHA": "9241f45e471989b5f65056a41787b00ccb3dd5c16adfc2a04847f3b97ca36ceb", "TerrainSHA": "a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5"},
				"Evidence": map[string]any{"Route": world, "Coverage": coverage}, "ReturnRoute": returnWorld, "TerrainPoints": grounded, "ReturnTerrainPoints": returnGrounded, "Forward": forward, "Reverse": reverse,
				"ConfiguredStaticSetSeparated": true, "Source137OpaquePositive": true, "Source137Triangle": hit.Contact.Candidate.Triangle, "Source137Query": ray, "AcquisitionDistance": feetDistance,
				"ObservedActorsOrWorldEncounter": false, "GameplayReady": false,
				"RouteUnavailableControlGoal": [3]float32{15570, 14920, 148.62347}, "RouteUnavailableControlReason": "no_route",
			}
			if output := os.Getenv("ZONEGO_ROUTE137_RESULT"); output != "" {
				data, err := json.Marshal(witness)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(output, append(data, '\n'), 0600); err != nil {
					t.Fatal(err)
				}
			}
			foundRoute = true
			break
		}
	}
	if !foundRoute {
		t.Fatalf("fixed original137 corridor not admitted: pairs=%d positives=%d", len(pairs), positiveCount)
	}
}

// Actual original catalogs/mesh/terrain and the same Scene planning path.
// The controlled observations below are not a live World encounter claim.
func testOriginalSceneRouteFailureRecovery(t *testing.T, root string, scene *geometry.CompiledStaticSceneLab, terrain *geometry.TerrainSurface, staticConfig *RuntimeSceneConfig) {
	c, err := catalog.Load(os.Getenv("ZONEGO_GUARD_CATALOG"), "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if err != nil {
		t.Fatal(err)
	}
	content, err := entity.NewContent(c)
	if err != nil {
		t.Fatal(err)
	}
	n := &entity.NavigationConfig{
		NetMission: entity.NavigationAsset{Path: filepath.Join(root, "netmission0.bai"), SHA256: "3d96b098c8cfb072cb1f9edf8590cfcd175a3c62c7ac8e81da72150a0580b8c8"},
		Vertices:   entity.NavigationAsset{Path: filepath.Join(root, "vertsmission0.bai"), SHA256: "9241f45e471989b5f65056a41787b00ccb3dd5c16adfc2a04847f3b97ca36ceb"},
		Terrain:    entity.NavigationAsset{Path: filepath.Join(root, "heightmap.dat"), SHA256: "a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5"},
		Models:     entity.NavigationAsset{Path: os.Getenv("ZONEGO_MOVEMENT_CATALOG"), SHA256: "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61"},
		Block:      [2]int{60, 58}, Cell: [2]int{15, 14}, Goals: []entity.NavigationGoal{{SpawnerID: 100200, X: 15582, Y: 14920}}}
	motion := entity.LabMotion{Navigation: n}
	if err := motion.PrepareNavigation(content); err != nil {
		t.Fatal(err)
	}
	// Preparation-only two assignments over the same real source; this is not
	// proof of two distinct live spatial zones. Different scene scopes must not
	// overwrite one another, while the motion source remains shared in Content.
	firstConfig := *staticConfig
	firstConfig.Navigation = n
	firstConfig.Policy = "world-basic2-front-guard8172-lab-v1"
	firstConfig.BasicSkillID = 2
	firstConfig.BasicMaxRange = 4
	firstConfig.MaxRouteDistance = 100
	secondNav := *n
	secondNav.Goals = []entity.NavigationGoal{{SpawnerID: 100200, X: 15572, Y: 14918}}
	secondConfig := firstConfig
	secondConfig.Navigation = &secondNav
	spawn := entity.Spawn{SpawnerID: 100200, SpawnerType: 9075, TemplateID: 8172, Scale: 1.05}
	config := RuntimeConfig{Profile: ZoneSceneProfile, Scene: &firstConfig, Zones: []RuntimeAssignment{
		{RuntimeMapping: RuntimeMapping{ZoneID: 179, SpatialZoneID: 179, ActorInstanceID: 7, RuntimeWorldID: 7, TransformInstanceID: 7, WorldSpawnRouteInstanceID: 7}, Capacity: 2, Spawns: []entity.Spawn{spawn}},
		{RuntimeMapping: RuntimeMapping{ZoneID: 179, SpatialZoneID: 179, ActorInstanceID: 8, RuntimeWorldID: 8, TransformInstanceID: 8, WorldSpawnRouteInstanceID: 8}, Capacity: 2, Spawns: []entity.Spawn{spawn}, Scene: &secondConfig}}}
	if err := prepareRuntimeScene(&config, content); err != nil {
		t.Fatal(err)
	}
	env0, env1 := config.Zones[0].sceneEnvironment, config.Zones[1].sceneEnvironment
	if env0 == nil || env1 == nil || env0 == env1 || env0 != config.sceneEnvironment || env0.config != &firstConfig || env1.config != &secondConfig {
		t.Fatal("per-assignment scene scope overwritten or omitted")
	}
	owner0, e := newRuntimeSceneOwner(env0, config.Zones[0])
	if e != nil {
		t.Fatal(e)
	}
	owner1, e := newRuntimeSceneOwner(env1, config.Zones[1])
	if e != nil {
		t.Fatal(e)
	}
	if owner0.planner == owner1.planner || owner0.environment == owner1.environment {
		t.Fatal("per-owner workspace mixed")
	}
	owner0.close()
	if owner1.environment == nil {
		t.Fatal("closing one owner discarded the other environment")
	}
	owner1.close()
	badSecond := secondConfig
	badSecond.StaticSpec.SHA256 = "bad"
	invalid := RuntimeConfig{Profile: ZoneSceneProfile, Scene: &firstConfig, Zones: append([]RuntimeAssignment(nil), config.Zones...)}
	for i := range invalid.Zones {
		invalid.Zones[i].sceneEnvironment = nil
	}
	invalid.Zones[1].Scene = &badSecond
	if err := prepareRuntimeScene(&invalid, content); err == nil || invalid.sceneEnvironment != nil || invalid.Zones[0].sceneEnvironment != nil || invalid.Zones[1].sceneEnvironment != nil {
		t.Fatal("invalid second source published a partial scene")
	}
	planner, err := n.NewGroundRoutePlannerLab()
	if err != nil {
		t.Fatal(err)
	}
	npc := entity.GoActorRef{ID: 256, Kind: wire.GoActorNPC, WorldToken: 1, Generation: 1, Epoch: 77, LocalSession: 1, ZoneID: 179}
	target := npc
	target.ID = 300
	target.Kind = wire.GoActorCharacter
	target.WorldToken = 2
	a := entity.GoActorView{Ref: npc}
	a.NPC.TemplateID = 8172
	ground, ok := terrain.At(15572-15360, 14918-14336)
	if !ok {
		t.Fatal("source start height missing")
	}
	obs := entity.GoActorObservationView{WorldStateRevision: 1, State: wire.ActorObservationState{WorldPosition: [3]float32{15572, 14918, ground.Height}, Scale: 1.05, HP: 100}}
	m := wire.NPCMobility{ModelID: 10}
	state := runtimeSceneRun{npc: npc, phase: "idle", planner: planner, env: &runtimeSceneEnvironment{config: &RuntimeSceneConfig{MaxRouteDistance: 100}, scene: scene}, spawn: entity.Spawn{SpawnerID: 100200}}
	good := [3]float32{15582, 14920, 146.6076}
	bad := [3]float32{15570, 14920, 148.62347}
	if ready, err := state.ensureRoute(a, obs, m, good, target); err != nil || !ready || state.route == nil {
		t.Fatal("original valid route missing", ready, err)
	}
	old := state.route
	if ready, err := state.ensureRoute(a, obs, m, bad, target); err != nil || ready || state.route != nil || state.next != 0 || state.routeScale != 0 || state.routeBlockReason != "no_route" {
		t.Fatal("unreachable original directed route leaked fatal/stale path", ready, err, state.routeBlockReason)
	}
	event := state.event(1)
	if event == nil || event.RouteBlock == nil || event.RouteBlock.Target != target || event.RouteBlock.Reason != "no_route" {
		t.Fatal("blocked route not observable", event)
	}
	// Remove the planner only to prove unchanged H4/HP does NOT requery it. A
	// changed geometry/life key must reach the real validator instead.
	state.planner = nil
	for i := 0; i < 1000; i++ {
		obs.WorldStateRevision++
		obs.State.HP++
		if ready, err := state.ensureRoute(a, obs, m, bad, target); err != nil || ready {
			t.Fatal("identical failed query retried every capture", ready, err)
		}
		if state.event(obs.WorldStateRevision) != nil {
			t.Fatal("blocked diagnostic flooded")
		}
	}
	changed := target
	changed.WorldToken++
	changed.Generation++
	if ready, err := state.ensureRoute(a, obs, m, bad, changed); err == nil || ready || state.route != nil {
		t.Fatal("new life inherited an old failed query", ready, err)
	}
	state.planner = planner
	if ready, err := state.ensureRoute(a, obs, m, good, changed); err != nil || !ready || state.route == nil || state.route == old {
		t.Fatal("changed reachable goal failed to recover", ready, err)
	}
	event = state.event(obs.WorldStateRevision)
	if event == nil || event.RouteBlock != nil {
		t.Fatal("recovery not observable", event)
	}
	// A source/model mismatch remains fatal and removes the now stale route.
	m.ModelID++
	if ready, err := state.ensureRoute(a, obs, m, bad, changed); err == nil || ready || state.route != nil || state.routeKeyKnown {
		t.Fatal("invalid source model masked as ordinary route failure", ready, err)
	}
}
