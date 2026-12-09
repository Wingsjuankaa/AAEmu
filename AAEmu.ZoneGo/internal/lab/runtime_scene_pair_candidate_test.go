package lab

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"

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
