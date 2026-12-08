package entity

import (
	"crypto/sha256"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func factsCoordinator(t *testing.T) (*GoWorldThreatFactsCoordinator, wire.GoActorContext, wire.GoActorContext) {
	t.Helper()
	pool, err := NewRegistry(syntheticContent(t), []Spawn{syntheticSpawn()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Start(); err != nil {
		t.Fatal(err)
	}
	q, a := goHelloPair()
	q.Profile, q.Features = wire.GoActorProfileWorldThreatFactsV3, wire.GoActorWorldThreatFactsFeaturesV3
	a.Profile, a.Features = q.Profile, q.Features
	s, err := NewGoActorSession(q, a, 8, pool)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewGoWorldThreatFactsCoordinator(s, aggro.WorldThreatFactsLimitsLab{MaxOwners: 8, MaxRowsPerOwner: 8, MaxRelations: 8})
	if err != nil {
		t.Fatal(err)
	}
	admit := func(x wire.GoActorContext, opcode uint16, b []byte) {
		if _, ack, err := c.ApplyContext(x); err != nil || ack {
			t.Fatal("BEGIN", ack, err)
		}
		if r, err := c.ApplySnapshot(wire.Frame{Opcode: opcode, Body: b}); err != nil || r.Status != wire.GoActorAccepted {
			t.Fatal(r, err)
		}
	}
	body := snapshotForAmbient(t)
	n, err := DecodeNPC(body)
	if err != nil {
		t.Fatal(err)
	}
	npc := goBegin(body, n.ID, wire.GoActorNPC, 1)
	admit(npc, 2, body)
	pbody := goPlayerFixture(t)
	p, err := wire.DecodeUnitStatePlayer(pbody)
	if err != nil {
		t.Fatal(err)
	}
	player := goBegin(pbody, p.ID, wire.GoActorCharacter, 2)
	admit(player, 7, pbody)
	t.Cleanup(c.Close)
	return c, npc, player
}

func factsLife(c wire.GoActorContext) wire.WorldThreatLife {
	return wire.WorldThreatLife{Token: c.Token, ID: c.ID, Kind: c.Kind, SnapshotSHA256: c.SnapshotSHA256}
}

func factsSnapshot(n, p wire.GoActorContext) wire.WorldThreatSnapshot {
	return wire.WorldThreatSnapshot{ZoneID: 129, InstanceID: 7, Epoch: n.Epoch, Sequence: 1,
		WorldRevision: 19, Baseline: true, Owner: factsLife(n), Rows: []wire.WorldThreatRow{
			{Source: factsLife(p), Damage: 5, Heal: 3, Direct: 12},
		}}
}

func TestGoWorldThreatFactsScalarStateRequiresExactCurrentNPC(t *testing.T) {
	c, n, p := factsCoordinator(t)
	npc, _ := c.actors.Lookup(n.ID)
	player, _ := c.actors.Lookup(p.ID)
	if _, err := c.ThreatState(npc.Ref); err == nil {
		t.Fatal("facts absence became empty")
	}
	input := factsSnapshot(n, p)
	if _, _, err := c.ApplyWorldSnapshot(input); err != nil {
		t.Fatal(err)
	}
	state, err := c.ThreatState(npc.Ref)
	if err != nil || state.WorldRevision != 19 || state.RowCount != 1 || state.Owner != worldThreatFactsKey(npc.Ref) {
		t.Fatal(state, err)
	}
	for _, change := range []func(*GoActorRef){func(r *GoActorRef) { r.Generation++ }, func(r *GoActorRef) { r.WorldToken++ }, func(r *GoActorRef) { r.Epoch++ }, func(r *GoActorRef) { r.LocalSession++ }, func(r *GoActorRef) { r.InstanceID++ }} {
		wrong := npc.Ref
		change(&wrong)
		if _, err := c.ThreatState(wrong); err == nil {
			t.Fatal("stale/fullRef mismatch accepted", wrong)
		}
	}
	if _, err := c.ThreatState(player.Ref); err == nil {
		t.Fatal("Character treated as NPC owner")
	}
	if allocations := testing.AllocsPerRun(1000, func() {
		if _, err := c.ThreatState(npc.Ref); err != nil {
			panic(err)
		}
	}); allocations != 0 {
		t.Fatal("coordinator scalar lookup allocated", allocations)
	}
	retire := p
	retire.Operation, retire.Revision, retire.Stats = wire.GoActorRetire, 2, wire.GoActorStatContext{}
	if _, ack, err := c.ApplyContext(retire); err != nil || !ack {
		t.Fatal(ack, err)
	}
	if state, err := c.ThreatState(npc.Ref); err != nil || state.RowCount != 0 || state.WorldRevision != 19 || !state.OperationallyPruned {
		t.Fatal("retired source masked as empty", state, err)
	}
	input.Sequence, input.PreviousRevision, input.WorldRevision, input.Baseline, input.Rows = 2, 19, 20, false, nil
	if _, _, err := c.ApplyWorldSnapshot(input); err != nil {
		t.Fatal(err)
	}
	if state, err := c.ThreatState(npc.Ref); err != nil || state.RowCount != 0 || state.WorldRevision != 20 || state.OperationallyPruned || state.OwnerDead {
		t.Fatal("canonical empty unavailable", state, err)
	}
	retire = n
	retire.Operation, retire.Revision, retire.Stats = wire.GoActorRetire, 2, wire.GoActorStatContext{}
	if _, ack, err := c.ApplyContext(retire); err != nil || !ack {
		t.Fatal(ack, err)
	}
	if _, err := c.ThreatState(npc.Ref); err == nil {
		t.Fatal("retired NPC reference accepted")
	}
	c.Close()
	if _, err := c.ThreatState(npc.Ref); err == nil {
		t.Fatal("closed coordinator accepted")
	}
}

func TestGoWorldThreatFactsAbsoluteBaselineGapsAndDetachedState(t *testing.T) {
	c, n, p := factsCoordinator(t)
	input := factsSnapshot(n, p)
	beforeActor, _ := c.actors.Lookup(n.ID)
	ack, replay, err := c.ApplyWorldSnapshot(input)
	if err != nil || replay || ack.WorldRevision != 19 || ack.RowCount != 1 {
		t.Fatal(ack, replay, err)
	}
	encoded, _ := wire.EncodeWorldThreatSnapshot(input)
	if ack.SnapshotSHA256 != sha256.Sum256(encoded) {
		t.Fatal("canonical snapshot digest")
	}
	view, _ := c.actors.Lookup(n.ID)
	stored, err := c.ThreatSnapshot(view.Ref)
	if err != nil || len(stored.Rows) != 1 || stored.Rows[0].Damage != 5 || stored.Rows[0].Heal != 3 || stored.Rows[0].Direct != 12 || stored.Rows[0].Total() != 20 {
		t.Fatal(stored, err)
	}
	if view != beforeActor {
		t.Fatal("facts altered HP/MP, pose or stat context")
	}
	stored.Rows[0].Direct = 900
	input.Rows[0].Direct = 22
	input.Sequence, input.PreviousRevision, input.WorldRevision, input.Baseline = 2, 19, 27, false
	if _, _, err = c.ApplyWorldSnapshot(input); err != nil {
		t.Fatal("coalesced World revision", err)
	}
	stored, _ = c.ThreatSnapshot(view.Ref)
	if stored.Rows[0].Direct != 22 {
		t.Fatal("absolute Direct was rescaled or aliased")
	}
	if _, replay, err = c.ApplyWorldSnapshot(input); err != nil || !replay {
		t.Fatal("exact replay", replay, err)
	}
	if _, _, err = c.actors.ApplyContext(n); err == nil {
		t.Fatal("claimed core mutation bypass")
	}
}

func TestGoWorldThreatFactsRejectsWrongLivesBeforeMutation(t *testing.T) {
	c, n, p := factsCoordinator(t)
	input := factsSnapshot(n, p)
	before := c.Summary()
	for _, mutate := range []func(*wire.WorldThreatSnapshot){
		func(s *wire.WorldThreatSnapshot) { s.Epoch++ },
		func(s *wire.WorldThreatSnapshot) { s.ZoneID++ },
		func(s *wire.WorldThreatSnapshot) { s.Owner.SnapshotSHA256[0] ^= 1 },
		func(s *wire.WorldThreatSnapshot) { s.Rows[0].Source.Token++ },
		func(s *wire.WorldThreatSnapshot) { s.Rows[0].Source.SnapshotSHA256[0] ^= 1 },
	} {
		bad := input
		bad.Rows = append([]wire.WorldThreatRow(nil), input.Rows...)
		mutate(&bad)
		if _, _, err := c.ApplyWorldSnapshot(bad); err == nil || c.Summary() != before {
			t.Fatal("rejection mutated state", err)
		}
	}
	if _, _, err := c.ApplyWorldSnapshot(input); err != nil {
		t.Fatal(err)
	}
	terminal := input
	terminal.Sequence, terminal.PreviousRevision, terminal.WorldRevision = 2, 19, 20
	terminal.Baseline, terminal.OwnerDead, terminal.Rows = false, true, nil
	if _, _, err := c.ApplyWorldSnapshot(terminal); err != nil {
		t.Fatal(err)
	}
	input.Sequence, input.PreviousRevision, input.WorldRevision, input.Baseline = 3, 20, 21, false
	if _, _, err := c.ApplyWorldSnapshot(input); err == nil {
		t.Fatal("revision resurrected terminal life")
	}
	c.actors.Close()
	s := c.Summary()
	if !s.Closed || !s.Table.Closed || s.Table.Owners != 0 || s.Table.Relations != 0 || s.Table.Lives != 0 {
		t.Fatal(s)
	}
}

func TestGoWorldThreatFactsRetirePurgesWithoutInventingWorldRevision(t *testing.T) {
	c, n, p := factsCoordinator(t)
	input := factsSnapshot(n, p)
	if _, _, err := c.ApplyWorldSnapshot(input); err != nil {
		t.Fatal(err)
	}
	retire := p
	retire.Operation, retire.Revision, retire.Stats = wire.GoActorRetire, 2, wire.GoActorStatContext{}
	if _, ack, err := c.ApplyContext(retire); err != nil || !ack {
		t.Fatal(ack, err)
	}
	owner, _ := c.actors.Lookup(n.ID)
	state, err := c.ThreatSnapshot(owner.Ref)
	if err != nil || len(state.Rows) != 0 || state.WorldRevision != 19 || !state.OperationallyPruned {
		t.Fatal(state, err)
	}
	if _, _, err = c.ApplyWorldSnapshot(input); err == nil {
		t.Fatal("old replay restored retired source")
	}
	body := goPlayerFixture(t)
	p.Token = 3
	if _, ack, err := c.ApplyContext(p); err != nil || ack {
		t.Fatal(ack, err)
	}
	if _, err := c.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); err != nil {
		t.Fatal(err)
	}
	input.Rows[0].Source, input.Sequence, input.PreviousRevision, input.WorldRevision, input.Baseline = factsLife(p), 2, 19, 31, false
	if _, _, err = c.ApplyWorldSnapshot(input); err != nil {
		t.Fatal("new admitted life", err)
	}
	state, _ = c.ThreatSnapshot(owner.Ref)
	if len(state.Rows) != 1 || state.Rows[0].Source.Token != 3 || state.WorldRevision != 31 {
		t.Fatal(state)
	}
}
