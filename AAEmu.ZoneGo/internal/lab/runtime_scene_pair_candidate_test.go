package lab

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	observe(player, 3, 2, 1, positions[1])
	if result, found, err := f.scene.staticPart.pairCandidate(f.owner, f.ticket, pair, q); err == nil || found || result != (runtimeScenePairStaticCandidate{}) {
		t.Fatal("stale pair published a candidate", result, found, err)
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
	if result, found, err := f.scene.staticPart.pairCandidate(f.owner, f.ticket, current, q); err == nil || found || result != (runtimeScenePairStaticCandidate{}) {
		t.Fatal("retired counterpart produced a candidate", result, found, err)
	}
}
