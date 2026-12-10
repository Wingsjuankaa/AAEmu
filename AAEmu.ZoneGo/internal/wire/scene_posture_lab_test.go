package wire

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"testing"
)

func TestScenePostureIntentGoldenAndLegacySeparationLab(t *testing.T) {
	for enabled, golden := range map[bool]string{false: "dfec2e375e1a8d3f57b5d3f78a97d8b338e9be46b73ba10af99bdab7ddde5f0a", true: "970b7a29666e86cefa299a52ad5ca09b954fa710d839aaa7bc4ed321f8091d7b"} {
		r := actionRequestFixture()
		r.Kind, r.Move, r.DefaultPostureEnabled = SceneActionDefaultPosture, UnitMove{}, enabled
		b, err := EncodeSceneActionRequest(r)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(b[:])) != golden {
			t.Fatal("independently packed golden", enabled, err)
		}
		got, err := DecodeSceneActionRequest(b[:])
		if err != nil || got != r {
			t.Fatal("posture roundtrip", got, err)
		}
		if _, err = EncodeZoneActionRequest(r); err == nil {
			t.Fatal("H5 accepts posture")
		}
		if _, err = DecodeZoneActionRequest(b[:]); err == nil {
			t.Fatal("H5 accepts Scene envelope")
		}
		for _, status := range []ZoneActionStatus{ZoneActionApplied, ZoneActionNoChange, ZoneActionRejectedBeforeCommit} {
			a := ZoneActionAck{Ticket: r.Ticket, Sequence: r.Sequence, Kind: r.Kind, Life: r.Life,
				RequestSHA256: sha256.Sum256(b[:]), BaselineRevision: r.BaselineRevision, BaselineDigest: r.BaselineDigest, Status: status}
			if status == ZoneActionApplied {
				a.Effects = SceneActionPostureCommitted
			}
			ack, err := EncodeSceneActionAck(a)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := DecodeSceneActionAck(ack[:])
			if err != nil || decoded != a {
				t.Fatal("posture ACK", err)
			}
			if _, err = DecodeZoneActionAck(ack[:]); err == nil {
				t.Fatal("H5 accepts posture ACK")
			}
			for _, mutate := range []func([]byte){func(x []byte) { x[202] = byte(SceneActionSkillAccepted) },
				func(x []byte) { x[204] = 1 }, func(x []byte) { x[223] = 1 }, func(x []byte) { x[200] = 4 }} {
				bad := ack
				mutate(bad[:])
				if _, err = DecodeSceneActionAck(bad[:]); err == nil {
					t.Fatal("bad ACK accepted")
				}
			}
		}
		mutations := []func([]byte){func(x []byte) { copy(x, "AA10ZSR1") }, func(x []byte) { x[10] = byte(SceneActionSetTarget) },
			func(x []byte) { x[168] = 40 }, func(x []byte) { x[172] = 1 }, func(x []byte) { x[176] = 2 },
			func(x []byte) { x[177] = 1 }, func(x []byte) { x[215] = 1 }, func(x []byte) { clear(x[96:128]) },
			func(x []byte) { clear(x[128:136]) }, func(x []byte) { clear(x[136:168]) }, func(x []byte) { x[92] = byte(GoActorCharacter) }}
		for i, mutate := range mutations {
			bad := b
			mutate(bad[:])
			if _, err = DecodeSceneActionRequest(bad[:]); err == nil {
				t.Fatal("bad posture union accepted", i)
			}
		}
		for n := 0; n < len(b); n++ {
			if _, err = DecodeSceneActionRequest(b[:n]); err == nil {
				t.Fatal("truncated posture", n)
			}
		}
		// Unknown reserved bytes and forged arm IDs cannot be disguised as Move.
		bad := b
		binary.LittleEndian.PutUint16(bad[10:], uint16(ZoneActionMove))
		if _, err = DecodeSceneActionRequest(bad[:]); err == nil {
			t.Fatal("ZSR3 disguised as Move")
		}
	}
	for _, kind := range []ZoneActionKind{ZoneActionMove, ZoneActionRemove, SceneActionSetTarget} {
		r := actionRequestFixture()
		if kind == SceneActionSetTarget {
			r = sceneTargetRequestFixture(kind)
		} else {
			r.Kind = kind
		}
		r.DefaultPostureEnabled = true
		if _, err := EncodeSceneActionRequest(r); err == nil {
			t.Fatal("posture boolean leaked into another arm", kind)
		}
	}
}
