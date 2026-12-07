package entity

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"unsafe"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func reusableSession(t *testing.T, count int) (*GoActorSession, *GoNPCSlotPool) {
	t.Helper()
	requests := make([]Spawn, count)
	for i := range requests {
		requests[i] = syntheticSpawn()
	}
	p, err := NewGoNPCSlotPool(syntheticContent(t), requests, SpawnContext{})
	if err != nil {
		t.Fatal(err)
	}
	q, a := goHelloPair()
	q.Profile, q.Features = wire.GoActorProfileWorldStateV4, wire.GoActorWorldStateFeaturesV4
	a.Profile, a.Features = q.Profile, q.Features
	s, err := NewGoActorSessionWithNPCSlots(q, a, count+2, p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s, p
}

func TestReusableNPCSlotsChurnKeepsPlayerAndPurgesOldLives(t *testing.T) {
	s, pool := reusableSession(t, 1)
	c, err := NewGoWorldThreatFactsCoordinator(s, aggro.WorldThreatFactsLimitsLab{MaxOwners: 2, MaxRowsPerOwner: 2, MaxRelations: 4})
	if err != nil {
		t.Fatal(err)
	}
	pbody := goPlayerFixture(t)
	p, _ := wire.DecodeUnitStatePlayer(pbody)
	pc := goBegin(pbody, p.ID, wire.GoActorCharacter, 1)
	if _, _, err = c.ApplyContext(pc); err != nil {
		t.Fatal(err)
	}
	if _, err = c.ApplySnapshot(wire.Frame{Opcode: 7, Body: pbody}); err != nil {
		t.Fatal(err)
	}
	player, _ := s.Lookup(p.ID)
	body := snapshotForAmbient(t)
	n, _ := DecodeNPC(body)
	var previous GoActorRef
	for i := 0; i < 64; i++ {
		nc := goBegin(body, n.ID, wire.GoActorNPC, uint64(i+2))
		if _, _, err = c.ApplyContext(nc); err != nil {
			t.Fatal(i, err)
		}
		if _, err = c.ApplySnapshot(wire.Frame{Opcode: 2, Body: body}); err != nil {
			t.Fatal(i, err)
		}
		current, ok := s.Lookup(n.ID)
		if !ok || current.Ref == previous || current.Ref.Generation != uint64(i+2) || pool.Summary().Live != 1 {
			t.Fatal(i, current, pool.Summary())
		}
		if _, ok := s.Resolve(previous); ok {
			t.Fatal("old reference revived")
		}
		facts := factsSnapshot(nc, pc)
		facts.Sequence = uint64(i + 1)
		if _, _, err = c.ApplyWorldSnapshot(facts); err != nil {
			t.Fatal(i, err)
		}
		observation := observationInput(nc)
		observation.Sequence = uint64(i + 1)
		if _, _, err = c.ApplyActorObservation(observation); err != nil {
			t.Fatal(i, err)
		}
		if _, _, err = c.ApplyContext(goRetire(nc)); err != nil {
			t.Fatal(i, err)
		}
		if _, ok := c.Observation(current.Ref); ok {
			t.Fatal("retired observation survived")
		}
		if _, err = c.ThreatSnapshot(current.Ref); err == nil {
			t.Fatal("retired owner survived")
		}
		if _, ok := s.Resolve(current.Ref); ok || pool.Summary().Live != 0 || s.Summary().Observed != 0 {
			t.Fatal("life/slot not released")
		}
		if got, ok := s.Resolve(player.Ref); !ok || got != player {
			t.Fatal("surviving Player changed")
		}
		if c.Summary().Table.Owners != 0 || c.Summary().Table.Relations != 0 {
			t.Fatal("relations retained")
		}
		previous = current.Ref
	}
	if len(pool.states) != 1 || len(pool.requests) != 1 || len(pool.byKey) != 1 || s.Summary().NPCs != 0 {
		t.Fatal("cohort grew during churn")
	}
	t.Logf("GoActorView=%dB, reusable mutable slot=%dB; no Zone memory claim", unsafe.Sizeof(GoActorView{}), unsafe.Sizeof(goNPCSlotState{}))
}

func TestReusableNPCSlotsRejectWithoutConsumingAndFenceOwnership(t *testing.T) {
	s, pool := reusableSession(t, 1)
	body := snapshotForAmbient(t)
	n, _ := DecodeNPC(body)
	admit := func(body []byte, token uint64) wire.GoActorContext {
		npc, e := DecodeNPC(body)
		if e != nil {
			t.Fatal(e)
		}
		ctx := goBegin(body, npc.ID, wire.GoActorNPC, token)
		if _, _, e = s.ApplyContext(ctx); e != nil {
			t.Fatal(e)
		}
		return ctx
	}
	first := admit(body, 1)
	if _, err := s.ApplySnapshot(wire.Frame{Opcode: 2, Body: body}); err != nil {
		t.Fatal(err)
	}
	before := pool.Summary()
	other := append([]byte(nil), body...)
	// This ambient fixture has Creator0/reason0. Change both encoded identity
	// occurrences; the full production decoder below verifies the result.
	d := wire.NewDecoder(other)
	d.Take(32)
	firstID := d.Pos()
	d.U24()
	d.Text()
	d.Take(4)
	secondID := d.Pos()
	for _, offset := range []int{firstID, secondID} {
		other[offset], other[offset+1], other[offset+2] = byte(n.ID+1), byte((n.ID+1)>>8), byte((n.ID+1)>>16)
	}
	second := admit(other, 2)
	if _, err := s.ApplySnapshot(wire.Frame{Opcode: 2, Body: other}); err == nil || pool.Summary() != before {
		t.Fatal("occupied slot admitted", err)
	}
	if _, _, err := s.ApplyContext(goRetire(second)); err != nil || pool.Summary() != before {
		t.Fatal("pending retire released live slot", err)
	}
	view, _ := s.Lookup(n.ID)
	stale := goRetire(first)
	stale.Token++
	if _, _, err := s.ApplyContext(stale); err == nil || pool.Summary() != before {
		t.Fatal("stale retirement consumed slot")
	}
	pool.states[0].generation++
	if _, _, err := s.ApplyContext(goRetire(first)); err == nil || s.Summary().NPCs != 1 {
		t.Fatal("corrupt slot accepted")
	}
	pool.states[0].generation = view.Ref.Generation
	if _, _, err := s.ApplyContext(goRetire(first)); err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), body...)
	bad[0] ^= 0x40
	ctx := admit(bad, 3)
	before = pool.Summary()
	if _, err := s.ApplySnapshot(wire.Frame{Opcode: 2, Body: bad}); err == nil || pool.Summary() != before || s.Summary().NPCs != 0 {
		t.Fatal("unlisted descriptor consumed slot")
	}
	if _, _, err := s.ApplyContext(goRetire(ctx)); err != nil {
		t.Fatal(err)
	}
	ctx = admit(body, 4)
	s.generation = wire.GoActorMaxCounter
	if _, err := s.ApplySnapshot(wire.Frame{Opcode: 2, Body: body}); err == nil || pool.Summary() != before {
		t.Fatal("generation failure consumed slot")
	}
	q, a := goHelloPair()
	q.Profile, q.Features = s.owner.Profile, s.owner.Features
	a.Profile, a.Features = q.Profile, q.Features
	if _, err := NewGoActorSessionWithNPCSlots(q, a, 3, pool); err == nil {
		t.Fatal("pool claimed twice")
	}
	s.Close()
	if !pool.Summary().Closed || pool.Summary().Live != 0 || pool.owner != nil || pool.states[0] != (goNPCSlotState{}) {
		t.Fatal("close retained state/owner")
	}
	if _, err := NewGoActorSessionWithNPCSlots(q, a, 3, pool); err == nil {
		t.Fatal("ended pool reused")
	}
}

func TestReusableNPCSlotsConstructorOwnedExpectationsAndJSONBoundary(t *testing.T) {
	content := syntheticContent(t)
	request := []Spawn{syntheticSpawn()}
	pool, err := NewGoNPCSlotPool(content, request, SpawnContext{})
	if err != nil {
		t.Fatal(err)
	}
	request[0].SpawnerID++
	if pool.requests[0] != syntheticSpawn() {
		t.Fatal("expectation alias")
	}
	if _, err = NewGoNPCSlotPool(content, nil, SpawnContext{}); err == nil {
		t.Fatal("empty pool")
	}
	if _, err = NewGoNPCSlotPool(nil, request, SpawnContext{}); err == nil {
		t.Fatal("nil content")
	}
	bad := syntheticSpawn()
	bad.TemplateID++
	if _, err = NewGoNPCSlotPool(content, []Spawn{bad}, SpawnContext{}); err == nil {
		t.Fatal("catalog dependency bypass")
	}
	if _, err = NewGoNPCSlotPool(content, []Spawn{syntheticSpawn()}, SpawnContext{LifeTime: float32(math.Inf(1))}); err == nil {
		t.Fatal("invalid context")
	}
	q, a := goHelloPair()
	if _, err = NewGoActorSessionWithNPCSlots(q, a, 3, pool); err == nil || pool.claimed {
		t.Fatal("H1 claimed H4 policy")
	}
	q.Profile, q.Features = wire.GoActorProfileWorldStateV4, wire.GoActorWorldStateFeaturesV4
	a.Profile, a.Features = q.Profile, q.Features
	if _, err = NewGoActorSessionWithNPCSlots(q, a, 0, pool); err == nil || pool.claimed {
		t.Fatal("bad capacity claimed pool")
	}
	s, err := NewGoActorSessionWithNPCSlots(q, a, 3, pool)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	body := snapshotForAmbient(t)
	n, _ := DecodeNPC(body)
	ctx := goBegin(body, n.ID, wire.GoActorNPC, 1)
	if _, _, err = s.ApplyContext(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ApplySnapshot(wire.Frame{Opcode: 2, Body: body}); err != nil {
		t.Fatal(err)
	}
	v, _ := s.Lookup(n.ID)
	encoded, err := json.Marshal(v)
	if err != nil || strings.Contains(string(encoded), "npcSlot") || strings.Contains(string(encoded), "Slot") {
		t.Fatal("private slot escaped", string(encoded), err)
	}
	if v.NPC.TemplateID != n.TemplateID || v.NPC.Name != n.Name || v.npcSlotPlusOne != 1 {
		t.Fatal("typed NPC value")
	}
}
