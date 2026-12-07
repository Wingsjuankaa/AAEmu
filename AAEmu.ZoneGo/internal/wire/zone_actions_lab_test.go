package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"math"
	"testing"
)

func actionTicketFixture() ZoneActionTicket {
	return ZoneActionTicket{ZoneID: 129, ActorInstanceID: 7, RuntimeWorldID: 7, TransformInstanceID: 7, SpatialZoneID: 129, WorldSpawnRouteInstanceID: 7, NormalSessionID: 19, Generation: 1, ControlSerial: 9, ActorEpoch: 77}
}
func actionRequestFixture() ZoneActionRequest {
	return ZoneActionRequest{Ticket: actionTicketFixture(), Sequence: 1, Kind: ZoneActionMove, Life: WorldThreatLife{Token: 1, ID: 257, Kind: GoActorNPC, SnapshotSHA256: sha256.Sum256([]byte("birth"))}, BaselineRevision: 3, BaselineDigest: sha256.Sum256([]byte("baseline")), Move: UnitMove{ID: 257, Time: 123, Flags: 2, X: 1024.25, Y: -20, Z: 4, Velocity: [3]int16{math.MinInt16, 0, math.MaxInt16}, Rotation: [3]int8{-128, 0, 127}, Delta: [3]int8{-1, 2, -3}, Stance: -1, Alertness: 255, ActorFlags: 4}}
}
func TestZoneActionsHelloExactLegacyProfilesAndHelpers(t *testing.T) {
	for profile := GoActorProfileV1; profile <= GoActorProfileWorldActionsV5; profile++ {
		features := []uint32{0xf, 0x1f, 0x2f, 0x6f, 0xef}[profile]
		q := GoActorHello{Profile: profile, Kind: 1, ZoneID: 129, InstanceID: 7, Features: features}
		b, e := EncodeGoActorHello(q)
		if e != nil {
			t.Fatal(e)
		}
		if string(b[:8]) != "AA10GOH"+string(rune('1'+profile)) || binary.LittleEndian.Uint16(b[8:]) != uint16(profile)+1 {
			t.Fatal(b)
		}
		got, e := DecodeGoActorHello(b[:])
		if e != nil || got != q {
			t.Fatal(got, e)
		}
		q.Features ^= 0x80
		if q.Validate() == nil {
			t.Fatal("features subset accepted")
		}
		if profile.SupportsWorldState() != (profile == 3 || profile == 4) || profile.SupportsWorldFacts() != (profile >= 2) || profile.SupportsWorldActions() != (profile == 4) {
			t.Fatal("profile helpers")
		}
	}
	q := GoActorHello{Profile: GoActorProfileWorldActionsV5, Kind: 1, ZoneID: 129, InstanceID: math.MaxUint32, Features: 0xef}
	if q.Validate() == nil {
		t.Fatal("sentinel")
	}
	q.InstanceID = 0
	if q.Validate() != nil {
		t.Fatal("zero instance")
	}
	if GoActorProfile(99).SupportsWorldState() || GoActorProfile(99).SupportsWorldFacts() || GoActorProfile(99).SupportsWorldActions() {
		t.Fatal("unknown profile")
	}
}
func TestZoneActionsFixedCodecOriginalMovementAndBaseline(t *testing.T) {
	r := actionRequestFixture()
	b, e := EncodeZoneActionRequest(r)
	if e != nil {
		t.Fatal(e)
	}
	original, e := EncodeUnitMoves([]UnitMove{r.Move})
	if e != nil || !bytes.Equal(original.Body, b[176:]) {
		t.Fatal("original movement differs", e)
	}
	got, e := DecodeZoneActionRequest(b[:])
	if e != nil {
		t.Fatal(e)
	}
	again, e := EncodeZoneActionRequest(got)
	if e != nil || again != b {
		t.Fatal("canonical roundtrip", e)
	}
	state := ActorObservationState{RuntimeWorldID: 7, CoordinateFrame: 1, Flags: ActorObservationVisible, HP: 127, MP: -17, Scale: 1.25, WorldPosition: [3]float32{1024.25, -20, 4}, WorldRotationRadians: [3]float32{0, math.Float32frombits(0x80000000), 1}}
	baseline, e := EncodeZoneActionBaseline(77, 129, 7, r.Life, 3, state)
	if e != nil {
		t.Fatal(e)
	}
	digest, e := ZoneActionBaselineDigest(77, 129, 7, r.Life, 3, state)
	if e != nil || digest != sha256.Sum256(baseline[:]) || string(baseline[:8]) != "AA10ZAB1" || int32(binary.LittleEndian.Uint32(baseline[96:])) != -17 || binary.LittleEndian.Uint32(baseline[120:]) != 0x80000000 {
		t.Fatal("baseline", e)
	}
	for _, kind := range []ZoneActionKind{ZoneActionMove, ZoneActionRemove} {
		for status := ZoneActionApplied; status <= ZoneActionRejectedBeforeCommit; status++ {
			a := ZoneActionAck{Kind: kind, Ticket: r.Ticket, Sequence: 1, Life: r.Life, RequestSHA256: sha256.Sum256(b[:]), Status: status}
			if kind == ZoneActionMove {
				a.BaselineRevision = 3
				a.BaselineDigest = r.BaselineDigest
				a.WorldPosition = [3]float32{math.Float32frombits(0x80000000), 12, 13}
				a.Rotation = [3]int8{-128, 0, 127}
			}
			if status == ZoneActionApplied {
				if kind == ZoneActionMove {
					a.Effects = ZoneActionWorldPoseCommitted
				} else {
					a.Effects = ZoneActionRetireCompleted
				}
			}
			raw, e := EncodeZoneActionAck(a)
			if e != nil {
				t.Fatal(e)
			}
			v, e := DecodeZoneActionAck(raw[:])
			if e != nil {
				t.Fatal(e)
			}
			raw2, e := EncodeZoneActionAck(v)
			if e != nil || raw2 != raw {
				t.Fatal("ACK signed zero changed", e)
			}
		}
	}
	for _, delay := range []int32{math.MinInt32, -1, 0, 1, math.MaxInt32} {
		rr := ZoneActionRequest{Ticket: r.Ticket, Sequence: 1, Kind: ZoneActionRemove, Life: r.Life, RemoveDelayMilliseconds: delay}
		raw, e := EncodeZoneActionRequest(rr)
		if e != nil {
			t.Fatal(e)
		}
		v, e := DecodeZoneActionRequest(raw[:])
		if e != nil || v != rr {
			t.Fatal(delay, v, e)
		}
	}
}
func TestZoneActionsRejectEntireMalformedEnvelope(t *testing.T) {
	raw, e := EncodeZoneActionRequest(actionRequestFixture())
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < len(raw); i++ {
		if _, e := DecodeZoneActionRequest(raw[:i]); e == nil {
			t.Fatal("truncation", i)
		}
	}
	if _, e := DecodeZoneActionRequest(append(raw[:], 0)); e == nil {
		t.Fatal("tail")
	}
	for _, at := range []int{0, 8, 10, 12, 16, 92, 93, 94, 95, 168, 172, 176, 183, 188, 214} {
		bad := raw
		bad[at] ^= 0xff
		if _, e := DecodeZoneActionRequest(bad[:]); e == nil {
			t.Fatal("bad accepted", at)
		}
	}
	r := actionRequestFixture()
	for _, v := range []float32{float32(math.NaN()), float32(math.Inf(1)), 524288, -524288} {
		r.Move.X = v
		if _, e := EncodeZoneActionRequest(r); e == nil {
			t.Fatal("unrepresentable")
		}
	}
	r = actionRequestFixture()
	r.Move.ActorFlags = 0x20
	if _, e := EncodeZoneActionRequest(r); e == nil {
		t.Fatal("union")
	}
	r = actionRequestFixture()
	r.Move.ID++
	if _, e := EncodeZoneActionRequest(r); e == nil {
		t.Fatal("life mismatch")
	}
	a := ZoneActionAck{Ticket: r.Ticket, Sequence: 1, Kind: ZoneActionRemove, Life: r.Life, Status: ZoneActionApplied, Effects: ZoneActionRetireCompleted}
	good, e := EncodeZoneActionAck(a)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < len(good); i++ {
		if _, e := DecodeZoneActionAck(good[:i]); e == nil {
			t.Fatal("ACK trunc", i)
		}
	}
	for _, at := range []int{200, 202, 204, 219, 220} {
		bad := good
		bad[at] ^= 0xff
		if _, e := DecodeZoneActionAck(bad[:]); e == nil {
			t.Fatal("ACK bad", at)
		}
	}
	a.WorldPosition[0] = math.Float32frombits(0x80000000)
	if a.Validate() == nil {
		t.Fatal("Remove negative zero")
	}
}
func TestZoneActionsValidCodecZeroAlloc(t *testing.T) {
	r := actionRequestFixture()
	raw, e := EncodeZoneActionRequest(r)
	if e != nil {
		t.Fatal(e)
	}
	a := ZoneActionAck{Ticket: r.Ticket, Sequence: 1, Kind: r.Kind, Life: r.Life, RequestSHA256: sha256.Sum256(raw[:]), BaselineRevision: 3, BaselineDigest: r.BaselineDigest, Status: ZoneActionNoChange}
	ack, e := EncodeZoneActionAck(a)
	if e != nil {
		t.Fatal(e)
	}
	if n := testing.AllocsPerRun(100, func() {
		_, e1 := EncodeZoneActionRequest(r)
		_, e2 := DecodeZoneActionRequest(raw[:])
		_, e3 := DecodeZoneActionAck(ack[:])
		if e1 != nil || e2 != nil || e3 != nil {
			panic("valid codec")
		}
	}); n != 0 {
		t.Fatal(n)
	}
}
func FuzzZoneActionWire(f *testing.F) {
	r, _ := EncodeZoneActionRequest(actionRequestFixture())
	f.Add(r[:])
	a, _ := EncodeZoneActionAck(ZoneActionAck{Ticket: actionTicketFixture(), Sequence: 1, Kind: ZoneActionRemove, Life: actionRequestFixture().Life, Status: ZoneActionNoChange})
	f.Add(a[:])
	f.Fuzz(func(t *testing.T, b []byte) {
		if r, e := DecodeZoneActionRequest(b); e == nil {
			enc, e := EncodeZoneActionRequest(r)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = DecodeZoneActionRequest(enc[:]); e != nil {
				t.Fatal(e)
			}
		}
		if a, e := DecodeZoneActionAck(b); e == nil {
			enc, e := EncodeZoneActionAck(a)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = DecodeZoneActionAck(enc[:]); e != nil {
				t.Fatal(e)
			}
		}
	})
}

func TestZoneActionsAbsentBaselineIsWorldRejectedNotWireMalformed(t *testing.T) {
	r := actionRequestFixture()
	r.BaselineRevision = 0
	r.BaselineDigest = [32]byte{9}
	b, e := EncodeZoneActionRequest(r)
	if e != nil {
		t.Fatal(e)
	}
	v, e := DecodeZoneActionRequest(b[:])
	if e != nil || v.BaselineRevision != 0 || v.BaselineDigest != r.BaselineDigest {
		t.Fatal(v, e)
	}
	a := ZoneActionAck{Ticket: r.Ticket, Sequence: r.Sequence, Kind: r.Kind, Life: r.Life, RequestSHA256: sha256.Sum256(b[:]), BaselineDigest: r.BaselineDigest, Status: ZoneActionRejectedBeforeCommit, WorldPosition: [3]float32{1, 2, 3}}
	ack, e := EncodeZoneActionAck(a)
	if e != nil {
		t.Fatal(e)
	}
	got, e := DecodeZoneActionAck(ack[:])
	if e != nil || got.BaselineRevision != 0 {
		t.Fatal(got, e)
	}
	r.BaselineRevision = GoActorMaxCounter + 1
	if _, e = EncodeZoneActionRequest(r); e == nil {
		t.Fatal("revision overflow")
	}
	if _, e = EncodeZoneActionBaseline(77, 129, 7, r.Life, 0, ActorObservationState{}); e == nil {
		t.Fatal("canonical baseline requires positive revision")
	}
}

func TestZoneActionsZeroNormalSessionHashIsStructuralValue(t *testing.T) {
	r := actionRequestFixture()
	r.Ticket.NormalSessionID = 0
	raw, e := EncodeZoneActionRequest(r)
	if e != nil {
		t.Fatal(e)
	}
	got, e := DecodeZoneActionRequest(raw[:])
	if e != nil || got.Ticket.NormalSessionID != 0 {
		t.Fatal(got, e)
	}
}
