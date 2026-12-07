package actorpeer

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func observationOptions() Options {
	o := factsOptions()
	o.Hello.Profile, o.Hello.Features = wire.GoActorProfileWorldStateV4, wire.GoActorWorldStateFeaturesV4
	return o
}
func observationPeerAck(t *testing.T, r *running, s wire.ActorObservation) wire.ActorObservationAck {
	t.Helper()
	b, e := wire.EncodeActorObservation(s)
	if e != nil {
		t.Fatal(e)
	}
	write(t, r.peer, wire.Frame{Opcode: wire.ActorObservationOpcode, Body: b[:]})
	f, e := wire.ReadFrame(r.peer)
	if e != nil {
		t.Fatal(e)
	}
	a, e := wire.DecodeActorObservationAck(f.Body)
	if e != nil || f.Opcode != wire.ActorObservationAckOpcode || a.ObservationSHA256 != sha256.Sum256(b[:]) {
		t.Fatal(a, e)
	}
	return a
}
func TestRunActorObservationCommitsReplayAndIndependentFacts(t *testing.T) {
	o := observationOptions()
	o.NPCPool = testPool(t)
	r := start(t, o)
	handshake(t, r, o)
	nbody, pbody := testNPC(t), testPlayer(t)
	n, e := entity.DecodeNPC(nbody)
	if e != nil {
		t.Fatal(e)
	}
	p, e := wire.DecodeUnitStatePlayer(pbody)
	if e != nil {
		t.Fatal(e)
	}
	nctx, pctx := testBegin(nbody, n.ID, wire.GoActorNPC, 1), testBegin(pbody, p.ID, wire.GoActorCharacter, 2)
	for _, a := range []struct {
		ctx    wire.GoActorContext
		opcode uint16
		body   []byte
	}{{nctx, 2, nbody}, {pctx, 7, pbody}} {
		write(t, r.peer, contextFrame(t, a.ctx))
		r.event(t, EventContext)
		write(t, r.peer, wire.Frame{Opcode: a.opcode, Body: a.body})
		receipt(t, r, a.ctx)
		r.event(t, EventSnapshot)
	}
	s := wire.ActorObservation{Epoch: 77, Sequence: 1, ZoneID: 129, InstanceID: 7, WorldStateRevision: 31, Actor: factsDescriptor(pctx),
		State: wire.ActorObservationState{RuntimeWorldID: 7, CoordinateFrame: 1, Flags: wire.ActorObservationVisible, HP: 17, MP: -4, Scale: .75,
			WorldPosition: [3]float32{9, 8, 7}, WorldRotationRadians: [3]float32{.1, .2, -.3}}}
	ack := observationPeerAck(t, r, s)
	event := r.event(t, EventActorObservation)
	if !event.HasObservation || event.ObservationReplayed || event.ObservationAck != ack || event.Observation.State != s.State ||
		event.Actor.Observation != event.Observation || event.Actor.Player.HP != p.HP || event.Summary.Observed != 1 || event.ObservationSequence != 1 {
		t.Fatal("actual store observation", event)
	}
	event.Observation.State.WorldPosition[0] = 900
	if got := observationPeerAck(t, r, s); got != ack {
		t.Fatal("replay ACK changed")
	}
	event = r.event(t, EventActorObservation)
	if !event.ObservationReplayed || event.Observation.State.WorldPosition[0] != 9 {
		t.Fatal("replay/alias", event)
	}
	facts := wire.WorldThreatSnapshot{Epoch: 77, Sequence: 1, ZoneID: 129, InstanceID: 7, WorldRevision: 19, Baseline: true, Owner: factsDescriptor(nctx),
		Rows: []wire.WorldThreatRow{{Source: factsDescriptor(pctx), Damage: 5, Heal: 3, Direct: 12}}}
	factsPeerAck(t, r, facts)
	event = r.event(t, EventWorldThreatFacts)
	if event.WorldThreatOwner.Rows[0].Total() != 20 || event.WorldFacts.Table.LastSequence != 1 {
		t.Fatal("facts sequence mixed with observations", event)
	}
	pctx.Operation = wire.GoActorUpdate
	pctx.Revision++
	write(t, r.peer, contextFrame(t, pctx))
	receipt(t, r, pctx)
	event = r.event(t, EventContext)
	if event.Actor.Observation.WorldStateRevision != 31 || event.Actor.Observation.State != s.State {
		t.Fatal("stats UPDATE lost observation")
	}
	s.Sequence, s.WorldStateRevision, s.PreviousStateRevision = 2, 32, 31
	s.State.HP = 0
	s.State.Flags |= wire.ActorObservationDead
	observationPeerAck(t, r, s)
	event = r.event(t, EventActorObservation)
	if event.Observation.State.HP != 0 || event.WorldFacts.Table.Relations != 1 {
		t.Fatal("observation changed threat/gameplay", event)
	}
	pctx.Operation = wire.GoActorRetire
	pctx.Revision++
	pctx.Stats = wire.GoActorStatContext{}
	write(t, r.peer, contextFrame(t, pctx))
	receipt(t, r, pctx)
	event = r.event(t, EventContext)
	if event.HasActor || event.Summary.Observed != 0 || event.WorldFacts.Table.Relations != 0 {
		t.Fatal("retire retained state/relation", event)
	}
	r.cancel()
	if e = r.wait(t); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	event = r.event(t, EventClosed)
	if event.Summary.Observed != 0 || event.Summary.Players != 0 || event.Summary.NPCs != 0 || event.ObservationSequence != 2 {
		t.Fatal("close state", event)
	}
}
func TestRunActorObservationRequiresH4AndRejectsBeforeACK(t *testing.T) {
	for _, o := range []Options{testOptions(), directOptions(), factsOptions()} {
		r := start(t, o)
		handshake(t, r, o)
		write(t, r.peer, wire.Frame{Opcode: wire.ActorObservationOpcode})
		if e := r.wait(t); !errors.Is(e, ErrProtocol) {
			t.Fatal("observation cross profile", e)
		}
		assertClosed(t, r)
	}
	o := observationOptions()
	o.Hello.InstanceID = 0
	r := start(t, o)
	handshake(t, r, o)
	body := testPlayer(t)
	p, e := wire.DecodeUnitStatePlayer(body)
	if e != nil {
		t.Fatal(e)
	}
	ctx := testBegin(body, p.ID, wire.GoActorCharacter, 1)
	write(t, r.peer, contextFrame(t, ctx))
	r.event(t, EventContext)
	write(t, r.peer, wire.Frame{Opcode: 7, Body: body})
	receipt(t, r, ctx)
	r.event(t, EventSnapshot)
	s := wire.ActorObservation{Epoch: 77, Sequence: 1, ZoneID: 129, InstanceID: 0, WorldStateRevision: 1, Actor: factsDescriptor(ctx),
		State: wire.ActorObservationState{CoordinateFrame: 1, Flags: wire.ActorObservationVisible, HP: 8, MP: 4, Scale: 1}}
	observationPeerAck(t, r, s)
	r.event(t, EventActorObservation)
	b, _ := wire.EncodeActorObservation(s)
	b[69] = 1 // Reserved life byte; no second ACK can be fabricated.
	write(t, r.peer, wire.Frame{Opcode: wire.ActorObservationOpcode, Body: b[:]})
	if e = r.wait(t); !errors.Is(e, wire.ErrBody) {
		t.Fatal(e)
	}
	event := r.event(t, EventClosed)
	if event.Summary.Observed != 0 || event.Summary.Players != 0 {
		t.Fatal("malformed-frame cleanup", event)
	}
}
