package entity

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func immediateSignal(t *testing.T, id uint32, code byte, c SpawnContext) wire.Frame {
	t.Helper()
	r, n, err := reasonBytes(c.Reason)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 32+n)
	binary.LittleEndian.PutUint32(b, id)
	b[4] = code
	copy(b[5:], r[:n])
	writeCreator(b[5+n:22+n], c.Creator)
	binary.LittleEndian.PutUint32(b[22+n:], uint32(c.TrailingType))
	if c.DespawnOnCreatorDeath {
		b[26+n] = 1
	}
	if c.UseSummonerAggroTarget {
		b[27+n] = 1
	}
	binary.LittleEndian.PutUint32(b[28+n:], math.Float32bits(c.LifeTime))
	return wire.Frame{Opcode: WZNpcSpawnerEvent, Body: b}
}

func resolveImmediate(t *testing.T, p *PopulationRuntime, ns []PopulationNotice, c SpawnContext, base uint32, now int64) {
	t.Helper()
	for _, n := range ns {
		if !n.Immediate {
			continue
		}
		for _, s := range n.Spawns {
			_, kind, err := p.registry.Apply(wire.Frame{Opcode: 2, Body: snapshotWithContext(t, s, base, c)})
			base++
			if err != nil {
				t.Fatal(err)
			}
			if _, err = p.Observe(kind, now); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestImmediateGroupsCarryContextAndOneShotReplacementPreservesTheCapacityBoundary(t *testing.T) {
	p := signalPopulation(t)
	c := SpawnContext{Creator: Creator{Type: 1, NPCID: 0xabcdef, TemplateID: 0x87654321, OwnerID: 0xfedcba9876543210, Flag: 0x98}, Reason: SpawnReason{Type: 9, Scalar32: 23}, TrailingType: -17, LifeTime: 12.5, UseSummonerAggroTarget: true}
	frames, ns, n, err := p.ApplySpawnerSignal(immediateSignal(t, 30, 8, c), 0)
	if err != nil || len(frames) != 6 || len(ns) != 2 || n.ImmediateUnitsAnnounced != 2 || n.SynchronousAttempts != 2 || n.After.Active || n.After.Reserved != 2 || n.After.Queued != 0 {
		t.Fatal(n, err)
	}
	for _, notice := range ns {
		if !notice.Immediate || notice.Context == nil || *notice.Context != c || notice.Attempt.RetryMS != 0 {
			t.Fatal(notice)
		}
	}
	resolveImmediate(t, p, ns, c, 1000, 0)
	before := p.registry.Summary()
	keep := c
	keep.Reason = SpawnReason{Type: 4, Scalar32: 13}
	for _, signal := range []wire.Frame{immediateSignal(t, 30, 5, keep), immediateSignal(t, 30, 7, c), immediateSignal(t, 30, 8, c)} {
		f, _, n, err := p.ApplySpawnerSignal(signal, 1)
		if err != nil || len(f) != 0 || n.SynchronousAttempts != 0 || p.registry.Summary() != before {
			t.Fatal("full population was reannounced/removed", n, err)
		}
	}
	replacement := c
	replacement.Creator = Creator{CharacterID: 99}
	fresh, newNotices, n, err := p.ApplySpawnerSignal(immediateSignal(t, 30, 5, replacement), 2)
	if err != nil || len(fresh) != 12 || n.After.Active || n.ImmediateUnitsAnnounced != 2 {
		t.Fatal(n, err)
	}
	for i, f := range fresh {
		if (i < 6) == (f.Opcode == 2) {
			t.Fatal("remove-before-spawn ordering lost", i, f.Opcode)
		}
	}
	oldGroups := map[uint32]bool{}
	for _, notice := range ns {
		oldGroups[notice.Lease.Unit.GroupID] = true
	}
	for _, notice := range newNotices {
		if notice.Immediate && (oldGroups[notice.Lease.Unit.GroupID] || notice.Ref.Generation != 2) {
			t.Fatal("occurrence identity reused", notice)
		}
	}
	resolveImmediate(t, p, newNotices, replacement, 1100, 2)
	if p.registry.Summary().Live != 6 || p.registry.Summary().Removed != 6 || p.Summary().ReservedUnits != 2 {
		t.Fatal(p.registry.Summary())
	}
	checkPopulation(t, p)
}

func TestImmediateReplacementDoesNotReusePendingSlotsOrRetryWorldRejections(t *testing.T) {
	p := signalPopulation(t)
	_, old, err := p.Step(0)
	if err != nil {
		t.Fatal(err)
	}
	c := SpawnContext{Creator: Creator{CharacterID: 15}, Reason: SpawnReason{Type: 4, Scalar32: 1}}
	frames, ns, n, err := p.ApplySpawnerSignal(immediateSignal(t, 30, 5, SpawnContext{}), 1)
	if err != nil || len(frames) != 3 || n.After.Reserved != 2 || n.ImmediateUnitsAnnounced != 1 {
		t.Fatal(n, err)
	}
	for _, s := range old[0].Spawns {
		f, kind, err := p.registry.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, s, 1200+uint32(s.GroupMember))})
		if err != nil || len(f) != 1 || kind != "npc_late_snapshot_retired" {
			t.Fatal(kind, err)
		}
		if _, err = p.Observe(kind, 2); err != nil {
			t.Fatal(err)
		}
	}
	if p.Summary().ReservedUnits != 1 || p.placements[0].controller.State().Active {
		t.Fatal(p.Summary())
	}
	keep, kept, n, err := p.ApplySpawnerSignal(immediateSignal(t, 30, 5, c), 3)
	if err != nil || len(keep) != 3 || n.ImmediateUnitsAnnounced != 1 || p.registry.Summary().Pending != 6 {
		t.Fatal(n, err)
	}
	// Both current units remain pending. Neither full event may duplicate them.
	if f, _, n, err := p.ApplySpawnerSignal(immediateSignal(t, 30, 8, c), 4); err != nil || len(f) != 0 || n.SynchronousAttempts != 0 {
		t.Fatal(n, err)
	}
	for _, batch := range [][]PopulationNotice{ns, kept} {
		for _, notice := range batch {
			if !notice.Immediate {
				continue
			}
			for _, s := range notice.Spawns {
				f, _ := s.FrameWithContext(*notice.Context)
				_, kind, err := p.registry.Apply(wire.Frame{Opcode: 3, Body: f.Body})
				if err != nil {
					t.Fatal(err)
				}
				if _, err = p.Observe(kind, 5); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if p.registry.Summary().Requested != 9 || p.registry.Summary().Rejected != 6 || p.Summary().ReservedUnits != 0 {
		t.Fatal("asynchronous failures triggered immediate retries", p.registry.Summary())
	}
	if f, _, err := p.Step(100000); err != nil || len(f) != 0 {
		t.Fatal("one-shot became a recurring spawn", err)
	}
	checkPopulation(t, p)
}

func TestImmediateBirthBypassesClosedGameWindowAndUnknownContextIsAtomic(t *testing.T) {
	c := birthContent(t)
	p, err := NewControlledPopulationRuntime(c, populationScene(t, birthGroupPoint(14, 14)), controlBindings(t, c), 179)
	if err != nil {
		t.Fatal(err)
	}
	p.Start(0)
	p.ApplyHour(12, 0)
	if f, _, err := p.Step(1); err != nil || len(f) != 0 {
		t.Fatal("fixture window not closed", err)
	}
	if f, _, n, err := p.ApplySpawnerSignal(immediateSignal(t, 14, 8, SpawnContext{}), 1); err != nil || len(f) == 0 || n.ImmediateUnitsAnnounced == 0 || n.After.Active {
		t.Fatal(n, err)
	}
	q := signalPopulation(t)
	q.Step(0)
	bad := queueSignal(30, 5, 255)
	before, registryBefore, now := q.Summary(), q.registry.Summary(), q.now
	if _, _, _, err := q.ApplySpawnerSignal(bad, 10); err == nil || q.Summary() != before || q.registry.Summary() != registryBefore || q.now != now {
		t.Fatal("unsupported spawn context partially mutated queue")
	}
	q.nextGroup = math.MaxUint32
	if _, _, _, err := q.ApplySpawnerSignal(immediateSignal(t, 30, 5, SpawnContext{}), 10); err == nil || q.Summary() != before || q.registry.Summary() != registryBefore || q.now != now {
		t.Fatal("namespace exhaustion retired pending population")
	}
}

func FuzzImmediatePopulationOwnership(f *testing.F) {
	f.Add([]byte{8, 5, 7, 6, 1, 2, 8, 4, 5})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 48 {
			return
		}
		p := signalPopulation(t)
		for i, v := range data {
			now := int64(i * 1000)
			code := []byte{5, 7, 8, 6, 2, 1, 4, 3}[v%8]
			c := SpawnContext{Creator: Creator{CharacterID: uint64(v)}}
			if v&8 != 0 {
				c.Reason = SpawnReason{Type: 4, Scalar32: uint32(v)}
			}
			p.ApplySpawnerSignal(immediateSignal(t, 30, code, c), now)
			if _, _, err := p.Step(now); err != nil {
				t.Fatal(err)
			}
			for slot, owner := range p.owners {
				state, _ := p.registry.SlotState(slot)
				if !state.Pending || v&1 == 0 {
					continue
				}
				var pending pendingSpawn
				for _, entry := range p.registry.pending[keyOf(p.registry.requests[slot])] {
					if entry.slot == slot {
						pending = entry
						break
					}
				}
				var response wire.Frame
				if v&2 != 0 {
					context := SpawnContext{}
					if pending.context != nil {
						context = *pending.context
					}
					response = wire.Frame{Opcode: 2, Body: snapshotWithContext(t, pending.spawn, uint32(1500+i*10+slot), context)}
				} else {
					response = wire.Frame{Opcode: 3, Body: pending.body}
				}
				_, kind, err := p.registry.Apply(response)
				if err != nil {
					t.Fatal(slot, owner, err)
				}
				if _, err = p.Observe(kind, now); err != nil {
					t.Fatal(err)
				}
			}
			checkPopulation(t, p)
		}
	})
}
