package wire

import (
	"encoding/binary"
	"testing"
)

func TestGoActorHelloProfilesAreExplicitAndNotDowngraded(t *testing.T) {
	v1 := GoActorHello{Kind: 1, ZoneID: 129, InstanceID: 7, Features: GoActorFeaturesV1}
	v2 := v1
	v2.Profile, v2.Features = GoActorProfileWorldDirectV2, GoActorWorldDirectFeaturesV2
	v3 := v1
	v3.Profile, v3.Features = GoActorProfileWorldThreatFactsV3, GoActorWorldThreatFactsFeaturesV3
	a, err := EncodeGoActorHello(v1)
	if err != nil {
		t.Fatal(err)
	}
	b, err := EncodeGoActorHello(v2)
	if err != nil {
		t.Fatal(err)
	}
	if string(a[:8]) != "AA10GOH1" || binary.LittleEndian.Uint16(a[8:10]) != 1 || string(b[:8]) != "AA10GOH2" || binary.LittleEndian.Uint16(b[8:10]) != 2 {
		t.Fatal("profile envelope")
	}
	c, err := EncodeGoActorHello(v3)
	if err != nil || string(c[:8]) != "AA10GOH3" || binary.LittleEndian.Uint16(c[8:10]) != 3 {
		t.Fatal("World-authoritative facts profile envelope", err)
	}
	for _, h := range []GoActorHello{v1, v2, v3} {
		body, err := EncodeGoActorHello(h)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DecodeGoActorHello(body[:])
		if err != nil || got != h {
			t.Fatal(got, err)
		}
		ack := h
		ack.Kind = 2
		ack.Epoch = 17
		body, err = EncodeGoActorHello(ack)
		if err != nil {
			t.Fatal(err)
		}
		got, err = DecodeGoActorHello(body[:])
		if err != nil || got != ack {
			t.Fatal(got, err)
		}
	}
	for _, original := range [][GoActorHelloBytes]byte{a, b, c} {
		for _, offset := range []int{7, 8, 20} {
			bad := original
			bad[offset] ^= 3
			if _, err := DecodeGoActorHello(bad[:]); err == nil {
				t.Fatalf("mixed profile admitted at%d", offset)
			}
		}
	}
	for _, h := range []GoActorHello{
		{Profile: GoActorProfileV1, Kind: 1, ZoneID: 129, Features: GoActorWorldDirectFeaturesV2},
		{Profile: GoActorProfileWorldDirectV2, Kind: 1, ZoneID: 129, Features: GoActorFeaturesV1},
		{Profile: GoActorProfile(2), Kind: 1, ZoneID: 129, Features: GoActorWorldDirectFeaturesV2},
		{Profile: GoActorProfileWorldThreatFactsV3, Kind: 1, ZoneID: 129, Features: GoActorFeaturesV1},
		{Profile: GoActorProfileWorldDirectV2, Kind: 1, ZoneID: 129, Features: GoActorWorldThreatFactsFeaturesV3},
		{Profile: GoActorProfile(3), Kind: 1, ZoneID: 129, Features: GoActorWorldThreatFactsFeaturesV3},
	} {
		if _, err := EncodeGoActorHello(h); err == nil {
			t.Fatal("inconsistent profile encoded")
		}
	}
}
