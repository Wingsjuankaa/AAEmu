package wire

import (
	"crypto/sha256"
	"encoding/binary"
	"math"
)

const (
	SceneActionSetTarget       ZoneActionKind    = 3
	SceneActionClearTarget     ZoneActionKind    = 4
	SceneActionUseBasicSkill   ZoneActionKind    = 5
	SceneActionTargetCommitted ZoneActionEffects = 4
	SceneActionTargetCleared   ZoneActionEffects = 8
	SceneActionSkillAccepted   ZoneActionEffects = 16 // NEVER evidence of damage.
)

// Epoch/mapping are in the exact ticket. A target token is never resolved by ID
// alone; World must resolve its CURRENT life and include that full life in the
// pair baseline. ClearTarget compares the recorded prior target key even when
// that counterpart has retired; it cannot clear a replacement target.
type SceneActionTarget struct {
	Token               uint64
	ID                  uint32
	Kind                GoActorKind
	ObservationRevision uint64
	SkillID             uint32
	ThreatRevision      uint64 // Optional versioned H3 fence; never an H4 revision.
}

func sceneTargetKind(kind ZoneActionKind) bool {
	return kind >= SceneActionSetTarget && kind <= SceneActionUseBasicSkill
}

// Domain-separated binding of both complete H5 observation/life baselines.
// World recomputes both on its dispatcher before mutating target or casting.
func ScenePairBaselineDigest(npc, target [32]byte) [32]byte {
	var b [72]byte
	copy(b[:8], "AA10ZSB1")
	copy(b[8:40], npc[:])
	copy(b[40:], target[:])
	return sha256.Sum256(b[:])
}

// The identical 128-byte baseline format with explicit Player support ONLY
// for SceneV6's pair arm. The public H5 encoder remains NPC-only.
func SceneActorBaselineDigest(epoch uint64, zone int32, instance uint32, life WorldThreatLife, revision uint64, state ActorObservationState) ([32]byte, error) {
	if life.Validate() != nil {
		return [32]byte{}, zoneActionBad("scene baseline life")
	}
	kind := life.Kind
	life.Kind = GoActorNPC
	b, err := EncodeZoneActionBaseline(epoch, zone, instance, life, revision, state)
	if err != nil {
		return [32]byte{}, err
	}
	b[36] = byte(kind) // Life starts24; Token8 + ID4 precede kind.
	return sha256.Sum256(b[:]), nil
}

func validateSceneTargetRequest(r ZoneActionRequest) error {
	if !sceneTargetKind(r.Kind) {
		return zoneActionBad("scene target kind")
	}
	if err := zoneActionCommon(r.Ticket, r.Sequence, ZoneActionMove, r.Life); err != nil {
		return err
	}
	t := r.Target
	if !goActorCounter(r.BaselineRevision) || r.Move != (UnitMove{}) || r.RemoveDelayMilliseconds != 0 || r.DefaultPostureEnabled ||
		!goActorCounter(t.Token) || t.ID == 0 || t.ID > 0xffffff || t.ID == r.Life.ID || t.Kind != GoActorCharacter {
		return zoneActionBad("scene target life/baseline/union")
	}
	if r.Kind == SceneActionClearTarget {
		if t.ObservationRevision != 0 || t.SkillID != 0 || t.ThreatRevision != 0 {
			return zoneActionBad("clear target has only the prior exact key")
		}
	} else if !goActorCounter(t.ObservationRevision) || (r.Kind == SceneActionSetTarget && t.SkillID != 0) || (r.Kind == SceneActionUseBasicSkill && t.SkillID == 0) {
		return zoneActionBad("target revision/skill arm")
	}
	if t.ThreatRevision != 0 && !goActorCounter(t.ThreatRevision) {
		return zoneActionBad("target threat revision")
	}
	return nil
}

func encodeSceneTargetRequest(r ZoneActionRequest) (b [ZoneActionRequestBytes]byte, err error) {
	if err = validateSceneTargetRequest(r); err != nil {
		return
	}
	magic := "AA10ZSR1"
	if r.Target.ThreatRevision != 0 {
		magic = "AA10ZSR2"
	}
	zoneActionPutHeader(b[:], magic, r.Ticket, r.Sequence, r.Kind, r.Life)
	binary.LittleEndian.PutUint64(b[128:], r.BaselineRevision)
	copy(b[136:168], r.BaselineDigest[:])
	binary.LittleEndian.PutUint32(b[168:], 40)
	binary.LittleEndian.PutUint64(b[176:], r.Target.Token)
	binary.LittleEndian.PutUint32(b[184:], r.Target.ID)
	b[188] = byte(r.Target.Kind)
	binary.LittleEndian.PutUint64(b[192:], r.Target.ObservationRevision)
	binary.LittleEndian.PutUint32(b[200:], r.Target.SkillID)
	binary.LittleEndian.PutUint64(b[208:], r.Target.ThreatRevision)
	return
}

func sceneTargetHeader(b []byte, magic string) (ZoneActionTicket, uint64, ZoneActionKind, WorldThreatLife, error) {
	// Reuse the unchanged common ticket/full-NPC-life validator. Only its kind
	// is validated separately by this explicit profile; do not relax H5's set.
	var local [ZoneActionAckBytes]byte
	copy(local[:], b)
	kind := ZoneActionKind(binary.LittleEndian.Uint16(local[10:]))
	if !sceneTargetKind(kind) {
		return ZoneActionTicket{}, 0, 0, WorldThreatLife{}, zoneActionBad("scene target header kind")
	}
	binary.LittleEndian.PutUint16(local[10:], uint16(ZoneActionMove))
	t, sequence, _, life, err := zoneActionGetHeader(local[:len(b)], magic)
	return t, sequence, kind, life, err
}

func decodeSceneTargetRequest(b []byte) (r ZoneActionRequest, err error) {
	if len(b) != ZoneActionRequestBytes {
		return r, zoneActionBad("scene target request size")
	}
	magic := string(b[:8])
	if magic != "AA10ZSR1" && magic != "AA10ZSR2" {
		return r, zoneActionBad("scene target envelope")
	}
	r.Ticket, r.Sequence, r.Kind, r.Life, err = sceneTargetHeader(b, magic)
	if err != nil {
		return
	}
	if binary.LittleEndian.Uint32(b[168:]) != 40 || binary.LittleEndian.Uint32(b[172:]) != 0 || b[189]|b[190]|b[191] != 0 {
		return r, zoneActionBad("scene target size/reserved")
	}
	end := 216
	if magic == "AA10ZSR2" {
		end = 208
		r.Target.ThreatRevision = binary.LittleEndian.Uint64(b[208:])
		if !goActorCounter(r.Target.ThreatRevision) {
			return r, zoneActionBad("scene target fenced revision required")
		}
	}
	for _, v := range b[204:end] {
		if v != 0 {
			return r, zoneActionBad("scene target padding")
		}
	}
	r.BaselineRevision = binary.LittleEndian.Uint64(b[128:])
	copy(r.BaselineDigest[:], b[136:168])
	r.Target = SceneActionTarget{Token: binary.LittleEndian.Uint64(b[176:]), ID: binary.LittleEndian.Uint32(b[184:]), Kind: GoActorKind(b[188]), ObservationRevision: binary.LittleEndian.Uint64(b[192:]), SkillID: binary.LittleEndian.Uint32(b[200:]), ThreatRevision: r.Target.ThreatRevision}
	err = validateSceneTargetRequest(r)
	return
}

func validateSceneTargetAck(a ZoneActionAck) error {
	if !sceneTargetKind(a.Kind) {
		return zoneActionBad("scene target ACK kind")
	}
	if err := zoneActionCommon(a.Ticket, a.Sequence, ZoneActionMove, a.Life); err != nil {
		return err
	}
	if !goActorCounter(a.BaselineRevision) || a.Status < ZoneActionApplied || a.Status > ZoneActionRejectedBeforeCommit || a.Rotation != [3]int8{} {
		return zoneActionBad("scene target ACK baseline/status/rotation")
	}
	for _, v := range a.WorldPosition {
		if math.Float32bits(v) != 0 {
			return zoneActionBad("scene target ACK has no pose arm")
		}
	}
	expected := ZoneActionEffects(0)
	if a.Status == ZoneActionApplied {
		switch a.Kind {
		case SceneActionSetTarget:
			expected = SceneActionTargetCommitted
		case SceneActionClearTarget:
			expected = SceneActionTargetCleared
		case SceneActionUseBasicSkill:
			expected = SceneActionSkillAccepted
		}
	}
	if a.Effects != expected {
		return zoneActionBad("scene target ACK effects")
	}
	return nil
}

func encodeSceneTargetAck(a ZoneActionAck) (b [ZoneActionAckBytes]byte, err error) {
	if err = validateSceneTargetAck(a); err != nil {
		return
	}
	zoneActionPutHeader(b[:], "AA10ZSA1", a.Ticket, a.Sequence, a.Kind, a.Life)
	copy(b[128:160], a.RequestSHA256[:])
	binary.LittleEndian.PutUint64(b[160:], a.BaselineRevision)
	copy(b[168:200], a.BaselineDigest[:])
	binary.LittleEndian.PutUint16(b[200:], uint16(a.Status))
	binary.LittleEndian.PutUint16(b[202:], uint16(a.Effects))
	return
}

func decodeSceneTargetAck(b []byte) (a ZoneActionAck, err error) {
	if len(b) != ZoneActionAckBytes {
		return a, zoneActionBad("scene target ACK size")
	}
	a.Ticket, a.Sequence, a.Kind, a.Life, err = sceneTargetHeader(b, "AA10ZSA1")
	if err != nil {
		return
	}
	for _, v := range b[204:] {
		if v != 0 {
			return a, zoneActionBad("scene target ACK reserved pose/tail")
		}
	}
	copy(a.RequestSHA256[:], b[128:160])
	a.BaselineRevision = binary.LittleEndian.Uint64(b[160:])
	copy(a.BaselineDigest[:], b[168:200])
	a.Status, a.Effects = ZoneActionStatus(binary.LittleEndian.Uint16(b[200:])), ZoneActionEffects(binary.LittleEndian.Uint16(b[202:]))
	err = validateSceneTargetAck(a)
	return
}
