package entity

import (
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func TestNPCSlotRefTracksActualLifeAndNeverRevivesRetiredReference(t *testing.T) {
	s, pool := reusableSession(t, 1)
	if _, ok := (*GoNPCSlotPool)(nil).NPCSlotRef(0); ok {
		t.Fatal("nil pool")
	}
	for _, slot := range []int{-1, 0, 1} {
		if _, ok := pool.NPCSlotRef(slot); ok {
			t.Fatal("empty or out of range slot")
		}
	}
	body := snapshotForAmbient(t)
	n, err := DecodeNPC(body)
	if err != nil {
		t.Fatal(err)
	}
	var previous GoActorRef
	for token := uint64(1); token <= 16; token++ {
		c := goBegin(body, n.ID, wire.GoActorNPC, token)
		if _, _, err = s.ApplyContext(c); err != nil {
			t.Fatal(err)
		}
		if _, ok := pool.NPCSlotRef(0); ok {
			t.Fatal("pending context is not a committed life")
		}
		if _, err = s.ApplySnapshot(wire.Frame{Opcode: 2, Body: body}); err != nil {
			t.Fatal(err)
		}
		current, ok := pool.NPCSlotRef(0)
		view, found := s.Lookup(n.ID)
		if !ok || !found || current != view.Ref || current == previous {
			t.Fatal("slot did not resolve exact current life")
		}
		if token > 1 {
			if _, ok := s.Resolve(previous); ok {
				t.Fatal("old reference revived by slot reuse")
			}
		}
		pool.states[0].generation++
		if _, ok := pool.NPCSlotRef(0); ok {
			t.Fatal("stale generation returned a reference")
		}
		pool.states[0].generation = current.Generation
		if _, _, err = s.ApplyContext(goRetire(c)); err != nil {
			t.Fatal(err)
		}
		if _, ok := pool.NPCSlotRef(0); ok {
			t.Fatal("retired reference survived")
		}
		previous = current
	}
	s.Close()
	if _, ok := pool.NPCSlotRef(0); ok {
		t.Fatal("closed owner exposed a life")
	}
}
