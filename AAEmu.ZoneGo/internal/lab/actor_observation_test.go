package lab

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"testing"
)

func TestActorPeerWorldStateProfileAndLimitsAreExplicit(t *testing.T) {
	c := actorLabConfig()
	c.Profile = WorldStatePeerProfile
	if _, e := decodeActorPeerConfig(actorLabJSON(t, c)); e == nil {
		t.Fatal("H4 missing facts limits")
	}
	c.WorldFacts = &ActorPeerDirectLimits{MaxOwners: 4, MaxRowsPerOwner: 8, MaxRelations: 16}
	c.Zones[0].InstanceID = 0
	parsed, e := decodeActorPeerConfig(actorLabJSON(t, c))
	if e != nil {
		t.Fatal(e)
	}
	opts, e := actorPeerOptions(parsed)
	if e != nil {
		t.Fatal(e)
	}
	if opts[0].Hello.Profile != wire.GoActorProfileWorldStateV4 || opts[0].Hello.Features != wire.GoActorWorldStateFeaturesV4 || opts[0].WorldFacts == nil || opts[0].WorldDirect != nil {
		t.Fatal(opts)
	}
	c.Zones[0].InstanceID = ^uint32(0)
	if _, e = decodeActorPeerConfig(actorLabJSON(t, c)); e == nil {
		t.Fatal("H4 unplaced instance accepted")
	}
	c.Zones[0].InstanceID = 0
	c.WorldDirect = &ActorPeerDirectLimits{MaxOwners: 1, MaxRowsPerOwner: 1, MaxRelations: 1}
	if _, e = decodeActorPeerConfig(actorLabJSON(t, c)); e == nil {
		t.Fatal("H4 mixed arithmetic authority")
	}
}
