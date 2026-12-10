package wire

// SceneV6 reuses the fixed H5 ticket/life/baseline/ACK correlation and original
// simple Move40 shape. Distinct envelopes prevent an H5 peer from accepting the
// combat-bit extension. H5 codecs and their independent byte corpus stay exact.
// Target/skill arms have a separate bounded union and pair-life baseline.

func sceneMoveFlags(flags uint8) bool { return flags == 2 || flags == 4 || flags == 10 || flags == 12 }

func EncodeSceneActionRequest(r ZoneActionRequest) ([ZoneActionRequestBytes]byte, error) {
	if r.Kind == SceneActionDefaultPosture {
		return encodeScenePostureRequest(r)
	}
	if sceneTargetKind(r.Kind) {
		return encodeSceneTargetRequest(r)
	}
	flags := r.Move.Flags
	if r.Kind == ZoneActionMove {
		if !sceneMoveFlags(flags) {
			return [ZoneActionRequestBytes]byte{}, zoneActionBad("scene Move flags")
		}
		r.Move.Flags &^= 8
	}
	b, err := EncodeZoneActionRequest(r)
	if err != nil {
		return b, err
	}
	copy(b[:8], "AA10ZSR1")
	if r.Kind == ZoneActionMove {
		b[188] = flags
	} // Move40 byte12 at request176.
	return b, nil
}

func DecodeSceneActionRequest(b []byte) (ZoneActionRequest, error) {
	if len(b) != ZoneActionRequestBytes || (string(b[:8]) != "AA10ZSR1" && string(b[:8]) != "AA10ZSR2" && string(b[:8]) != "AA10ZSR3") {
		return ZoneActionRequest{}, zoneActionBad("scene request envelope")
	}
	if string(b[:8]) == "AA10ZSR3" || ZoneActionKind(uint16(b[10])|uint16(b[11])<<8) == SceneActionDefaultPosture {
		return decodeScenePostureRequest(b)
	}
	if sceneTargetKind(ZoneActionKind(uint16(b[10]) | uint16(b[11])<<8)) {
		return decodeSceneTargetRequest(b)
	}
	if string(b[:8]) != "AA10ZSR1" {
		return ZoneActionRequest{}, zoneActionBad("scene fenced envelope requires target arm")
	}
	var local [ZoneActionRequestBytes]byte
	copy(local[:], b)
	copy(local[:8], "AA10ZAR1")
	flags := local[188]
	// Only the Move arm owns a flags byte; leave Remove padding untouched so
	// its existing zero-reserved validation cannot be bypassed.
	isMove := local[10] == byte(ZoneActionMove) && local[11] == 0
	if isMove {
		if !sceneMoveFlags(flags) {
			return ZoneActionRequest{}, zoneActionBad("scene Move flags")
		}
		local[188] &^= 8
	}
	r, err := DecodeZoneActionRequest(local[:])
	if err == nil && isMove {
		r.Move.Flags = flags
	}
	return r, err
}

func EncodeSceneActionAck(a ZoneActionAck) ([ZoneActionAckBytes]byte, error) {
	if a.Kind == SceneActionDefaultPosture {
		return encodeScenePostureAck(a)
	}
	if sceneTargetKind(a.Kind) {
		return encodeSceneTargetAck(a)
	}
	b, err := EncodeZoneActionAck(a)
	if err == nil {
		copy(b[:8], "AA10ZSA1")
	}
	return b, err
}

func DecodeSceneActionAck(b []byte) (ZoneActionAck, error) {
	if len(b) != ZoneActionAckBytes || string(b[:8]) != "AA10ZSA1" {
		return ZoneActionAck{}, zoneActionBad("scene ACK envelope")
	}
	if ZoneActionKind(uint16(b[10])|uint16(b[11])<<8) == SceneActionDefaultPosture {
		return decodeScenePostureAck(b)
	}
	if sceneTargetKind(ZoneActionKind(uint16(b[10]) | uint16(b[11])<<8)) {
		return decodeSceneTargetAck(b)
	}
	var local [ZoneActionAckBytes]byte
	copy(local[:], b)
	copy(local[:8], "AA10ZAA1")
	return DecodeZoneActionAck(local[:])
}
