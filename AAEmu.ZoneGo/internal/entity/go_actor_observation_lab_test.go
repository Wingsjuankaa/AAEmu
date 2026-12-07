package entity

import (
	"crypto/sha256"
	"math"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func observationCoordinator(t *testing.T) (*GoWorldThreatFactsCoordinator, wire.GoActorContext, wire.GoActorContext) {
	t.Helper()
	pool, e := NewRegistry(syntheticContent(t), []Spawn{syntheticSpawn()})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = pool.Start(); e != nil {
		t.Fatal(e)
	}
	q, a := goHelloPair()
	q.Profile, q.Features = wire.GoActorProfileWorldStateV4, wire.GoActorWorldStateFeaturesV4
	a.Profile, a.Features = q.Profile, q.Features
	s, e := NewGoActorSession(q, a, 8, pool)
	if e != nil {
		t.Fatal(e)
	}
	c, e := NewGoWorldThreatFactsCoordinator(s, aggro.WorldThreatFactsLimitsLab{MaxOwners: 8, MaxRowsPerOwner: 8, MaxRelations: 8})
	if e != nil {
		t.Fatal(e)
	}
	admit := func(body []byte, id uint32, kind wire.GoActorKind, token uint64, opcode uint16) wire.GoActorContext {
		ctx := goBegin(body, id, kind, token)
		if _, has, e := c.ApplyContext(ctx); e != nil || has {
			t.Fatal("BEGIN", has, e)
		}
		if r, e := c.ApplySnapshot(wire.Frame{Opcode: opcode, Body: body}); e != nil || r.Status != wire.GoActorAccepted {
			t.Fatal("body", r, e)
		}
		return ctx
	}
	nbody := snapshotForAmbient(t)
	n, e := DecodeNPC(nbody)
	if e != nil {
		t.Fatal(e)
	}
	npc := admit(nbody, n.ID, wire.GoActorNPC, 1, 2)
	pbody := goPlayerFixture(t)
	p, e := wire.DecodeUnitStatePlayer(pbody)
	if e != nil {
		t.Fatal(e)
	}
	player := admit(pbody, p.ID, wire.GoActorCharacter, 2, 7)
	t.Cleanup(c.Close)
	return c, npc, player
}
func observationInput(ctx wire.GoActorContext) wire.ActorObservation {
	return wire.ActorObservation{Epoch: ctx.Epoch, Sequence: 1, ZoneID: 129, InstanceID: 7, WorldStateRevision: 31, Actor: factsLife(ctx),
		State: wire.ActorObservationState{RuntimeWorldID: 7, CoordinateFrame: wire.ActorObservationWorldFrame,
			Flags: wire.ActorObservationVisible | wire.ActorObservationStealth, HP: 17, MP: -4, Scale: .75,
			WorldPosition: [3]float32{-20, 4, 100}, WorldRotationRadians: [3]float32{.1, .2, -.3}}}
}
func TestGoActorObservationAbsoluteStateAndIndependentFacts(t *testing.T) {
	c, n, p := observationCoordinator(t)
	before, _ := c.actors.Lookup(p.ID)
	if _, ok := c.Observation(before.Ref); ok {
		t.Fatal("BEGIN masquerades as an observation")
	}
	facts := factsSnapshot(n, p)
	if _, _, e := c.ApplyWorldSnapshot(facts); e != nil {
		t.Fatal(e)
	}
	s := observationInput(p)
	ack, replayed, e := c.ApplyActorObservation(s)
	if e != nil || replayed {
		t.Fatal(ack, replayed, e)
	}
	b, _ := wire.EncodeActorObservation(s)
	if ack.ObservationSHA256 != sha256.Sum256(b[:]) {
		t.Fatal("ACK SHA")
	}
	got, _ := c.actors.Lookup(p.ID)
	observed, ok := c.Observation(got.Ref)
	if !ok || observed.State != s.State || observed.WorldStateRevision != 31 || observed.Sequence != 1 || c.Summary().Actors.Observed != 1 {
		t.Fatal("stored state", observed)
	}
	before.Observation = got.Observation
	if before != got {
		t.Fatal("observation changed admission/getters")
	}
	npc, _ := c.actors.Lookup(n.ID)
	threat, e := c.ThreatSnapshot(npc.Ref)
	if e != nil || threat.Rows[0].Total() != 20 || threat.WorldRevision != 19 {
		t.Fatal("observation rescaled threat", threat, e)
	}
	observed.State.WorldPosition[0] = 900
	s.State.WorldPosition[1] = 800
	again, _ := c.Observation(got.Ref)
	if again.State.WorldPosition != [3]float32{-20, 4, 100} {
		t.Fatal("aliased observation")
	}
	p.Operation = wire.GoActorUpdate
	p.Revision++
	p.Stats.AggroGetterBits = math.Float32bits(150)
	p.Stats.AggroFactorBits = math.Float32bits(1.5)
	if _, _, e = c.ApplyContext(p); e != nil {
		t.Fatal(e)
	}
	if state, ok := c.Observation(got.Ref); !ok || state != again {
		t.Fatal("stats invalidated state")
	}
	// State death is raw HP, not an irreversible life retirement.
	s = observationInput(p)
	s.Sequence, s.WorldStateRevision, s.PreviousStateRevision = 2, 40, 31
	s.State.HP = 0
	s.State.Flags |= wire.ActorObservationDead
	if _, _, e = c.ApplyActorObservation(s); e != nil {
		t.Fatal(e)
	}
	s.Sequence, s.WorldStateRevision, s.PreviousStateRevision = 3, 41, 40
	s.State.HP = 9
	s.State.Flags &= ^wire.ActorObservationDead
	if _, _, e = c.ApplyActorObservation(s); e != nil {
		t.Fatal("same-life revival", e)
	}
}
func TestGoActorObservationAtomicRejectionsAndReplay(t *testing.T) {
	c, _, p := observationCoordinator(t)
	s := observationInput(p)
	ack, _, e := c.ApplyActorObservation(s)
	if e != nil {
		t.Fatal(e)
	}
	if got, replay, e := c.ApplyActorObservation(s); e != nil || !replay || got != ack {
		t.Fatal("exact replay", got, replay, e)
	}
	before, _ := c.actors.Lookup(p.ID)
	summary := c.Summary()
	bad := []func(*wire.ActorObservation){
		func(x *wire.ActorObservation) { x.Epoch++ }, func(x *wire.ActorObservation) { x.ZoneID++ },
		func(x *wire.ActorObservation) { x.InstanceID++; x.State.RuntimeWorldID++ }, func(x *wire.ActorObservation) { x.Actor.Token++ },
		func(x *wire.ActorObservation) { x.Actor.SnapshotSHA256[0] ^= 1 }, func(x *wire.ActorObservation) { x.Actor.Kind = wire.GoActorNPC },
		func(x *wire.ActorObservation) { x.Actor.ID++ }, func(x *wire.ActorObservation) { x.State.HP++ },
		func(x *wire.ActorObservation) {
			x.Sequence = 3
			x.WorldStateRevision = 32
			x.PreviousStateRevision = 31
		},
		func(x *wire.ActorObservation) {
			x.Sequence = 2
			x.WorldStateRevision = 32
			x.PreviousStateRevision = 30
		},
	}
	for i, mutate := range bad {
		x := s
		mutate(&x)
		if _, _, e := c.ApplyActorObservation(x); e == nil {
			t.Fatal("accepted invalid state", i)
		}
		a, _ := c.actors.Lookup(p.ID)
		if a != before || c.Summary() != summary || c.ObservationSequence() != 1 {
			t.Fatal("rejected state mutated", i)
		}
	}
	// Even +0/-0 differences must not replay under the same sequence.
	x := s
	x.State.WorldPosition[0] = 0
	x.Sequence, x.WorldStateRevision, x.PreviousStateRevision = 2, 32, 31
	if _, _, e = c.ApplyActorObservation(x); e != nil {
		t.Fatal(e)
	}
	x.State.WorldPosition[0] = math.Float32frombits(0x80000000)
	if _, _, e = c.ApplyActorObservation(x); e == nil {
		t.Fatal("different raw bits replayed")
	}
	h3, n3, _ := factsCoordinator(t)
	if _, _, e = h3.ApplyActorObservation(observationInput(n3)); e == nil {
		t.Fatal("H3 admitted new opcode")
	}
}
func TestGoActorObservationRetireReuseTerminalAndClose(t *testing.T) {
	c, n, p := observationCoordinator(t)
	s := observationInput(p)
	if _, _, e := c.ApplyActorObservation(s); e != nil {
		t.Fatal(e)
	}
	old, _ := c.actors.Lookup(p.ID)
	if _, _, e := c.ApplyContext(goRetire(p)); e != nil {
		t.Fatal(e)
	}
	if _, ok := c.Observation(old.Ref); ok {
		t.Fatal("retired observation readable")
	}
	if _, _, e := c.ApplyActorObservation(s); e == nil {
		t.Fatal("retired replay")
	}
	p.Token = 3
	if _, has, e := c.ApplyContext(p); e != nil || has {
		t.Fatal(e)
	}
	if _, e := c.ApplySnapshot(wire.Frame{Opcode: 7, Body: goPlayerFixture(t)}); e != nil {
		t.Fatal(e)
	}
	fresh, _ := c.actors.Lookup(p.ID)
	if fresh.Ref == old.Ref {
		t.Fatal("reused local generation")
	}
	if _, ok := c.Observation(fresh.Ref); ok {
		t.Fatal("new life inherited old state")
	}
	s = observationInput(p)
	s.Sequence = 2
	s.WorldStateRevision = 1
	if _, _, e := c.ApplyActorObservation(s); e != nil {
		t.Fatal(e)
	}
	terminal := factsSnapshot(n, p)
	terminal.OwnerDead = true
	terminal.Rows = nil
	if _, _, e := c.ApplyWorldSnapshot(terminal); e != nil {
		t.Fatal(e)
	}
	nstate := observationInput(n)
	nstate.Sequence = 3
	if _, _, e := c.ApplyActorObservation(nstate); e != nil {
		t.Fatal(e)
	}
	npc, _ := c.actors.Lookup(n.ID)
	threat, e := c.ThreatSnapshot(npc.Ref)
	if e != nil || !threat.OwnerDead || len(threat.Rows) != 0 {
		t.Fatal("raw alive state revived terminal facts", threat, e)
	}
	c.Close()
	if _, ok := c.Observation(fresh.Ref); ok {
		t.Fatal("closed observation readable")
	}
	if c.Summary().Actors.Observed != 0 || c.Summary().Actors.Players != 0 || c.Summary().Actors.NPCs != 0 || c.observationReplayValid {
		t.Fatal("closed state retained")
	}
}
func TestGoActorObservationCountersAndAllocation(t *testing.T) {
	c, _, p := observationCoordinator(t)
	s := observationInput(p)
	if n := testing.AllocsPerRun(1000, func() {
		previous, _ := c.actors.Lookup(p.ID)
		s.Sequence = c.observationSequence + 1
		s.PreviousStateRevision = previous.Observation.WorldStateRevision
		s.WorldStateRevision = s.PreviousStateRevision + 1
		if _, _, e := c.ApplyActorObservation(s); e != nil {
			panic(e)
		}
		if _, ok := c.Observation(previous.Ref); !ok {
			panic("observation")
		}
	}); n != 0 {
		t.Fatal("per-update core allocations", n)
	}
	s.Sequence = wire.GoActorMaxCounter
	s.WorldStateRevision = wire.GoActorMaxCounter
	a, _ := c.actors.Lookup(p.ID)
	s.PreviousStateRevision = a.Observation.WorldStateRevision
	c.observationSequence = wire.GoActorMaxCounter - 1
	if _, _, e := c.ApplyActorObservation(s); e != nil {
		t.Fatal("maximum counters", e)
	}
	s.Sequence = 0
	if _, _, e := c.ApplyActorObservation(s); e == nil || c.observationSequence != wire.GoActorMaxCounter {
		t.Fatal("counter wrapped")
	}
}
