package runtimeowner

import (
	"crypto/sha256"
	"math"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func TestSceneMoveUsesMobilityCombatBitAndDistinctACK(t *testing.T) {
	o, _, a, m := mobilityOwner(t)
	defer o.Close()
	move := actionMove(a.Ref.ID)
	move.Flags, move.Stance = 10, 1
	if _, err := o.RequestMove(o.ticket, a.Ref, move, 0); err == nil {
		t.Fatal("move without facts")
	}
	m.Flags |= wire.NPCMobilityInBattle
	if _, err := o.Handle(o.ticket, SideActor, mobilityFrame(t, m), 0); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []wire.UnitMove{
		func() wire.UnitMove { v := move; v.Flags = 2; return v }(),
		func() wire.UnitMove { v := move; v.Stance = 0; return v }(),
		func() wire.UnitMove { v := move; v.Alertness = 1; return v }(),
	} {
		if _, err := o.RequestMove(o.ticket, a.Ref, bad, 0); err == nil {
			t.Fatal("mismatched mutable scene input")
		}
	}
	f, err := o.RequestMove(o.ticket, a.Ref, move, 0)
	if err != nil {
		t.Fatal(err)
	}
	r, err := wire.DecodeSceneActionRequest(f.Body)
	if err != nil || r.Move.Flags != 10 {
		t.Fatal(r, err)
	}
	ack := wire.ZoneActionAck{Ticket: r.Ticket, Sequence: r.Sequence, Kind: r.Kind, Life: r.Life,
		RequestSHA256: sha256.Sum256(f.Body), BaselineRevision: r.BaselineRevision, BaselineDigest: r.BaselineDigest,
		Status: wire.ZoneActionApplied, Effects: wire.ZoneActionWorldPoseCommitted, WorldPosition: [3]float32{move.X, move.Y, move.Z}}
	b, err := wire.EncodeSceneActionAck(ack)
	if err != nil {
		t.Fatal(err)
	}
	step, err := o.Handle(o.ticket, SideActor, wire.Frame{Opcode: wire.ZoneActionAckOpcode, Body: b[:]}, 0)
	if err != nil || !step.HasActionAck {
		t.Fatal(step, err)
	}
	obs, _ := o.engine.Observation(a.Ref)
	if obs.State.WorldPosition == ack.WorldPosition {
		t.Fatal("ACK updated H4")
	}
	observeActionLife(t, o, a, 2, 2, 1, 0)
	if _, err := o.RequestMove(o.ticket, a.Ref, move, 0); err == nil {
		t.Fatal("move reused facts from previous revision")
	}
}

func mobilityOwner(t testing.TB) (*Owner, []byte, entity.GoActorView, wire.NPCMobility) {
	t.Helper()
	content, body := fixture(t)
	op := opts(content, 1)
	op.Request.Profile, op.Request.Features = wire.GoActorProfileWorldSceneV6, wire.GoActorWorldSceneFeaturesV6
	op.Ack.Profile, op.Ack.Features = op.Request.Profile, op.Request.Features
	op.ActionTimeout = time.Second
	op.Ticket.RuntimeWorldID, op.Ticket.TransformInstanceID, op.Ticket.SpatialZoneID, op.Ticket.WorldSpawnRouteInstanceID = 7, 7, 129, 7
	op.Ticket.NormalSessionID = 19
	o, err := New(op)
	if err != nil {
		t.Fatal(err)
	}
	boot(t, o)
	spawnActionLife(t, o, body, 1, 0)
	a, ok := o.Lookup(begin(t, body, 1).ID)
	if !ok {
		t.Fatal("missing actor")
	}
	observeActionLife(t, o, a, 1, 1, 0, 0)
	obs, _ := o.engine.Observation(a.Ref)
	life := wire.WorldThreatLife{Token: a.Context.Token, ID: a.Ref.ID, Kind: a.Ref.Kind, SnapshotSHA256: a.Context.SnapshotSHA256}
	digest, err := wire.ZoneActionBaselineDigest(77, 129, 7, life, 1, obs.State)
	if err != nil {
		t.Fatal(err)
	}
	m := wire.NPCMobility{Epoch: 77, Life: life, ObservationRevision: 1, ObservationDigest: digest, ModelID: 10, Stance: 1,
		Flags: wire.NPCMobilityMovementAllowed, BaseSpeedBits: math.Float32bits(2), MultiplierBits: math.Float32bits(1.3), EffectiveSpeedBits: math.Float32bits(2.6)}
	return o, body, a, m
}

func mobilityFrame(t testing.TB, m wire.NPCMobility) wire.Frame {
	t.Helper()
	b, err := wire.EncodeNPCMobility(m)
	if err != nil {
		t.Fatal(err)
	}
	return wire.Frame{Opcode: wire.NPCMobilityOpcode, Body: b[:]}
}

func TestSceneMobilityUsesSameSlotLifeAndConfirmedRevision(t *testing.T) {
	o, body, a, m := mobilityOwner(t)
	defer o.Close()
	if _, ok := o.Mobility(a.Ref); ok {
		t.Fatal("invented mobility before World input")
	}
	f := mobilityFrame(t, m)
	for i := 0; i < 2; i++ {
		step, err := o.Handle(o.ticket, SideActor, f, 0)
		if err != nil || step.Kind != "npc_mobility" || !step.HasOutbound || step.Outbound.Side != SideActor ||
			step.Outbound.Frame.Opcode != f.Opcode || string(step.Outbound.Frame.Body) != string(f.Body) ||
			step.MobilityObservation.Ref != a.Ref || !step.MobilityObservation.HasObservation ||
			step.MobilityObservation.Observation.WorldStateRevision != m.ObservationRevision {
			t.Fatal(step, err)
		}
	}
	if got, ok := o.Mobility(a.Ref); !ok || got != m {
		t.Fatal(got, ok)
	}
	if len(o.sceneSlots) != 1 || o.Summary().Actors.NPCs != 1 {
		t.Fatal("second actor collection")
	}
	observeActionLife(t, o, a, 2, 2, 1, 0)
	if _, ok := o.Mobility(a.Ref); ok {
		t.Fatal("old facts survived newer H4")
	}
	obs, _ := o.engine.Observation(a.Ref)
	m.ObservationRevision = 2
	m.ObservationDigest, _ = wire.ZoneActionBaselineDigest(77, 129, 7, m.Life, 2, obs.State)
	if _, err := o.Handle(o.ticket, SideActor, mobilityFrame(t, m), 0); err != nil {
		t.Fatal(err)
	}
	c := begin(t, body, 1)
	c.Operation, c.Revision, c.Stats = wire.GoActorRetire, 2, wire.GoActorStatContext{}
	if _, err := o.Handle(o.ticket, SideActor, context(t, c), 0); err != nil {
		t.Fatal(err)
	}
	if o.sceneSlots[0] != (sceneNPCSlot{}) {
		t.Fatal("retired metadata retained")
	}
	spawnActionLife(t, o, body, 2, 0)
	if _, ok := o.Mobility(a.Ref); ok {
		t.Fatal("retired reference revived")
	}
	current, _ := o.Lookup(a.Ref.ID)
	if _, ok := o.Mobility(current.Ref); ok {
		t.Fatal("replacement inherited mobility")
	}
	o.Close()
	if o.sceneSlots[0] != (sceneNPCSlot{}) {
		t.Fatal("close retained metadata")
	}
}

func TestSceneMobilityRejectsUnnegotiatedStaleAndConflictingInputs(t *testing.T) {
	for _, change := range []func(*wire.NPCMobility){
		func(m *wire.NPCMobility) { m.Epoch++ },
		func(m *wire.NPCMobility) { m.Life.Token++ },
		func(m *wire.NPCMobility) { m.Life.SnapshotSHA256[0] ^= 1 },
		func(m *wire.NPCMobility) { m.ObservationRevision++ },
		func(m *wire.NPCMobility) { m.ObservationDigest[0] ^= 1 },
	} {
		o, _, _, m := mobilityOwner(t)
		change(&m)
		if _, err := o.Handle(o.ticket, SideActor, mobilityFrame(t, m), 0); err == nil || !o.Summary().Closed {
			t.Fatal("invalid input did not fail closed", err)
		}
	}
	o, _, _, m := mobilityOwner(t)
	if _, err := o.Handle(o.ticket, SideActor, mobilityFrame(t, m), 0); err != nil {
		t.Fatal(err)
	}
	m.Flags = wire.NPCMobilityInBattle
	if _, err := o.Handle(o.ticket, SideActor, mobilityFrame(t, m), 0); err == nil {
		t.Fatal("different facts replayed at same revision")
	}
	old, _, _ := actionOwner(t)
	defer old.Close()
	if old.sceneSlots != nil {
		t.Fatal("H5 allocated Scene metadata")
	}
	if _, err := old.Handle(old.ticket, SideActor, mobilityFrame(t, m), 0); err == nil {
		t.Fatal("H5 accepted Scene facts")
	}
}
