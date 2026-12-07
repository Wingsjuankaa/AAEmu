package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"
)

type observationVector struct {
	Name        string `json:"name"`
	Observation string `json:"observation_hex"`
	ACK         string `json:"ack_hex"`
	SHA         string `json:"observation_sha256"`
}

func observationVectors(t testing.TB) []observationVector {
	t.Helper()
	b, e := os.ReadFile("testdata/actor-observation-vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	var input struct {
		Cases []observationVector `json:"cases"`
	}
	if e = json.Unmarshal(b, &input); e != nil || len(input.Cases) != 4 {
		t.Fatalf("mandatory independent vectors: %v", e)
	}
	return input.Cases
}
func observationHex(t testing.TB, s string) []byte {
	t.Helper()
	b, e := hex.DecodeString(s)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func TestActorObservationIndependentVectors(t *testing.T) {
	for _, v := range observationVectors(t) {
		t.Run(v.Name, func(t *testing.T) {
			b := observationHex(t, v.Observation)
			a := observationHex(t, v.ACK)
			s, e := DecodeActorObservation(b)
			if e != nil {
				t.Fatal(e)
			}
			got, e := EncodeActorObservation(s)
			if e != nil || !bytes.Equal(got[:], b) {
				t.Fatal("observation roundtrip", e)
			}
			ack, e := DecodeActorObservationAck(a)
			if e != nil {
				t.Fatal(e)
			}
			encoded, e := EncodeActorObservationAck(ack)
			if e != nil || !bytes.Equal(encoded[:], a) {
				t.Fatal("ACK roundtrip", e)
			}
			digest := sha256.Sum256(b)
			if digest != ack.ObservationSHA256 || hex.EncodeToString(digest[:]) != v.SHA {
				t.Fatal("independent canonical SHA")
			}
			if ack.Actor != s.Actor || ack.Epoch != s.Epoch || ack.Sequence != s.Sequence || ack.WorldStateRevision != s.WorldStateRevision ||
				ack.PreviousStateRevision != s.PreviousStateRevision || ack.ZoneID != s.ZoneID || ack.InstanceID != s.InstanceID ||
				ack.RuntimeWorldID != s.State.RuntimeWorldID || ack.CoordinateFrame != s.State.CoordinateFrame {
				t.Fatal("ACK correlation")
			}
			if (s.State.Flags&ActorObservationDead != 0) != (s.State.HP <= 0) {
				t.Fatal("raw signed HP/dead")
			}
			// A detached value must not alias the caller's input bytes.
			b[116] ^= 0xff
			if got[116] == b[116] {
				t.Fatal("input alias")
			}
		})
	}
}
func TestActorObservationRejectsBodiesAndProfiles(t *testing.T) {
	v := observationVectors(t)[0]
	original := observationHex(t, v.Observation)
	ack := observationHex(t, v.ACK)
	for n := 0; n < len(original); n++ {
		if _, e := DecodeActorObservation(original[:n]); e == nil {
			t.Fatal("truncated observation", n)
		}
	}
	for n := 0; n < len(ack); n++ {
		if _, e := DecodeActorObservationAck(ack[:n]); e == nil {
			t.Fatal("truncated ACK", n)
		}
	}
	if _, e := DecodeActorObservation(append(append([]byte{}, original...), 0)); e == nil {
		t.Fatal("observation trailing byte")
	}
	if _, e := DecodeActorObservationAck(append(append([]byte{}, ack...), 0)); e == nil {
		t.Fatal("ACK trailing byte")
	}
	bad := []func([]byte){
		func(b []byte) { b[0] ^= 1 }, func(b []byte) { b[8] = 2 }, func(b []byte) { b[10] = 2 },
		func(b []byte) { binary.LittleEndian.PutUint32(b[12:], 151) }, func(b []byte) { binary.LittleEndian.PutUint64(b[16:], 0) },
		func(b []byte) { binary.LittleEndian.PutUint64(b[24:], GoActorMaxCounter+1) }, func(b []byte) { binary.LittleEndian.PutUint32(b[32:], 0) },
		func(b []byte) { binary.LittleEndian.PutUint64(b[40:], 0) }, func(b []byte) { copy(b[48:56], b[40:48]) },
		func(b []byte) { binary.LittleEndian.PutUint64(b[56:], 0) }, func(b []byte) { binary.LittleEndian.PutUint32(b[64:], 1<<24) },
		func(b []byte) { b[68] = 2 }, func(b []byte) { b[69] = 1 }, func(b []byte) { b[70] = 1 }, func(b []byte) { b[71] = 1 },
		func(b []byte) { binary.LittleEndian.PutUint32(b[104:], 99) }, func(b []byte) { binary.LittleEndian.PutUint32(b[108:], 2) },
		func(b []byte) { b[112] |= 0x80 }, func(b []byte) { b[112] ^= 1 },
		func(b []byte) { binary.LittleEndian.PutUint32(b[124:], 0) }, func(b []byte) { binary.LittleEndian.PutUint32(b[124:], 0x80000000) },
		func(b []byte) { binary.LittleEndian.PutUint32(b[124:], 0x7fc00001) }, func(b []byte) { binary.LittleEndian.PutUint32(b[128:], 0x7f800000) },
		func(b []byte) { binary.LittleEndian.PutUint32(b[148:], 0xff800000) },
	}
	for i, mutate := range bad {
		b := append([]byte{}, original...)
		mutate(b)
		if _, e := DecodeActorObservation(b); e == nil {
			t.Fatal("accepted bad observation", i)
		}
	}
	for _, profile := range []GoActorProfile{GoActorProfileV1, GoActorProfileWorldDirectV2, GoActorProfileWorldThreatFactsV3, GoActorProfileWorldStateV4} {
		features := map[GoActorProfile]uint32{GoActorProfileV1: GoActorFeaturesV1, GoActorProfileWorldDirectV2: GoActorWorldDirectFeaturesV2,
			GoActorProfileWorldThreatFactsV3: GoActorWorldThreatFactsFeaturesV3, GoActorProfileWorldStateV4: GoActorWorldStateFeaturesV4}[profile]
		h := GoActorHello{Profile: profile, Kind: 1, ZoneID: 129, InstanceID: 0, Features: features}
		b, e := EncodeGoActorHello(h)
		if e != nil {
			t.Fatal(e)
		}
		got, e := DecodeGoActorHello(b[:])
		if e != nil || got != h {
			t.Fatal("profile", profile, e)
		}
		if profile == GoActorProfileWorldStateV4 {
			if string(b[:8]) != "AA10GOH4" || binary.LittleEndian.Uint16(b[8:]) != 4 {
				t.Fatal("H4 representation")
			}
			b[8] = 3
			if _, e = DecodeGoActorHello(b[:]); e == nil {
				t.Fatal("mixed profile")
			}
			h.InstanceID = math.MaxUint32
			if _, e = EncodeGoActorHello(h); e == nil {
				t.Fatal("H4 sentinel")
			}
		}
	}
}
func TestActorObservationValueAccessAllocations(t *testing.T) {
	v := observationVectors(t)[0]
	b := observationHex(t, v.Observation)
	a := observationHex(t, v.ACK)
	if n := testing.AllocsPerRun(1000, func() {
		s, e := DecodeActorObservation(b)
		if e != nil {
			panic(e)
		}
		out, e := EncodeActorObservation(s)
		if e != nil || !bytes.Equal(out[:], b) {
			panic("observation")
		}
		ack, e := DecodeActorObservationAck(a)
		if e != nil {
			panic(e)
		}
		got, e := EncodeActorObservationAck(ack)
		if e != nil || !bytes.Equal(got[:], a) {
			panic("ACK")
		}
	}); n != 0 {
		t.Fatal("successful fixed-body codec allocations", n)
	}
}
func FuzzActorObservationBodies(f *testing.F) {
	for _, v := range observationVectors(f) {
		f.Add(observationHex(f, v.Observation))
		f.Add(observationHex(f, v.ACK))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if s, e := DecodeActorObservation(b); e == nil {
			out, e := EncodeActorObservation(s)
			if e != nil || !bytes.Equal(out[:], b) {
				t.Fatal("observation canonical", e)
			}
		}
		if a, e := DecodeActorObservationAck(b); e == nil {
			out, e := EncodeActorObservationAck(a)
			if e != nil || !bytes.Equal(out[:], b) {
				t.Fatal("ACK canonical", e)
			}
		}
	})
}
