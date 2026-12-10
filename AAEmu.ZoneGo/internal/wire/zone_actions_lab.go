// Private H5 actions; these IDs and bodies are not native WZ/ZW protocol.
package wire

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
)

const (
	ZoneActionRequestOpcode uint16 = 0x7f09
	ZoneActionAckOpcode     uint16 = 0x7f0a
	ZoneActionRequestBytes         = 216
	ZoneActionAckBytes             = 224
	ZoneActionBaselineBytes        = 128
)

type ZoneActionKind uint16

const (
	ZoneActionMove   ZoneActionKind = 1
	ZoneActionRemove ZoneActionKind = 2
)

type ZoneActionStatus uint16

const (
	ZoneActionApplied              ZoneActionStatus = 1
	ZoneActionNoChange             ZoneActionStatus = 2
	ZoneActionRejectedBeforeCommit ZoneActionStatus = 3
)

type ZoneActionEffects uint16

const (
	ZoneActionWorldPoseCommitted ZoneActionEffects = 1
	ZoneActionRetireCompleted    ZoneActionEffects = 2
)

// Values provisioned by the paired backend registry, not inferred credentials.
type ZoneActionTicket struct {
	ZoneID                                                                                                                            int32
	NormalInstanceID, ActorInstanceID, RuntimeWorldID, TransformInstanceID, SpatialZoneID, WorldSpawnRouteInstanceID, NormalSessionID uint32
	Generation, ControlSerial, ActorEpoch                                                                                             uint64
}
type ZoneActionRequest struct {
	Ticket                  ZoneActionTicket
	Sequence                uint64
	Kind                    ZoneActionKind
	Life                    WorldThreatLife
	BaselineRevision        uint64
	BaselineDigest          [32]byte
	Move                    UnitMove
	RemoveDelayMilliseconds int32
	Target                  SceneActionTarget // SceneV6 only; H5 requires zero.
	DefaultPostureEnabled   bool              // SceneV6 posture arm only.
}
type ZoneActionAck struct {
	Ticket           ZoneActionTicket
	Sequence         uint64
	Kind             ZoneActionKind
	Life             WorldThreatLife
	RequestSHA256    [32]byte
	BaselineRevision uint64
	BaselineDigest   [32]byte
	Status           ZoneActionStatus
	Effects          ZoneActionEffects
	WorldPosition    [3]float32
	Rotation         [3]int8
}

func zoneActionBad(s string) error { return fmt.Errorf("%w: H5 action: %s", ErrBody, s) }
func (t ZoneActionTicket) Validate() error {
	if t.ZoneID <= 0 || t.SpatialZoneID != uint32(t.ZoneID) || t.ActorInstanceID == math.MaxUint32 || t.RuntimeWorldID != t.ActorInstanceID || t.TransformInstanceID != t.RuntimeWorldID || t.WorldSpawnRouteInstanceID != t.RuntimeWorldID || (t.NormalInstanceID != 0 && t.NormalInstanceID != t.RuntimeWorldID) || !goActorCounter(t.Generation) || !goActorCounter(t.ControlSerial) || !goActorCounter(t.ActorEpoch) {
		return zoneActionBad("ticket/mapping")
	}
	return nil
}
func zoneActionCommon(t ZoneActionTicket, seq uint64, kind ZoneActionKind, life WorldThreatLife) error {
	if err := t.Validate(); err != nil {
		return err
	}
	if !goActorCounter(seq) || (kind != ZoneActionMove && kind != ZoneActionRemove) || life.Validate() != nil || life.Kind != GoActorNPC {
		return zoneActionBad("sequence/kind/NPC life")
	}
	return nil
}
func zoneActionPutHeader(b []byte, magic string, t ZoneActionTicket, seq uint64, kind ZoneActionKind, life WorldThreatLife) {
	copy(b, magic)
	binary.LittleEndian.PutUint16(b[8:], 1)
	binary.LittleEndian.PutUint16(b[10:], uint16(kind))
	binary.LittleEndian.PutUint32(b[12:], uint32(len(b)))
	for i, v := range [8]uint32{uint32(t.ZoneID), t.NormalInstanceID, t.ActorInstanceID, t.RuntimeWorldID, t.TransformInstanceID, t.SpatialZoneID, t.WorldSpawnRouteInstanceID, t.NormalSessionID} {
		binary.LittleEndian.PutUint32(b[16+4*i:], v)
	}
	binary.LittleEndian.PutUint64(b[48:], t.Generation)
	binary.LittleEndian.PutUint64(b[56:], t.ControlSerial)
	binary.LittleEndian.PutUint64(b[64:], t.ActorEpoch)
	binary.LittleEndian.PutUint64(b[72:], seq)
	worldThreatPutLife(b[80:128], life)
}
func zoneActionGetHeader(b []byte, magic string) (ZoneActionTicket, uint64, ZoneActionKind, WorldThreatLife, error) {
	var t ZoneActionTicket
	var l WorldThreatLife
	if string(b[:8]) != magic || binary.LittleEndian.Uint16(b[8:]) != 1 || int(binary.LittleEndian.Uint32(b[12:])) != len(b) {
		return t, 0, 0, l, zoneActionBad("envelope")
	}
	t = ZoneActionTicket{ZoneID: int32(binary.LittleEndian.Uint32(b[16:])), NormalInstanceID: binary.LittleEndian.Uint32(b[20:]), ActorInstanceID: binary.LittleEndian.Uint32(b[24:]), RuntimeWorldID: binary.LittleEndian.Uint32(b[28:]), TransformInstanceID: binary.LittleEndian.Uint32(b[32:]), SpatialZoneID: binary.LittleEndian.Uint32(b[36:]), WorldSpawnRouteInstanceID: binary.LittleEndian.Uint32(b[40:]), NormalSessionID: binary.LittleEndian.Uint32(b[44:]), Generation: binary.LittleEndian.Uint64(b[48:]), ControlSerial: binary.LittleEndian.Uint64(b[56:]), ActorEpoch: binary.LittleEndian.Uint64(b[64:])}
	seq := binary.LittleEndian.Uint64(b[72:])
	kind := ZoneActionKind(binary.LittleEndian.Uint16(b[10:]))
	var err error
	l, err = worldThreatGetLife(b[80:128])
	if err == nil {
		err = zoneActionCommon(t, seq, kind, l)
	}
	return t, seq, kind, l, err
}
func zoneActionMoveValidate(m UnitMove, id uint32) error {
	if m.ID != id || (m.Flags != 2 && m.Flags != 4) || m.ActorFlags != 4 || m.SkillController != 0 || m.Phase != 0 || m.FallVelocity != 0 || m.GroundFlags != 0 || m.GroundPart != 0 || m.GroundPartID != 0 || m.X2 != 0 || m.Y2 != 0 || m.Z2 != 0 || m.Rotation2 != [3]int8{} || m.GroundID != 0 || m.ClimbData != 0 || m.MaxPushedUnit != 0 {
		return zoneActionBad("simple Move body")
	}
	_, err := EncodePosition(m.X, m.Y, m.Z)
	return err
}
func (r ZoneActionRequest) Validate() error {
	if r.Target != (SceneActionTarget{}) || r.DefaultPostureEnabled {
		return zoneActionBad("H5 has no target arm")
	}
	if e := zoneActionCommon(r.Ticket, r.Sequence, r.Kind, r.Life); e != nil {
		return e
	}
	if r.Kind == ZoneActionMove {
		if r.BaselineRevision > GoActorMaxCounter || r.RemoveDelayMilliseconds != 0 {
			return zoneActionBad("Move baseline/union")
		}
		return zoneActionMoveValidate(r.Move, r.Life.ID)
	}
	if r.BaselineRevision != 0 || r.BaselineDigest != [32]byte{} || r.Move != (UnitMove{}) {
		return zoneActionBad("Remove baseline/union")
	}
	return nil
}

// One bounded original simple UnitMove record, no variable slice or batch allocation.
func EncodeZoneActionMoveBody(m UnitMove) (b [40]byte, err error) {
	if m.ID == 0 || m.ID > 0xffffff {
		return b, zoneActionBad("Move ID")
	}
	if err = zoneActionMoveValidate(m, m.ID); err != nil {
		return
	}
	binary.LittleEndian.PutUint32(b[:], 1)
	b[4] = byte(m.ID)
	b[5] = byte(m.ID >> 8)
	b[6] = byte(m.ID >> 16)
	b[7] = 1
	binary.LittleEndian.PutUint32(b[8:], m.Time)
	b[12] = m.Flags
	pos, _ := EncodePosition(m.X, m.Y, m.Z)
	copy(b[13:24], pos[:])
	for i, v := range m.Velocity {
		binary.LittleEndian.PutUint16(b[24+2*i:], uint16(v))
	}
	for i, v := range m.Rotation {
		b[30+i] = byte(v)
	}
	for i, v := range m.Delta {
		b[33+i] = byte(v)
	}
	b[36] = byte(m.Stance)
	b[37] = m.Alertness
	binary.LittleEndian.PutUint16(b[38:], m.ActorFlags)
	return
}
func DecodeZoneActionMoveBody(b []byte) (UnitMove, error) {
	var m UnitMove
	if len(b) != 40 || binary.LittleEndian.Uint32(b) != 1 || b[7] != 1 {
		return m, zoneActionBad("one exact simple Move")
	}
	m.ID = uint32(b[4]) | uint32(b[5])<<8 | uint32(b[6])<<16
	m.Time = binary.LittleEndian.Uint32(b[8:])
	m.Flags = b[12]
	d := NewDecoder(b[13:24])
	p := d.Position()
	m.X, m.Y, m.Z = p.X, p.Y, p.Z
	for i := range m.Velocity {
		m.Velocity[i] = int16(binary.LittleEndian.Uint16(b[24+2*i:]))
	}
	for i := range m.Rotation {
		m.Rotation[i] = int8(b[30+i])
	}
	for i := range m.Delta {
		m.Delta[i] = int8(b[33+i])
	}
	m.Stance = int8(b[36])
	m.Alertness = b[37]
	m.ActorFlags = binary.LittleEndian.Uint16(b[38:])
	if m.ID == 0 {
		return UnitMove{}, zoneActionBad("Move ID")
	}
	if e := zoneActionMoveValidate(m, m.ID); e != nil {
		return UnitMove{}, e
	}
	return m, nil
}
func EncodeZoneActionRequest(r ZoneActionRequest) (b [ZoneActionRequestBytes]byte, err error) {
	if err = r.Validate(); err != nil {
		return
	}
	zoneActionPutHeader(b[:], "AA10ZAR1", r.Ticket, r.Sequence, r.Kind, r.Life)
	binary.LittleEndian.PutUint64(b[128:], r.BaselineRevision)
	copy(b[136:168], r.BaselineDigest[:])
	if r.Kind == ZoneActionMove {
		binary.LittleEndian.PutUint32(b[168:], 40)
		m, _ := EncodeZoneActionMoveBody(r.Move)
		copy(b[176:], m[:])
	} else {
		binary.LittleEndian.PutUint32(b[168:], 4)
		binary.LittleEndian.PutUint32(b[176:], uint32(r.RemoveDelayMilliseconds))
	}
	return
}
func DecodeZoneActionRequest(b []byte) (r ZoneActionRequest, err error) {
	if len(b) != ZoneActionRequestBytes {
		return r, zoneActionBad("request size")
	}
	r.Ticket, r.Sequence, r.Kind, r.Life, err = zoneActionGetHeader(b, "AA10ZAR1")
	if err != nil {
		return ZoneActionRequest{}, err
	}
	if binary.LittleEndian.Uint32(b[172:]) != 0 {
		return ZoneActionRequest{}, zoneActionBad("request reserved")
	}
	r.BaselineRevision = binary.LittleEndian.Uint64(b[128:])
	copy(r.BaselineDigest[:], b[136:168])
	n := binary.LittleEndian.Uint32(b[168:])
	if r.Kind == ZoneActionMove {
		if n != 40 {
			return ZoneActionRequest{}, zoneActionBad("Move payload size")
		}
		r.Move, err = DecodeZoneActionMoveBody(b[176:216])
		if err != nil {
			return ZoneActionRequest{}, err
		}
	} else {
		if n != 4 {
			return ZoneActionRequest{}, zoneActionBad("Remove payload size")
		}
		for _, v := range b[180:216] {
			if v != 0 {
				return ZoneActionRequest{}, zoneActionBad("Remove padding")
			}
		}
		r.RemoveDelayMilliseconds = int32(binary.LittleEndian.Uint32(b[176:]))
	}
	err = r.Validate()
	if err != nil {
		return ZoneActionRequest{}, err
	}
	return
}
func (a ZoneActionAck) Validate() error {
	if e := zoneActionCommon(a.Ticket, a.Sequence, a.Kind, a.Life); e != nil {
		return e
	}
	if a.Status < ZoneActionApplied || a.Status > ZoneActionRejectedBeforeCommit {
		return zoneActionBad("ACK status")
	}
	expected := ZoneActionEffects(0)
	if a.Status == ZoneActionApplied {
		if a.Kind == ZoneActionMove {
			expected = ZoneActionWorldPoseCommitted
		} else {
			expected = ZoneActionRetireCompleted
		}
	}
	if a.Effects != expected {
		return zoneActionBad("ACK effects")
	}
	if a.Kind == ZoneActionMove {
		if a.BaselineRevision > GoActorMaxCounter {
			return zoneActionBad("ACK Move baseline")
		}
		for _, v := range a.WorldPosition {
			if !goActorFinite(math.Float32bits(v)) {
				return zoneActionBad("ACK nonfinite pose")
			}
		}
	} else {
		if a.BaselineRevision != 0 || a.BaselineDigest != [32]byte{} || a.Rotation != [3]int8{} {
			return zoneActionBad("Remove ACK union")
		}
		for _, v := range a.WorldPosition {
			if math.Float32bits(v) != 0 {
				return zoneActionBad("Remove ACK pose must be positive zero")
			}
		}
	}
	return nil
}
func EncodeZoneActionAck(a ZoneActionAck) (b [ZoneActionAckBytes]byte, err error) {
	if err = a.Validate(); err != nil {
		return
	}
	zoneActionPutHeader(b[:], "AA10ZAA1", a.Ticket, a.Sequence, a.Kind, a.Life)
	copy(b[128:160], a.RequestSHA256[:])
	binary.LittleEndian.PutUint64(b[160:], a.BaselineRevision)
	copy(b[168:200], a.BaselineDigest[:])
	binary.LittleEndian.PutUint16(b[200:], uint16(a.Status))
	binary.LittleEndian.PutUint16(b[202:], uint16(a.Effects))
	for i, v := range a.WorldPosition {
		binary.LittleEndian.PutUint32(b[204+4*i:], math.Float32bits(v))
	}
	for i, v := range a.Rotation {
		b[216+i] = byte(v)
	}
	return
}
func DecodeZoneActionAck(b []byte) (a ZoneActionAck, err error) {
	if len(b) != ZoneActionAckBytes {
		return a, zoneActionBad("ACK size")
	}
	a.Ticket, a.Sequence, a.Kind, a.Life, err = zoneActionGetHeader(b, "AA10ZAA1")
	if err != nil {
		return ZoneActionAck{}, err
	}
	if b[219] != 0 || binary.LittleEndian.Uint32(b[220:]) != 0 {
		return ZoneActionAck{}, zoneActionBad("ACK reserved")
	}
	copy(a.RequestSHA256[:], b[128:160])
	a.BaselineRevision = binary.LittleEndian.Uint64(b[160:])
	copy(a.BaselineDigest[:], b[168:200])
	a.Status = ZoneActionStatus(binary.LittleEndian.Uint16(b[200:]))
	a.Effects = ZoneActionEffects(binary.LittleEndian.Uint16(b[202:]))
	for i := range a.WorldPosition {
		a.WorldPosition[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[204+4*i:]))
	}
	for i := range a.Rotation {
		a.Rotation[i] = int8(b[216+i])
	}
	err = a.Validate()
	if err != nil {
		return ZoneActionAck{}, err
	}
	return
}

// Canonical baseline is separate from the H4 envelope digest. No per-actor hash is stored.
func EncodeZoneActionBaseline(epoch uint64, zone int32, instance uint32, life WorldThreatLife, revision uint64, state ActorObservationState) (b [ZoneActionBaselineBytes]byte, err error) {
	if !goActorCounter(epoch) || zone <= 0 || !goActorCounter(revision) || instance == math.MaxUint32 || state.RuntimeWorldID != instance || life.Validate() != nil || life.Kind != GoActorNPC || state.Validate() != nil {
		return b, zoneActionBad("baseline")
	}
	copy(b[:], "AA10ZAB1")
	binary.LittleEndian.PutUint64(b[8:], epoch)
	binary.LittleEndian.PutUint32(b[16:], uint32(zone))
	binary.LittleEndian.PutUint32(b[20:], instance)
	worldThreatPutLife(b[24:72], life)
	binary.LittleEndian.PutUint64(b[72:], revision)
	binary.LittleEndian.PutUint32(b[80:], state.RuntimeWorldID)
	binary.LittleEndian.PutUint32(b[84:], state.CoordinateFrame)
	binary.LittleEndian.PutUint32(b[88:], uint32(state.Flags))
	binary.LittleEndian.PutUint32(b[92:], uint32(state.HP))
	binary.LittleEndian.PutUint32(b[96:], uint32(state.MP))
	binary.LittleEndian.PutUint32(b[100:], math.Float32bits(state.Scale))
	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint32(b[104+4*i:], math.Float32bits(state.WorldPosition[i]))
		binary.LittleEndian.PutUint32(b[116+4*i:], math.Float32bits(state.WorldRotationRadians[i]))
	}
	return
}
func ZoneActionBaselineDigest(epoch uint64, zone int32, instance uint32, life WorldThreatLife, revision uint64, state ActorObservationState) ([32]byte, error) {
	b, e := EncodeZoneActionBaseline(epoch, zone, instance, life, revision, state)
	if e != nil {
		return [32]byte{}, e
	}
	return sha256.Sum256(b[:]), nil
}
