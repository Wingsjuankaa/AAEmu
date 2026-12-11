package entity

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"testing"
)

func TestSampledSlotRebindKeepsCapabilityAndOrderedKeyIndexLab(t *testing.T) {
	s, p := reusableSession(t, 2)
	old := p.requests[0]
	next := old
	next.Table = 7
	next.Z += .5
	if err := p.RebindVacantNPCSlotLab(0, next); err != nil {
		t.Fatal(err)
	}
	if len(p.byKey) != 2 || len(p.byKey[keyOf(old)]) != 1 || p.byKey[keyOf(old)][0] != 1 || len(p.byKey[keyOf(next)]) != 1 || p.byKey[keyOf(next)][0] != 0 {
		t.Fatal("stale slot key retained", p.byKey)
	}
	if err := p.RebindVacantNPCSlotLab(0, old); err != nil || len(p.byKey) != 1 || len(p.byKey[keyOf(old)]) != 2 || p.byKey[keyOf(old)][0] != 0 || p.byKey[keyOf(old)][1] != 1 {
		t.Fatal("first-free slot order changed", p.byKey, err)
	}
	bad := old
	bad.TemplateID++
	if err := p.RebindVacantNPCSlotLab(0, bad); err == nil || p.requests[0] != old || len(p.byKey) != 1 {
		t.Fatal("capability expanded", err)
	}
	body := snapshotForAmbient(t)
	n, err := DecodeNPC(body)
	if err != nil {
		t.Fatal(err)
	}
	ctx := goBegin(body, n.ID, wire.GoActorNPC, 1)
	if _, _, err = s.ApplyContext(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ApplySnapshot(wire.Frame{Opcode: 2, Body: body}); err != nil {
		t.Fatal(err)
	}
	if err := p.RebindVacantNPCSlotLab(0, next); err == nil || p.requests[0] != old {
		t.Fatal("live slot rebound", err)
	}
}
