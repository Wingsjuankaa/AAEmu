package wire

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestNPCMobilitySceneEnvelopeAndSpeedProduct(t *testing.T) {
	m := NPCMobility{Epoch: 7, Life: WorldThreatLife{Token: 19, ID: 8172, Kind: GoActorNPC}, ObservationRevision: 2,
		ModelID: 10, Stance: 1, Flags: NPCMobilityMovementAllowed,
		BaseSpeedBits: math.Float32bits(1.8), MultiplierBits: math.Float32bits(1.3),
		EffectiveSpeedBits: math.Float32bits(float32(float32(1.8) * float32(1.3)))}
	b, err := EncodeNPCMobility(m)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeNPCMobility(b[:])
	if err != nil || got != m {
		t.Fatal(got, err)
	}
	// Wire offsets are contractual; these data do not grant permission to World.
	if len(b) != 144 || binary.LittleEndian.Uint32(b[112:]) != 10 || binary.LittleEndian.Uint64(b[72:]) != 2 {
		t.Fatal("layout")
	}
	for _, off := range []int{0, 8, 10, 12, 132, 143} {
		bad := b
		bad[off] ^= 0x40
		if _, err := DecodeNPCMobility(bad[:]); err == nil {
			t.Fatalf("accepted changed envelope/reserved %d", off)
		}
	}
	for _, change := range []func(*NPCMobility){
		func(v *NPCMobility) { v.Epoch = 0 },
		func(v *NPCMobility) { v.Life.Kind = GoActorCharacter },
		func(v *NPCMobility) { v.ObservationRevision = 0 },
		func(v *NPCMobility) { v.ModelID = 0 },
		func(v *NPCMobility) { v.Stance = -1 },
		func(v *NPCMobility) { v.Flags |= 4 },
		func(v *NPCMobility) { v.Flags |= 16 },
		func(v *NPCMobility) { v.BaseSpeedBits = math.Float32bits(float32(math.Inf(1))) },
		func(v *NPCMobility) { v.MultiplierBits = 0 },
		func(v *NPCMobility) { v.EffectiveSpeedBits++ },
		func(v *NPCMobility) { v.AggroRangeGetterBits = math.Float32bits(.5) },
		func(v *NPCMobility) { v.AggroRangeGetterBits = math.Float32bits(2147483648) },
		func(v *NPCMobility) { v.AggroRangeGetterInt = 1 },
		func(v *NPCMobility) { v.BaseSpeedBits = 0; v.EffectiveSpeedBits = 0 },
	} {
		bad := m
		change(&bad)
		if _, err := EncodeNPCMobility(bad); err == nil {
			t.Fatal("accepted malformed mobility", bad)
		}
	}
	m.BaseSpeedBits, m.EffectiveSpeedBits, m.Flags = 0, 0, NPCMobilityInBattle
	if _, err := EncodeNPCMobility(m); err != nil {
		t.Fatal("blocked zero-speed sample", err)
	}
}

func TestNPCMobilityTurnFactsAreIndependentAndCannotDefaultToPermission(t *testing.T) {
	m := NPCMobility{Epoch: 7, Life: WorldThreatLife{Token: 19, ID: 3497, Kind: GoActorNPC}, ObservationRevision: 2, ModelID: 10,
		BaseSpeedBits: math.Float32bits(5.4), MultiplierBits: math.Float32bits(1), EffectiveSpeedBits: math.Float32bits(5.4)}
	// Old envelopes remain representable but convey no turn fact/grant. A
	// current no-turn fact is distinct from both unknown and movement denial.
	for _, flags := range []NPCMobilityFlags{0, NPCMobilityTurnFactsKnown, NPCMobilityTurnFactsKnown | NPCMobilityMovementAllowed, NPCMobilityTurnFactsKnown | NPCMobilityCanTurn} {
		m.Flags = flags
		b, e := EncodeNPCMobility(m)
		if e != nil {
			t.Fatal(flags, e)
		}
		got, e := DecodeNPCMobility(b[:])
		if e != nil || got != m {
			t.Fatal(flags, got, e)
		}
		if binary.LittleEndian.Uint16(b[118:]) != uint16(flags) {
			t.Fatal("turn wire flags")
		}
	}
	m.Flags = NPCMobilityCanTurn
	if _, e := EncodeNPCMobility(m); e == nil {
		t.Fatal("permission without known facts")
	}
}

func TestSceneV6CannotDowngradeToPreviousHello(t *testing.T) {
	h := GoActorHello{Profile: GoActorProfileWorldSceneV6, Kind: 1, ZoneID: 179, InstanceID: 7, Features: GoActorWorldSceneFeaturesV6}
	b, err := EncodeGoActorHello(h)
	if err != nil || string(b[:8]) != "AA10GOH6" || binary.LittleEndian.Uint16(b[8:]) != 6 {
		t.Fatal("explicit SceneV6", err)
	}
	got, err := DecodeGoActorHello(b[:])
	if err != nil || got != h || !h.Profile.SupportsWorldActions() || !h.Profile.SupportsWorldState() {
		t.Fatal(got, err)
	}
	for _, off := range []int{7, 8, 21} {
		bad := b
		bad[off] ^= 1
		if _, err := DecodeGoActorHello(bad[:]); err == nil {
			t.Fatal("mixed profile", off)
		}
	}
	h.Features = GoActorWorldActionsFeaturesV5
	if _, err := EncodeGoActorHello(h); err == nil {
		t.Fatal("old features admitted as SceneV6")
	}
}
