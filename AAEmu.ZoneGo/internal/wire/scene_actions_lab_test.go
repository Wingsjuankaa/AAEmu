package wire

import "testing"

func TestSceneActionsCombatBitDoesNotChangeH5Admission(t *testing.T) {
	v := actionRequestFixture()
	for _, flags := range []uint8{2, 4, 10, 12} {
		v.Move.Flags = flags
		b, err := EncodeSceneActionRequest(v)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DecodeSceneActionRequest(b[:])
		if err != nil || got.Move.Flags != flags || got.Ticket != v.Ticket || got.Life != v.Life {
			t.Fatal(got, err)
		}
		if _, err := DecodeZoneActionRequest(b[:]); err == nil {
			t.Fatal("H5 accepted Scene envelope")
		}
		old := b
		copy(old[:8], "AA10ZAR1")
		_, err = DecodeZoneActionRequest(old[:])
		if (flags&8 != 0) != (err != nil) {
			t.Fatal("H5 combat-bit admission changed", flags, err)
		}
	}
	for _, flags := range []uint8{0, 1, 6, 8, 14, 255} {
		v.Move.Flags = flags
		if _, err := EncodeSceneActionRequest(v); err == nil {
			t.Fatal("unsupported scene movement", flags)
		}
	}
	v.Kind, v.Move, v.BaselineRevision, v.BaselineDigest = ZoneActionRemove, UnitMove{}, 0, [32]byte{}
	b, err := EncodeSceneActionRequest(v)
	if err != nil {
		t.Fatal(err)
	}
	b[188] = 8
	if _, err := DecodeSceneActionRequest(b[:]); err == nil {
		t.Fatal("Remove padding normalized away")
	}
}

func TestSceneACKCannotBeReadAsH5(t *testing.T) {
	a := ZoneActionAck{Ticket: actionRequestFixture().Ticket, Sequence: 1, Kind: ZoneActionMove,
		Life: actionRequestFixture().Life, Status: ZoneActionRejectedBeforeCommit}
	b, err := EncodeSceneActionAck(a)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeSceneActionAck(b[:])
	if err != nil || got != a {
		t.Fatal(got, err)
	}
	if _, err := DecodeZoneActionAck(b[:]); err == nil {
		t.Fatal("H5 accepted Scene ACK")
	}
	old, err := EncodeZoneActionAck(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeSceneActionAck(old[:]); err == nil {
		t.Fatal("Scene accepted H5 ACK")
	}
}
