package entity

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
)

func signalBodies(t testing.TB) [][]byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/spawner-event-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Fixtures []struct {
			Frame string `json:"frame_hex"`
		}
	}
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	result := make([][]byte, 0, len(doc.Fixtures))
	for _, f := range doc.Fixtures {
		b, err := hex.DecodeString(f.Frame)
		if err != nil || len(b) != 37 || binary.LittleEndian.Uint16(b) != 35 || binary.LittleEndian.Uint16(b[2:]) != WZNpcSpawnerEvent {
			t.Fatal("invalid current C# fixture", err)
		}
		result = append(result, b[4:])
	}
	return result
}

func TestSpawnerEventCurrentCSharpProducerPreservesWidthsAndUnsignedEvent(t *testing.T) {
	bodies := signalBodies(t)
	if len(bodies) != 88 {
		t.Fatal(len(bodies))
	}
	for _, b := range bodies {
		p, err := DecodeSpawnerEvent(b)
		if err != nil || p.SpawnerID != 113075 || p.Code != b[4] || p.Reason != (SpawnReason{}) || p.LifeTime != 1.25 {
			t.Fatal(p, err)
		}
		if p.Creator.Type == 0 {
			if p.Creator.CharacterID != 0xfedcba9876543210 || p.Creator.Value != 0x89abcdef01234567 {
				t.Fatal("character wide identity truncated", p.Creator)
			}
		} else if p.Creator.Type != 1 || p.Creator.NPCID != 0x123456 || p.Creator.TemplateID != 0x76543210 || p.Creator.OwnerID != 0x10203040aabbccdd || p.Creator.Flag != 0xa5 {
			t.Fatal("NPC identity widths differ", p.Creator)
		}
		if p.DespawnOnCreatorDeath != (p.Code&1 != 0) || p.UseSummonerAggroTarget != (p.Code&2 != 0) {
			t.Fatal("suffix flags shifted", p)
		}
		// The current writer changes trailing Type but always emits reason 0.
		if spawn.PlanSignal(spawn.SignalPolicy{Enabled: true, TowerDefense: true}, p.Code, p.Reason.Type).Disposition != "ignored_tower_reason" {
			t.Fatal("trailing type was mistaken for reason", p)
		}
		for n := 0; n < len(b); n++ {
			if got, err := DecodeSpawnerEvent(b[:n]); err == nil || got != (SpawnerEvent{}) {
				t.Fatal("truncated packet published partial state", n, got, err)
			}
		}
	}
}

func TestSpawnerReasonUnionKeepsCreatorAndSuffixAligned(t *testing.T) {
	b := signalBodies(t)[0]
	for reason := 0; reason < 256; reason++ {
		payloads := [][]byte{nil}
		switch reason {
		case 1:
			payloads = [][]byte{{1, 2, 3, 4, 5, 6}}
		case 2, 4, 9:
			payloads = [][]byte{{1, 2, 3, 4}}
		case 3, 6:
			payloads = nil
			for kind, size := range []int{7, 15, 14, 12, 8} {
				v := make([]byte, size)
				v[0] = byte(kind)
				for i := 1; i < size; i++ {
					v[i] = byte(i)
				}
				payloads = append(payloads, v)
			}
		}
		for _, payload := range payloads {
			v := append(append(append([]byte{}, b[:5]...), byte(reason)), payload...)
			v = append(v, b[6:]...)
			p, err := DecodeSpawnerEvent(v)
			if err != nil || p.Reason.Type != byte(reason) || p.Creator.CharacterID != 0xfedcba9876543210 || p.LifeTime != 1.25 {
				t.Fatal(reason, payload, p, err)
			}
			if reason == 1 && (p.Reason.Scalar32 != 0x04030201 || p.Reason.Scalar16 != 0x0605) {
				t.Fatal(p)
			}
			if (reason == 3 || reason == 6) && (p.Reason.CastActionBytes != len(payload) || p.Reason.CastAction[0] != payload[0]) {
				t.Fatal(p)
			}
		}
	}
}

func TestSpawnerEventRejectsMalformedCreatorCastAndLifetimeAtomically(t *testing.T) {
	b := signalBodies(t)[0]
	for _, mutate := range []func([]byte) []byte{
		func(v []byte) []byte { v[6] = 2; return v },
		func(v []byte) []byte {
			binary.LittleEndian.PutUint32(v[len(v)-4:], math.Float32bits(float32(math.NaN())))
			return v
		},
		func(v []byte) []byte { return append(v, 0) },
		func(v []byte) []byte { return append(append(append([]byte{}, v[:5]...), 6, 255), v[6:]...) },
	} {
		v := mutate(append([]byte{}, b...))
		if got, err := DecodeSpawnerEvent(v); err == nil || got != (SpawnerEvent{}) {
			t.Fatal("malformed signal exposed partial data", got, err)
		}
	}
	if n := testing.AllocsPerRun(1000, func() { _, _ = DecodeSpawnerEvent(b) }); n != 0 {
		t.Fatal("bounded event decode allocated", n)
	}
}

func FuzzSpawnerEvent(f *testing.F) {
	for _, b := range signalBodies(f) {
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		p, err := DecodeSpawnerEvent(body)
		if err != nil && p != (SpawnerEvent{}) {
			t.Fatal("failed decode published data", p)
		}
		if err == nil && (len(body) < 33 || len(body) > 48 || p.Reason.CastActionBytes < 0 || p.Reason.CastActionBytes > 15 || p.Creator.Type > 1) {
			t.Fatal(p)
		}
	})
}
