package actorpeer

import (
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func TestReusableNPCSlotsOptionPolicyCannotMixPoolsOrProfiles(t *testing.T) {
	o := Options{Hello: wire.GoActorHello{Kind: 1, ZoneID: 129, InstanceID: 7,
		Profile: wire.GoActorProfileWorldStateV4, Features: wire.GoActorWorldStateFeaturesV4},
		Capacity: 8, HandshakeTimeout: time.Second, WriteTimeout: time.Second, ReadTimeout: time.Second,
		WorldFacts: &aggro.WorldThreatFactsLimitsLab{MaxOwners: 2, MaxRowsPerOwner: 2, MaxRelations: 4},
		NPCSlots:   &entity.GoNPCSlotPool{}}
	// The pool is claimed/validated after Hello ACK, like the legacy registry.
	if err := o.validate(); err != nil {
		t.Fatal(err)
	}
	o.NPCPool = &entity.Registry{}
	if err := o.validate(); err == nil {
		t.Fatal("both NPC admission owners accepted")
	}
	o.NPCPool = nil
	o.Hello.Profile, o.Hello.Features = wire.GoActorProfileWorldThreatFactsV3, wire.GoActorWorldThreatFactsFeaturesV3
	if err := o.validate(); err == nil {
		t.Fatal("H3 selected H4 reusable slots")
	}
}
