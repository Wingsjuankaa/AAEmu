package entity

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"testing"
)

func TestWorldThreatGameEvidenceCannotEnterOlderProfile(t *testing.T) {
	c, n, p := factsCoordinator(t)
	s := factsSnapshot(n, p)
	s.HasGameEvidence = true
	s.GameEvidence = make([]byte, wire.GameAggroEvidenceSlotBytes)
	if _, _, err := c.ApplyWorldSnapshot(s); err == nil {
		t.Fatal("H3 profile accepted Scene-only extension")
	}
	if c.Summary().Table.Owners != 0 {
		t.Fatal("profile rejection partially mutated replica")
	}
	s.HasGameEvidence = false
	s.GameEvidence = nil
	if _, _, err := c.ApplyWorldSnapshot(s); err != nil {
		t.Fatal("legacy snapshot no longer accepted", err)
	}
}
