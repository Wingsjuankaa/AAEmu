package wire

import "encoding/binary"

// Private intent, not a native ZW/SC opcode/body. World derives its original
// default animation from the qualified current NPC; Go cannot choose an ID.
const SceneActionDefaultPosture ZoneActionKind = 6
const SceneActionPostureCommitted ZoneActionEffects = 32

func validateScenePostureRequest(r ZoneActionRequest) error {
	if r.Kind != SceneActionDefaultPosture || r.Target != (SceneActionTarget{}) || r.Move != (UnitMove{}) ||
		r.RemoveDelayMilliseconds != 0 || !goActorCounter(r.BaselineRevision) || r.BaselineDigest == ([32]byte{}) ||
		r.Life.SnapshotSHA256 == ([32]byte{}) {
		return zoneActionBad("scene posture baseline/life/union")
	}
	return zoneActionCommon(r.Ticket, r.Sequence, ZoneActionMove, r.Life)
}

func encodeScenePostureRequest(r ZoneActionRequest) (b [ZoneActionRequestBytes]byte, err error) {
	if err = validateScenePostureRequest(r); err != nil {
		return
	}
	zoneActionPutHeader(b[:], "AA10ZSR3", r.Ticket, r.Sequence, r.Kind, r.Life)
	binary.LittleEndian.PutUint64(b[128:], r.BaselineRevision)
	copy(b[136:168], r.BaselineDigest[:])
	binary.LittleEndian.PutUint32(b[168:], 1)
	if r.DefaultPostureEnabled {
		b[176] = 1
	}
	return
}

func decodeScenePostureRequest(b []byte) (r ZoneActionRequest, err error) {
	if len(b) != ZoneActionRequestBytes || string(b[:8]) != "AA10ZSR3" ||
		ZoneActionKind(binary.LittleEndian.Uint16(b[10:])) != SceneActionDefaultPosture ||
		binary.LittleEndian.Uint32(b[168:]) != 1 || binary.LittleEndian.Uint32(b[172:]) != 0 || b[176] > 1 {
		return r, zoneActionBad("scene posture envelope/body")
	}
	for _, v := range b[177:] {
		if v != 0 {
			return r, zoneActionBad("scene posture reserved")
		}
	}
	var local [ZoneActionRequestBytes]byte
	copy(local[:], b)
	binary.LittleEndian.PutUint16(local[10:], uint16(ZoneActionMove))
	r.Ticket, r.Sequence, _, r.Life, err = zoneActionGetHeader(local[:], "AA10ZSR3")
	if err != nil {
		return
	}
	r.Kind, r.DefaultPostureEnabled = SceneActionDefaultPosture, b[176] == 1
	r.BaselineRevision = binary.LittleEndian.Uint64(b[128:])
	copy(r.BaselineDigest[:], b[136:168])
	err = validateScenePostureRequest(r)
	return
}

// Reuse the strict zero-pose Scene ACK shape and full ticket/life correlation;
// only this explicit arm/effect is extended. H5 and target effects stay exact.
func encodeScenePostureAck(a ZoneActionAck) (b [ZoneActionAckBytes]byte, err error) {
	if a.Kind != SceneActionDefaultPosture || a.Life.SnapshotSHA256 == ([32]byte{}) || a.BaselineDigest == ([32]byte{}) {
		return b, zoneActionBad("scene posture ACK life/baseline")
	}
	expected := ZoneActionEffects(0)
	if a.Status == ZoneActionApplied {
		expected = SceneActionPostureCommitted
	}
	if a.Effects != expected {
		return b, zoneActionBad("scene posture ACK effects")
	}
	a.Kind = SceneActionClearTarget
	if a.Status == ZoneActionApplied {
		a.Effects = SceneActionTargetCleared
	}
	b, err = encodeSceneTargetAck(a)
	if err == nil {
		binary.LittleEndian.PutUint16(b[10:], uint16(SceneActionDefaultPosture))
		binary.LittleEndian.PutUint16(b[202:], uint16(expected))
	}
	return
}

func decodeScenePostureAck(b []byte) (a ZoneActionAck, err error) {
	if len(b) != ZoneActionAckBytes || string(b[:8]) != "AA10ZSA1" ||
		ZoneActionKind(binary.LittleEndian.Uint16(b[10:])) != SceneActionDefaultPosture {
		return a, zoneActionBad("scene posture ACK envelope")
	}
	var local [ZoneActionAckBytes]byte
	copy(local[:], b)
	effect := ZoneActionEffects(binary.LittleEndian.Uint16(b[202:]))
	expected := ZoneActionEffects(0)
	if ZoneActionStatus(binary.LittleEndian.Uint16(b[200:])) == ZoneActionApplied {
		expected = SceneActionPostureCommitted
	}
	if effect != expected {
		return a, zoneActionBad("scene posture ACK effect")
	}
	binary.LittleEndian.PutUint16(local[10:], uint16(SceneActionClearTarget))
	if effect == SceneActionPostureCommitted {
		binary.LittleEndian.PutUint16(local[202:], uint16(SceneActionTargetCleared))
	}
	a, err = decodeSceneTargetAck(local[:])
	if err != nil {
		return
	}
	a.Kind, a.Effects = SceneActionDefaultPosture, effect
	_, err = encodeScenePostureAck(a)
	return
}
