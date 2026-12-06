package entity

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"testing"
)

func TestSlotPoolWaitsForUnitLeaseReleaseAndReusesBoundedSlots(t *testing.T) {
	s := syntheticSpawn()
	r, _ := NewRegistryPool(syntheticContent(t), 3)
	if frames, err := r.Start(); err != nil || len(frames) != 0 || r.Summary().Requested != 0 {
		t.Fatal(frames, err)
	}
	slots, err := r.AvailableSlots(3, make([]int, 0, 3))
	if err != nil {
		t.Fatal(err)
	}
	batch := make([]SlotSpawn, 3)
	for i, slot := range slots {
		batch[i] = SlotSpawn{slot, s}
	}
	frames, err := r.Rearm(batch)
	if err != nil || r.FreeSlotCount() != 0 {
		t.Fatal(err)
	}
	if r.ReleaseSlots(slots) == nil || r.FreeSlotCount() != 0 {
		t.Fatal("pending unit freed its slots")
	}
	for _, f := range frames {
		if _, _, err = r.Apply(wire.Frame{Opcode: 3, Body: f.Body}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = r.AvailableSlots(1, make([]int, 0, 1)); err == nil {
		t.Fatal("rejection freed a held unit's slots")
	}
	if r.ReleaseSlots([]int{slots[0], -1}) == nil || r.FreeSlotCount() != 0 {
		t.Fatal("invalid release partially mutated pool")
	}
	if err = r.ReleaseSlots(slots); err != nil || r.FreeSlotCount() != 3 {
		t.Fatal(err)
	}
	if r.ReleaseSlots(slots) == nil {
		t.Fatal("double lease release")
	}
	for n := 0; n < 100; n++ {
		chosen, _ := r.AvailableSlots(1, slots[:0])
		f, err := r.Rearm([]SlotSpawn{{chosen[0], s}})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err = r.Apply(wire.Frame{Opcode: 3, Body: f[0].Body}); err != nil {
			t.Fatal(err)
		}
		if err = r.ReleaseSlots(chosen); err != nil {
			t.Fatal(err)
		}
		if len(r.requests) != 3 || cap(r.freeSlots) != 3 || r.FreeSlotCount() != 3 {
			t.Fatal("pool grew history")
		}
	}
}
