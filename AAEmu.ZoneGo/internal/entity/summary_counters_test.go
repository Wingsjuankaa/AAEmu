package entity

import (
	"errors"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// The oracle deliberately scans entries rather than reading the cached counters.
func summaryRescan(t testing.TB, s *GoActorSession, label string) GoActorSessionSummary {
	t.Helper()
	want := GoActorSessionSummary{Epoch: s.owner.Epoch, LastWorldToken: s.lastToken,
		LastGeneration: s.generation, Pending: len(s.pending), Closed: s.closed}
	for _, entry := range s.live {
		if entry.Ref.Kind == wire.GoActorCharacter {
			want.Players++
		} else {
			want.NPCs++
		}
		if entry.Observation.WorldStateRevision != 0 {
			want.Observed++
		}
	}
	got := s.Summary()
	if got != want || got.Players < 0 || got.NPCs < 0 || got.Observed < 0 ||
		got.Observed > len(s.live) || got.Players+got.NPCs > s.capacity {
		t.Fatalf("%s: got %+v, independent scan %+v", label, got, want)
	}
	return got
}

func TestGoActorSummaryCountersCommitAndLifecycle(t *testing.T) {
	pool, err := NewRegistry(syntheticContent(t), []Spawn{syntheticSpawn()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Start(); err != nil {
		t.Fatal(err)
	}
	q, ack := goHelloPair()
	q.Profile, q.Features = wire.GoActorProfileWorldStateV4, wire.GoActorWorldStateFeaturesV4
	ack.Profile, ack.Features = q.Profile, q.Features
	s, err := NewGoActorSession(q, ack, 4, pool)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewGoWorldThreatFactsCoordinator(s, aggro.WorldThreatFactsLimitsLab{MaxOwners: 4, MaxRowsPerOwner: 4, MaxRelations: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	summaryRescan(t, s, "empty")
	body := goPlayerFixture(t)
	p, err := wire.DecodeUnitStatePlayer(body)
	if err != nil {
		t.Fatal(err)
	}
	pctx := goBegin(body, p.ID, wire.GoActorCharacter, 1)
	if _, has, err := c.ApplyContext(pctx); err != nil || has {
		t.Fatal(has, err)
	}
	if got := summaryRescan(t, s, "BEGIN"); got.Pending != 1 || got.Players != 0 {
		t.Fatal(got)
	}
	if _, has, err := c.ApplyContext(pctx); err != nil || has {
		t.Fatal(has, err)
	}
	summaryRescan(t, s, "BEGIN replay")
	if _, err := c.ApplySnapshot(wire.Frame{Opcode: 7, Body: body[:len(body)-1]}); err == nil {
		t.Fatal("truncation accepted")
	}
	summaryRescan(t, s, "body rejection")
	if _, _, err := c.ApplyContext(goRetire(pctx)); err != nil {
		t.Fatal(err)
	}
	if got := summaryRescan(t, s, "pending retire"); got.Pending != 0 || got.Players != 0 {
		t.Fatal(got)
	}
	pctx.Token = 2
	if _, _, err := c.ApplyContext(pctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); err != nil {
		t.Fatal(err)
	}
	if got := summaryRescan(t, s, "Player commit"); got.Players != 1 || got.Observed != 0 {
		t.Fatal(got)
	}
	if _, err := c.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); err == nil {
		t.Fatal("duplicate body accepted")
	}
	summaryRescan(t, s, "duplicate body rejection")
	pctx.Operation = wire.GoActorUpdate
	pctx.Revision++
	if _, _, err := c.ApplyContext(pctx); err != nil {
		t.Fatal(err)
	}
	summaryRescan(t, s, "UPDATE")
	obs := observationInput(pctx)
	if _, replay, err := c.ApplyActorObservation(obs); err != nil || replay {
		t.Fatal(replay, err)
	}
	if got := summaryRescan(t, s, "first observation"); got.Observed != 1 {
		t.Fatal(got)
	}
	if _, replay, err := c.ApplyActorObservation(obs); err != nil || !replay {
		t.Fatal(replay, err)
	}
	summaryRescan(t, s, "exact replay")
	obs.Sequence = 2
	obs.PreviousStateRevision = 30
	obs.WorldStateRevision = 32
	if _, _, err := c.ApplyActorObservation(obs); err == nil {
		t.Fatal("bad previous accepted")
	}
	summaryRescan(t, s, "observation rejection")
	obs.PreviousStateRevision = 31
	if _, _, err := c.ApplyActorObservation(obs); err != nil {
		t.Fatal(err)
	}
	if got := summaryRescan(t, s, "second observation"); got.Observed != 1 {
		t.Fatal(got)
	}
	nbody := snapshotForAmbient(t)
	n, err := DecodeNPC(nbody)
	if err != nil {
		t.Fatal(err)
	}
	nctx := goBegin(nbody, n.ID, wire.GoActorNPC, 3)
	if _, _, err := c.ApplyContext(nctx); err != nil {
		t.Fatal(err)
	}
	pool.slotRetiring[0] = true // Labelled private invalid-admission fixture, matching real preflight.
	priorPool := pool.Summary()
	if _, err := c.ApplySnapshot(wire.Frame{Opcode: 2, Body: nbody}); err == nil {
		t.Fatal("retiring slot accepted")
	}
	if pool.Summary() != priorPool || !pool.slotPending[0] {
		t.Fatal("failed commit consumed pool")
	}
	if got := summaryRescan(t, s, "NPC preflight rejection"); got.NPCs != 0 || got.Pending != 1 {
		t.Fatal(got)
	}
	pool.slotRetiring[0] = false
	if _, err := c.ApplySnapshot(wire.Frame{Opcode: 2, Body: nbody}); err != nil {
		t.Fatal(err)
	}
	if got := summaryRescan(t, s, "NPC commit"); got.Players != 1 || got.NPCs != 1 {
		t.Fatal(got)
	}
	nobs := observationInput(nctx)
	nobs.Sequence = 3
	if _, _, err := c.ApplyActorObservation(nobs); err != nil {
		t.Fatal(err)
	}
	if got := summaryRescan(t, s, "NPC first observation"); got.Observed != 2 {
		t.Fatal(got)
	}
	if _, _, err := c.ApplyContext(goRetire(pctx)); err != nil {
		t.Fatal(err)
	}
	if got := summaryRescan(t, s, "observed Player retire"); got.Players != 0 || got.Observed != 1 {
		t.Fatal(got)
	}
	pctx = goBegin(body, p.ID, wire.GoActorCharacter, 4)
	if _, _, err := c.ApplyContext(pctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); err != nil {
		t.Fatal(err)
	}
	if got := summaryRescan(t, s, "ID reuse fresh unobserved life"); got.Players != 1 || got.Observed != 1 {
		t.Fatal(got)
	}
	if _, _, err := c.ApplyContext(goRetire(nctx)); err != nil {
		t.Fatal(err)
	}
	if got := summaryRescan(t, s, "observed NPC retire"); got.NPCs != 0 || got.Observed != 0 {
		t.Fatal(got)
	}
	c.Close()
	summaryRescan(t, s, "Close")
	c.Close()
	summaryRescan(t, s, "Close idempotent")
	if got := (*GoActorSession)(nil).Summary(); got != (GoActorSessionSummary{Closed: true}) {
		t.Fatal(got)
	}
}

func TestGoActorSummaryCountersCapacityAndFailedCommit(t *testing.T) {
	s := goNewSession(t, 10000, nil)
	t.Cleanup(s.Close)
	body := goPlayerFixture(t)
	for i := 1; i <= 10000; i++ {
		body[0], body[1], body[2] = byte(i), byte(i>>8), byte(i>>16)
		ctx := goBegin(body, uint32(i), wire.GoActorCharacter, uint64(i))
		if _, _, err := s.ApplyContext(ctx); err != nil {
			t.Fatal(i, err)
		}
		if _, err := s.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); err != nil {
			t.Fatal(i, err)
		}
	}
	if got := summaryRescan(t, s, "max capacity"); got.Players != 10000 {
		t.Fatal(got)
	}
	body[0], body[1], body[2] = 0x11, 0x27, 0 //10001
	if _, _, err := s.ApplyContext(goBegin(body, 10001, wire.GoActorCharacter, 10001)); err == nil {
		t.Fatal("capacity overflow")
	}
	summaryRescan(t, s, "capacity rejection")
	one, _ := s.Lookup(1)
	if _, _, err := s.ApplyContext(goRetire(one.Context)); err != nil {
		t.Fatal(err)
	}
	summaryRescan(t, s, "capacity slot released")
	body[0], body[1], body[2] = 1, 0, 0
	if _, _, err := s.ApplyContext(goBegin(body, 1, wire.GoActorCharacter, 10001)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplySnapshot(wire.Frame{Opcode: 7, Body: body}); err != nil {
		t.Fatal(err)
	}
	if got := summaryRescan(t, s, "capacity reuse"); got.Players != 10000 {
		t.Fatal(got)
	}
	s.Close()
	summaryRescan(t, s, "bulk close")
	x := goNewSession(t, 2, nil)
	t.Cleanup(x.Close)
	pbody := goPlayerFixture(t)
	p, err := wire.DecodeUnitStatePlayer(pbody)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := x.ApplyContext(goBegin(pbody, p.ID, wire.GoActorCharacter, 1)); err != nil {
		t.Fatal(err)
	}
	x.generation = wire.GoActorMaxCounter // Private exhaustion fixture before the attempted commit.
	if _, err := x.ApplySnapshot(wire.Frame{Opcode: 7, Body: pbody}); err == nil {
		t.Fatal("exhausted generation")
	}
	if got := summaryRescan(t, x, "failed generation commit"); got.Players != 0 || got.Pending != 1 {
		t.Fatal(got)
	}
}

func TestValidateThreatOwnerWithoutDiagnosticCopy(t *testing.T) {
	c, n, p := observationCoordinator(t)
	npc, _ := c.actors.Lookup(n.ID)
	player, _ := c.actors.Lookup(p.ID)
	if _, a := c.ThreatSnapshot(npc.Ref); a == nil {
		t.Fatal("unexpected owner before facts")
	}
	if a := c.ValidateThreatOwner(npc.Ref); a == nil {
		t.Fatal("missing owner admitted")
	}
	f := factsSnapshot(n, p)
	if _, _, err := c.ApplyWorldSnapshot(f); err != nil {
		t.Fatal(err)
	}
	if err := c.ValidateThreatOwner(npc.Ref); err != nil {
		t.Fatal("no self row must be valid", err)
	}
	if n := testing.AllocsPerRun(1000, func() {
		if err := c.ValidateThreatOwner(npc.Ref); err != nil {
			panic(err)
		}
	}); n != 0 {
		t.Fatal("owner guard allocates", n)
	}
	if err := c.ValidateThreatOwner(player.Ref); !errors.Is(err, ErrGoWorldThreatFacts) {
		t.Fatal("Player owner", err)
	}
	old := npc.Ref
	old.Generation++
	if err := c.ValidateThreatOwner(old); err == nil {
		t.Fatal("stale ref")
	}
	f.Sequence = 2
	f.WorldRevision = 20
	f.PreviousRevision = 19
	f.Baseline = false
	f.OwnerDead = true
	f.Rows = nil
	if _, _, err := c.ApplyWorldSnapshot(f); err != nil {
		t.Fatal(err)
	}
	if err := c.ValidateThreatOwner(npc.Ref); err != nil {
		t.Fatal("empty terminal owner", err)
	}
	c.table.Close() // Private table-fault fixture while actor is still admitted.
	_, cloneErr := c.ThreatSnapshot(npc.Ref)
	guardErr := c.ValidateThreatOwner(npc.Ref)
	if !errors.Is(cloneErr, aggro.ErrWorldThreatFactsLab) || !errors.Is(guardErr, aggro.ErrWorldThreatFactsLab) {
		t.Fatal("closed table error hidden", cloneErr, guardErr)
	}
	c.Close()
	if err := c.ValidateThreatOwner(npc.Ref); !errors.Is(err, ErrGoWorldThreatFacts) {
		t.Fatal(err)
	}
}
