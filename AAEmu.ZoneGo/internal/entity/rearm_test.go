package entity

import (
	"encoding/binary"
	"reflect"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func TestRetiredTrailingStateIsBoundedAndWorldIDCanBeReused(t *testing.T) {
	s := syntheticSpawn()
	r, _ := NewRegistry(syntheticContent(t), []Spawn{s})
	r.Start()
	r.RetireSlots([]int{0})
	if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, s, 1000)}); err != nil {
		t.Fatal(err)
	}
	faction := make([]byte, 12)
	faction[0], faction[1] = 0xe8, 3
	binary.LittleEndian.PutUint32(faction[7:11], 41)
	for _, f := range []wire.Frame{{Opcode: 0x19, Body: faction}, {Opcode: 0x36, Body: []byte{0xe8, 3, 0, 1}}} {
		before := r.Summary()
		if _, _, err := r.Apply(f); err != nil || r.Summary() != before {
			t.Fatal("trailing state after retirement", err)
		}
		bad := f
		bad.Body = append([]byte(nil), f.Body...)
		bad.Body[0]++
		if _, _, err := r.Apply(bad); err == nil {
			t.Fatal("unknown ID accepted")
		}
		bad = f
		bad.Body = bad.Body[:len(bad.Body)-1]
		if _, _, err := r.Apply(bad); err == nil {
			t.Fatal("truncated trailing state accepted")
		}
	}
	if _, err := r.Rearm([]SlotSpawn{{0, s}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, s, 1000)}); err != nil {
		t.Fatal("World-owned ID reuse rejected", err)
	}
	if len(r.retiredByID) != 0 || r.retiredIDs[0] != 0 {
		t.Fatal("stale retirement marker survived ID reuse")
	}
	if _, _, err := r.Apply(wire.Frame{Opcode: 0x19, Body: faction}); err != nil || r.actors[1000].factionID != 41 {
		t.Fatal("reused actor state lost", err)
	}
}

func TestIndependentRearmKeepsOtherSlotsLiveAndStorageBounded(t *testing.T) {
	s := syntheticSpawn()
	other := s
	other.SpawnerID++
	r, err := NewRegistry(syntheticContent(t), []Spawn{s, other})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Start(); err != nil {
		t.Fatal(err)
	}
	for slot, spawn := range []Spawn{s, other} {
		if _, _, err = r.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, spawn, uint32(1000+slot))}); err != nil {
			t.Fatal(err)
		}
	}
	for generation := uint64(2); generation <= 50; generation++ {
		if frames, err := r.RetireSlots([]int{0}); err != nil || len(frames) != 1 {
			t.Fatal(frames, err)
		}
		f, err := r.Rearm([]SlotSpawn{{0, s}})
		if err != nil || len(f) != 1 {
			t.Fatal(f, err)
		}
		if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, s, uint32(1000+generation))}); err != nil {
			t.Fatal(err)
		}
		a, _ := r.SlotState(0)
		b, _ := r.SlotState(1)
		if a.Generation != generation || a.Pending || a.LiveID == 0 || b.LiveID != 1001 || b.Generation != 1 || r.LastResolvedGeneration() != generation {
			t.Fatal(a, b)
		}
		if len(r.requests) != 2 || len(r.ordered) != 2 || len(r.actors) != 2 || r.pendingCount != 0 || len(r.retiredByID) > 2 {
			t.Fatal("cycle grew slot storage", r.Summary())
		}
	}
	if r.Summary().Requested != 51 || r.Summary().Created != 51 || r.Summary().Removed != 49 {
		t.Fatal(r.Summary())
	}
}

func TestRetirementWhilePendingWaitsForReplyAndRemovesLateCreation(t *testing.T) {
	s := syntheticSpawn()
	r, _ := NewRegistry(syntheticContent(t), []Spawn{s})
	frames, _ := r.Start()
	if f, err := r.RetireSlots([]int{0}); err != nil || len(f) != 0 {
		t.Fatal(f, err)
	}
	before := r.Summary()
	if _, err := r.Rearm([]SlotSpawn{{0, s}}); err == nil || r.Summary() != before {
		t.Fatal("pending generation was reused")
	}
	f, kind, err := r.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, s, 1000)})
	if err != nil || kind != "npc_late_snapshot_retired" || len(f) != 1 || !reflect.DeepEqual(f[0], removeFrame(1000)) {
		t.Fatal(f, kind, err)
	}
	if state, _ := r.SlotState(0); !state.Retiring || state.Pending || state.LiveID != 0 || state.Generation != 1 {
		t.Fatal(state)
	}
	if r.Summary().LateRetired != 1 || r.Summary().Removed != 1 || r.Summary().Live != 0 {
		t.Fatal(r.Summary())
	}
	if _, err := r.Rearm([]SlotSpawn{{0, s}}); err != nil {
		t.Fatal(err)
	}
	// A rejection resolves the second occurrence without resurrecting the first.
	if _, _, err := r.Apply(wire.Frame{Opcode: 3, Body: frames[0].Body}); err != nil || r.LastResolvedGeneration() != 2 {
		t.Fatal(err)
	}
	if r.Summary().Pending != 0 || r.Summary().Rejected != 1 {
		t.Fatal(r.Summary())
	}
}

func TestRearmAndRetireValidationIsAtomicAcrossTheBatch(t *testing.T) {
	s := syntheticSpawn()
	other := s
	other.SpawnerID++
	r, _ := NewRegistry(syntheticContent(t), []Spawn{s, other})
	frames, _ := r.Start()
	for _, f := range frames {
		if _, _, err := r.Apply(wire.Frame{Opcode: 3, Body: f.Body}); err != nil {
			t.Fatal(err)
		}
	}
	bad := s
	bad.TemplateID = 1
	for _, batch := range [][]SlotSpawn{{{0, s}, {1, bad}}, {{0, s}, {0, s}}, {{2, s}}, {{-1, s}}} {
		before := r.Summary()
		state0, _ := r.SlotState(0)
		state1, _ := r.SlotState(1)
		if _, err := r.Rearm(batch); err == nil {
			t.Fatal("invalid batch accepted", batch)
		}
		a, _ := r.SlotState(0)
		b, _ := r.SlotState(1)
		if r.Summary() != before || a != state0 || b != state1 {
			t.Fatal("partial batch mutation")
		}
	}
	if _, err := r.Rearm([]SlotSpawn{{0, s}, {1, other}}); err != nil {
		t.Fatal(err)
	}
	for _, slots := range [][]int{{0, 2}, {0, 0}, {-1}} {
		before, _ := r.SlotState(0)
		if _, err := r.RetireSlots(slots); err == nil {
			t.Fatal("invalid retire accepted")
		}
		after, _ := r.SlotState(0)
		if after != before {
			t.Fatal("partial retirement")
		}
	}
}

func TestGroupRearmWithNewRuntimeIdentityAllowsOutOfOrderChildren(t *testing.T) {
	c := birthContent(t)
	p, err := c.PlanInitialPopulation(populationScene(t, birthGroupPoint(3, 3)), 179)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := NewRegistry(c, p.Spawns)
	first, _ := r.Start()
	for _, f := range first {
		if _, _, err := r.Apply(wire.Frame{Opcode: 3, Body: f.Body}); err != nil {
			t.Fatal(err)
		}
	}
	batch := make([]SlotSpawn, 3)
	for i := range batch {
		s := p.Spawns[i]
		s.GroupID = 100
		batch[i] = SlotSpawn{i, s}
	}
	if _, err := r.Rearm(batch); err != nil {
		t.Fatal(err)
	}
	for _, slot := range []int{2, 0, 1} {
		if _, _, err := r.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, batch[slot].Spawn, uint32(2000+slot))}); err != nil || r.LastResolvedSlot() != slot || r.LastResolvedGeneration() != 2 {
			t.Fatal(slot, err)
		}
	}
	// The other group's slots remain independently resolved at generation one.
	if state, _ := r.SlotState(3); state.Generation != 1 || state.Pending || state.LiveID != 0 {
		t.Fatal(state)
	}
}

func FuzzRearmLifecycle(f *testing.F) {
	f.Add([]byte{0, 2, 3, 1, 2, 0, 3, 2, 1})
	f.Add([]byte{3, 0, 2, 3, 1, 2, 0, 2, 0})
	f.Fuzz(func(t *testing.T, actions []byte) {
		if len(actions) > 128 {
			actions = actions[:128]
		}
		s := syntheticSpawn()
		r, err := NewRegistry(syntheticContent(t), []Spawn{s})
		if err != nil {
			t.Fatal(err)
		}
		r.Start()
		for _, action := range actions {
			state, _ := r.SlotState(0)
			switch action % 4 {
			case 0:
				if state.Pending {
					_, _, err = r.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, s, 1000)})
				}
			case 1:
				if state.Pending {
					frame, _ := s.AmbientFrame()
					_, _, err = r.Apply(wire.Frame{Opcode: 3, Body: frame.Body})
				}
			case 2:
				before := r.Summary()
				_, rearmErr := r.Rearm([]SlotSpawn{{0, s}})
				if state.Pending || state.LiveID != 0 {
					if rearmErr == nil || r.Summary() != before {
						t.Fatal("invalid rearm changed state")
					}
				} else if rearmErr != nil {
					t.Fatal(rearmErr)
				}
			case 3:
				_, err = r.RetireSlots([]int{0})
			}
			if err != nil {
				t.Fatal(err)
			}
			st, _ := r.SlotState(0)
			summary := r.Summary()
			if summary.Requested != summary.Created+summary.Rejected+summary.Pending || summary.Created != summary.Removed+summary.Live || summary.Pending > 1 || summary.Live > 1 || len(r.retiredByID) > 1 || len(r.requests) != 1 || (st.Pending && st.LiveID != 0) {
				t.Fatal(summary, st)
			}
		}
	})
}
