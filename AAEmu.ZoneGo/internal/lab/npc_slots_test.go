package lab

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"testing"
)

func TestActorPeerReusableNPCSlotsAreExplicitAndIsolated(t *testing.T) {
	c := actorLabConfig()
	c.Zones[0].ReuseNPCSlots = true
	if _, err := decodeActorPeerConfig(actorLabJSON(t, c)); err == nil {
		t.Fatal("H1 reused NPC slots")
	}
	c.Profile = WorldStatePeerProfile
	c.WorldFacts = &ActorPeerDirectLimits{MaxOwners: 4, MaxRowsPerOwner: 8, MaxRelations: 16}
	if _, err := decodeActorPeerConfig(actorLabJSON(t, c)); err == nil {
		t.Fatal("missing cohort accepted")
	}
	c.Catalog = &ActorPeerCatalogRef{Path: "../entity/testdata/content.zgpack", SHA256: "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485"}
	c.Zones[0].Spawns = []entity.Spawn{{SpawnerID: 100200, SpawnerType: 9075, TemplateID: 0xf0e1d2c3, Scale: 1.25, X: -123.25, Y: 456.5, Z: 78.125}}
	second := c.Zones[0]
	second.InstanceID++
	c.Zones = append(c.Zones, second)
	parsed, err := decodeActorPeerConfig(actorLabJSON(t, c))
	if err != nil {
		t.Fatal(err)
	}
	opts, err := actorPeerOptions(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if opts[0].NPCPool != nil || opts[0].NPCSlots == nil || opts[0].NPCSlots == opts[1].NPCSlots {
		t.Fatal("pool policy/isolation")
	}
	ack := opts[0].Hello
	ack.Kind = 2
	ack.Epoch = 17
	s, err := entity.NewGoActorSessionWithNPCSlots(opts[0].Hello, ack, opts[0].Capacity, opts[0].NPCSlots)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if !opts[0].NPCSlots.Summary().Closed || opts[1].NPCSlots.Summary().Closed {
		t.Fatal("close crossed scope")
	}
	c.Zones[0].ReuseNPCSlots = false
	opts, err = actorPeerOptions(c)
	if err != nil {
		t.Fatal(err)
	}
	if opts[0].NPCSlots != nil || opts[0].NPCPool == nil || opts[0].NPCPool.Summary().Pending != 1 {
		t.Fatal("legacy default changed")
	}
}
