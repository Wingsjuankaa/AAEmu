package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"sync"
	"testing"
)

func factsWireLife(token uint64, id uint32, kind GoActorKind) WorldThreatLife {
	return WorldThreatLife{Token: token, ID: id, Kind: kind, SnapshotSHA256: sha256.Sum256([]byte{byte(token), byte(id)})}
}
func factsWireSnapshot() WorldThreatSnapshot {
	return WorldThreatSnapshot{ZoneID: 61, InstanceID: 9, Epoch: 7, Sequence: 1, WorldRevision: 37, Baseline: true, Owner: factsWireLife(900, 100, GoActorNPC), Rows: []WorldThreatRow{{Source: factsWireLife(500, 10, GoActorCharacter), Damage: math.MinInt32, Heal: math.MaxInt32, Direct: -1}}}
}
func TestWorldThreatFactsIndependentVectors(t *testing.T) {
	path := os.Getenv("ZONEGO_WORLD_THREAT_FACTS_VECTORS")
	if path == "" {
		t.Skip("independent proposed-schema Python vectors require explicit path")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		Vectors []struct {
			Name, SnapshotHex, AckHex, SnapshotSHA256 string
			Sequence, Revision, Previous              uint64
			Flags, Count                              uint32
		}
	}
	// JSON field names with underscores are pinned explicitly.
	var raw struct {
		Vectors []struct {
			Name           string `json:"name"`
			SnapshotHex    string `json:"snapshot_hex"`
			AckHex         string `json:"ack_hex"`
			SnapshotSHA256 string `json:"snapshot_sha256"`
			Sequence       uint64 `json:"sequence"`
			Revision       uint64 `json:"revision"`
			Previous       uint64 `json:"previous"`
			Flags          uint32 `json:"flags"`
			Count          uint32 `json:"count"`
		}
	}
	_ = root
	if err = json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.Vectors) != 4 {
		t.Fatal("fixture count")
	}
	for _, v := range raw.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			body, e := hex.DecodeString(v.SnapshotHex)
			if e != nil {
				t.Fatal(e)
			}
			ackBytes, e := hex.DecodeString(v.AckHex)
			if e != nil {
				t.Fatal(e)
			}
			s, e := DecodeWorldThreatSnapshot(body)
			if e != nil {
				t.Fatal(e)
			}
			if s.Sequence != v.Sequence || s.WorldRevision != v.Revision || s.PreviousRevision != v.Previous || worldThreatFlags(s.Baseline, s.OwnerDead) != v.Flags || len(s.Rows) != int(v.Count) {
				t.Fatal("projection")
			}
			if len(body) != 112+60*int(v.Count) || s.Owner.Token != 900 || s.Owner.ID != 100 || s.Owner.Kind != GoActorNPC {
				t.Fatal("layout")
			}
			if v.Name == "signed-self" && (s.Rows[0].Damage != math.MinInt32 || s.Rows[0].Heal != math.MaxInt32 || s.Rows[0].Direct != -1 || s.Rows[0].Total() != -2 || s.Rows[1].Source != s.Owner) {
				t.Fatal("signed components/self")
			}
			got, e := EncodeWorldThreatSnapshot(s)
			if e != nil || !bytes.Equal(body, got) {
				t.Fatal("canonical snapshot", e)
			}
			h := sha256.Sum256(body)
			if hex.EncodeToString(h[:]) != v.SnapshotSHA256 {
				t.Fatal("canonical SHA")
			}
			a, e := DecodeWorldThreatAck(ackBytes)
			if e != nil {
				t.Fatal(e)
			}
			if a.SnapshotSHA256 != h || a.Owner != s.Owner || a.RowCount != v.Count || a.Sequence != s.Sequence || a.WorldRevision != s.WorldRevision || a.PreviousRevision != s.PreviousRevision || a.Baseline != s.Baseline || a.OwnerDead != s.OwnerDead {
				t.Fatal("ACK correlation")
			}
			out, e := EncodeWorldThreatAck(a)
			if e != nil || !bytes.Equal(ackBytes, out[:]) {
				t.Fatal("ACK bytes", e)
			}
		})
	}
}
func TestWorldThreatFactsWireRejects(t *testing.T) {
	s := factsWireSnapshot()
	good, _ := EncodeWorldThreatSnapshot(s)
	for n := 0; n < len(good); n++ {
		if _, e := DecodeWorldThreatSnapshot(good[:n]); !errors.Is(e, ErrWorldThreatFactsWireLab) {
			t.Fatalf("truncation %d: %v", n, e)
		}
	}
	for _, f := range []func([]byte){func(b []byte) { b[0] ^= 1 }, func(b []byte) { b[8] = 2 }, func(b []byte) { b[10] = 2 }, func(b []byte) { b[12]-- }, func(b []byte) { b[56] = 4 }, func(b []byte) { b[60] = 129 }, func(b []byte) { b[64+13] = 1 }, func(b []byte) { b[112+15] = 1 }, func(b []byte) { b[112+12] = 9 }, func(b []byte) { binary.LittleEndian.PutUint64(b[16:], 1<<63) }, func(b []byte) { binary.LittleEndian.PutUint64(b[40:], 0) }} {
		b := bytes.Clone(good)
		f(b)
		if _, e := DecodeWorldThreatSnapshot(b); e == nil {
			t.Fatal("accepted malformed snapshot")
		}
	}
	if _, e := DecodeWorldThreatSnapshot(append(bytes.Clone(good), 0)); e == nil {
		t.Fatal("trailing byte")
	}
	invalid := []WorldThreatSnapshot{s, s, s, s, s, s, s, s, s, s, s}
	invalid[0].Rows = append([]WorldThreatRow(nil), s.Rows...)
	invalid[0].Rows = append(invalid[0].Rows, invalid[0].Rows[0])
	invalid[1].OwnerDead = true
	invalid[2].Owner.Kind = GoActorCharacter
	invalid[3].Baseline = false
	invalid[4].PreviousRevision = 1
	invalid[5].Rows = []WorldThreatRow{{Source: factsWireLife(9, 11, GoActorCharacter)}, {Source: factsWireLife(8, 10, GoActorCharacter)}}
	invalid[6].Rows = []WorldThreatRow{{Source: factsWireLife(500, 10, GoActorCharacter)}, {Source: factsWireLife(500, 11, GoActorCharacter)}}
	invalid[7].Rows = []WorldThreatRow{{Source: factsWireLife(901, 100, GoActorNPC)}}
	invalid[8].Rows = []WorldThreatRow{{Source: factsWireLife(900, 101, GoActorNPC)}}
	invalid[9].Sequence = 0
	invalid[10].ZoneID = 0
	for i, bad := range invalid {
		if _, e := EncodeWorldThreatSnapshot(bad); e == nil {
			t.Fatalf("case %d", i)
		}
	}
	a := WorldThreatAck{ZoneID: s.ZoneID, InstanceID: s.InstanceID, Epoch: s.Epoch, Sequence: s.Sequence, WorldRevision: s.WorldRevision, Baseline: true, Owner: s.Owner, RowCount: 1}
	ab, _ := EncodeWorldThreatAck(a)
	for n := 0; n < len(ab); n++ {
		if _, e := DecodeWorldThreatAck(ab[:n]); e == nil {
			t.Fatalf("ACK trunc %d", n)
		}
	}
	for _, off := range []int{0, 8, 10, 12, 101, 140} {
		b := bytes.Clone(ab[:])
		b[off] ^= 4
		if _, e := DecodeWorldThreatAck(b); e == nil {
			t.Fatalf("ACK invalid @%d", off)
		}
	}
	a.RowCount = 129
	if _, e := EncodeWorldThreatAck(a); e == nil {
		t.Fatal("ACK count")
	}
	a.RowCount = 1
	a.OwnerDead = true
	if _, e := EncodeWorldThreatAck(a); e == nil {
		t.Fatal("terminal rows")
	}
}
func TestWorldThreatFactsWireOwnershipAndAllocation(t *testing.T) {
	s := factsWireSnapshot()
	before := append([]WorldThreatRow(nil), s.Rows...)
	b, e := EncodeWorldThreatSnapshot(s)
	if e != nil {
		t.Fatal(e)
	}
	decoded, e := DecodeWorldThreatSnapshot(b)
	if e != nil {
		t.Fatal(e)
	}
	expected := decoded.Rows[0]
	clear(b)
	s.Rows[0].Damage = 0
	if decoded.Rows[0] != expected || before[0].Damage != math.MinInt32 {
		t.Fatal("input alias")
	}
	encoded, _ := EncodeWorldThreatSnapshot(decoded)
	decoded.Rows[0].Damage = 42
	if binary.LittleEndian.Uint32(encoded[160:]) != uint32(1<<31) {
		t.Fatal("output alias")
	}
	a := WorldThreatAck{ZoneID: 61, Epoch: 1, Sequence: 1, WorldRevision: 1, Baseline: true, Owner: factsWireLife(1, 1, GoActorNPC)}
	if n := testing.AllocsPerRun(100, func() {
		out, e := EncodeWorldThreatAck(a)
		if e != nil {
			panic(e)
		}
		if _, e = DecodeWorldThreatAck(out[:]); e != nil {
			panic(e)
		}
	}); n != 0 {
		t.Fatal("ACK allocs", n)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				v, e := DecodeWorldThreatSnapshot(encoded)
				if e != nil || v.Rows[0].Damage != math.MinInt32 {
					t.Error("shared immutable read", e)
					return
				}
			}
		}()
	}
	wg.Wait()
}
func FuzzWorldThreatFactsWire(f *testing.F) {
	b, _ := EncodeWorldThreatSnapshot(factsWireSnapshot())
	f.Add(b)
	f.Add([]byte("AA10WTF1"))
	f.Fuzz(func(t *testing.T, b []byte) {
		s, e := DecodeWorldThreatSnapshot(b)
		if e == nil {
			out, e := EncodeWorldThreatSnapshot(s)
			if e != nil || !bytes.Equal(out, b) {
				t.Fatal("noncanonical snapshot", e)
			}
			s2, e := DecodeWorldThreatSnapshot(out)
			if e != nil || !reflect.DeepEqual(s, s2) {
				t.Fatal("roundtrip", e)
			}
		}
		a, e := DecodeWorldThreatAck(b)
		if e == nil {
			out, e := EncodeWorldThreatAck(a)
			if e != nil || !bytes.Equal(out[:], b) {
				t.Fatal("noncanonical ACK", e)
			}
		}
	})
}
