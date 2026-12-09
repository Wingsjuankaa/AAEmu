package wire

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
)

// Optional read on the existing private SceneV6 connection. These IDs are NOT
// native WZ/ZW opcodes. A response grants no collision, AI or action authority.
const (
	AimPairRequestOpcodeLab  uint16 = 0x7f0c
	AimPairResponseOpcodeLab uint16 = 0x7f0d
	AimPairRequestBytesLab          = 224
	AimPairResponseBytesLab         = 336
)

type AimPairRequestLab struct {
	Ticket                         ZoneActionTicket
	Sequence                       uint64
	Caster, Target                 WorldThreatLife
	CasterRevision, TargetRevision uint64
	PairBaselineDigest             [32]byte
}

// Definition and projected WORLD words from World's canonical actor/model;
// domain1 explicitly means no character-instance and yaw-only. Other domains
// require another proven projection, never a zero-pose fallback.
type AimSphereLab struct {
	ModelID, ActorModelID                      uint32
	DefinitionHeightWord, DefinitionRadiusWord uint32
	XWord, YWord, ZWord, RadiusWord            uint32
	PoseDomain, ModelPosture                   uint8
	AnimActionID                               uint32
}

type AimPairResponseLab struct {
	Request                    AimPairRequestLab
	RequestSHA256              [32]byte
	Available                  bool
	CasterSphere, TargetSphere AimSphereLab
}

func aimPairBad(reason string) error { return fmt.Errorf("%w: Scene Aim read: %s", ErrBody, reason) }

func (q AimPairRequestLab) Validate() error {
	if q.Ticket.Validate() != nil || !goActorCounter(q.Sequence) || q.Caster.Validate() != nil || q.Target.Validate() != nil ||
		q.Caster.Kind != GoActorNPC || q.Target.Kind != GoActorCharacter || q.Caster.ID == q.Target.ID ||
		q.Caster.SnapshotSHA256 == ([32]byte{}) || q.Target.SnapshotSHA256 == ([32]byte{}) ||
		!goActorCounter(q.CasterRevision) || !goActorCounter(q.TargetRevision) || q.PairBaselineDigest == ([32]byte{}) {
		return aimPairBad("ticket, exact pair or revision")
	}
	return nil
}

func (s AimSphereLab) Validate(kind GoActorKind) error {
	if s.ModelID == 0 || s.ActorModelID == 0 || s.PoseDomain != 1 || (kind == GoActorCharacter && s.AnimActionID != 0) ||
		(s.ModelPosture != 0 && !(kind == GoActorNPC && s.ModelPosture == 4 && s.AnimActionID != 0)) {
		return aimPairBad("model or unsupported pose domain")
	}
	for _, word := range [...]uint32{s.DefinitionHeightWord, s.DefinitionRadiusWord, s.XWord, s.YWord, s.ZWord, s.RadiusWord} {
		if !goActorFinite(word) {
			return aimPairBad("nonfinite sphere")
		}
	}
	if math.Float32frombits(s.DefinitionHeightWord) < 0 || math.Float32frombits(s.DefinitionRadiusWord) <= 0 || math.Float32frombits(s.RadiusWord) <= 0 {
		return aimPairBad("sphere dimensions")
	}
	return nil
}

func (r AimPairResponseLab) Validate() error {
	if err := r.Request.Validate(); err != nil {
		return err
	}
	request, err := EncodeAimPairRequestLab(r.Request)
	if err != nil || r.RequestSHA256 != sha256.Sum256(request[:]) {
		return aimPairBad("request SHA mismatch")
	}
	if !r.Available {
		if r.CasterSphere != (AimSphereLab{}) || r.TargetSphere != (AimSphereLab{}) {
			return aimPairBad("unavailable sphere union")
		}
		return nil
	}
	if err := r.CasterSphere.Validate(GoActorNPC); err != nil {
		return err
	}
	return r.TargetSphere.Validate(GoActorCharacter)
}

func aimPairPutCommon(b []byte, magic string, status uint16, q AimPairRequestLab) {
	// Same full provisioning ticket layout as actions, with a separate read
	// envelope/sequence. This does not manufacture or dispatch an action.
	copy(b, magic)
	binary.LittleEndian.PutUint16(b[8:], 1)
	binary.LittleEndian.PutUint16(b[10:], status)
	binary.LittleEndian.PutUint32(b[12:], uint32(len(b)))
	t := q.Ticket
	for i, v := range [8]uint32{uint32(t.ZoneID), t.NormalInstanceID, t.ActorInstanceID, t.RuntimeWorldID, t.TransformInstanceID, t.SpatialZoneID, t.WorldSpawnRouteInstanceID, t.NormalSessionID} {
		binary.LittleEndian.PutUint32(b[16+4*i:], v)
	}
	binary.LittleEndian.PutUint64(b[48:], t.Generation)
	binary.LittleEndian.PutUint64(b[56:], t.ControlSerial)
	binary.LittleEndian.PutUint64(b[64:], t.ActorEpoch)
	binary.LittleEndian.PutUint64(b[72:], q.Sequence)
	worldThreatPutLife(b[80:128], q.Caster)
	worldThreatPutLife(b[128:176], q.Target)
	binary.LittleEndian.PutUint64(b[176:], q.CasterRevision)
	binary.LittleEndian.PutUint64(b[184:], q.TargetRevision)
	copy(b[192:224], q.PairBaselineDigest[:])
}

func aimPairGetCommon(b []byte, magic string, size int) (q AimPairRequestLab, status uint16, err error) {
	if len(b) != size || string(b[:8]) != magic || binary.LittleEndian.Uint16(b[8:]) != 1 || int(binary.LittleEndian.Uint32(b[12:])) != size {
		return q, 0, aimPairBad("envelope/EOF")
	}
	q.Ticket = ZoneActionTicket{ZoneID: int32(binary.LittleEndian.Uint32(b[16:])), NormalInstanceID: binary.LittleEndian.Uint32(b[20:]), ActorInstanceID: binary.LittleEndian.Uint32(b[24:]), RuntimeWorldID: binary.LittleEndian.Uint32(b[28:]), TransformInstanceID: binary.LittleEndian.Uint32(b[32:]), SpatialZoneID: binary.LittleEndian.Uint32(b[36:]), WorldSpawnRouteInstanceID: binary.LittleEndian.Uint32(b[40:]), NormalSessionID: binary.LittleEndian.Uint32(b[44:]), Generation: binary.LittleEndian.Uint64(b[48:]), ControlSerial: binary.LittleEndian.Uint64(b[56:]), ActorEpoch: binary.LittleEndian.Uint64(b[64:])}
	q.Sequence = binary.LittleEndian.Uint64(b[72:])
	q.Caster, err = worldThreatGetLife(b[80:128])
	if err != nil {
		return AimPairRequestLab{}, 0, err
	}
	q.Target, err = worldThreatGetLife(b[128:176])
	if err != nil {
		return AimPairRequestLab{}, 0, err
	}
	q.CasterRevision = binary.LittleEndian.Uint64(b[176:])
	q.TargetRevision = binary.LittleEndian.Uint64(b[184:])
	copy(q.PairBaselineDigest[:], b[192:224])
	return q, binary.LittleEndian.Uint16(b[10:]), q.Validate()
}

func EncodeAimPairRequestLab(q AimPairRequestLab) (b [AimPairRequestBytesLab]byte, err error) {
	if err = q.Validate(); err != nil {
		return
	}
	aimPairPutCommon(b[:], "AA10AMQ1", 0, q)
	return
}
func DecodeAimPairRequestLab(b []byte) (AimPairRequestLab, error) {
	q, status, err := aimPairGetCommon(b, "AA10AMQ1", AimPairRequestBytesLab)
	if err != nil {
		return AimPairRequestLab{}, err
	}
	if status != 0 {
		return AimPairRequestLab{}, aimPairBad("request reserved")
	}
	return q, nil
}
func aimPutSphere(b []byte, s AimSphereLab) {
	for i, v := range [8]uint32{s.ModelID, s.ActorModelID, s.DefinitionHeightWord, s.DefinitionRadiusWord, s.XWord, s.YWord, s.ZWord, s.RadiusWord} {
		binary.LittleEndian.PutUint32(b[i*4:], v)
	}
	b[32] = s.PoseDomain
	b[33] = s.ModelPosture
	binary.LittleEndian.PutUint32(b[36:], s.AnimActionID)
}
func aimGetSphere(b []byte) (AimSphereLab, error) {
	if b[34] != 0 || b[35] != 0 {
		return AimSphereLab{}, aimPairBad("sphere reserved")
	}
	return AimSphereLab{ModelID: binary.LittleEndian.Uint32(b), ActorModelID: binary.LittleEndian.Uint32(b[4:]), DefinitionHeightWord: binary.LittleEndian.Uint32(b[8:]), DefinitionRadiusWord: binary.LittleEndian.Uint32(b[12:]), XWord: binary.LittleEndian.Uint32(b[16:]), YWord: binary.LittleEndian.Uint32(b[20:]), ZWord: binary.LittleEndian.Uint32(b[24:]), RadiusWord: binary.LittleEndian.Uint32(b[28:]), PoseDomain: b[32], ModelPosture: b[33], AnimActionID: binary.LittleEndian.Uint32(b[36:])}, nil
}
func EncodeAimPairResponseLab(r AimPairResponseLab) (b [AimPairResponseBytesLab]byte, err error) {
	if err = r.Validate(); err != nil {
		return
	}
	status := uint16(2)
	if r.Available {
		status = 1
	}
	aimPairPutCommon(b[:], "AA10AMP1", status, r.Request)
	copy(b[224:256], r.RequestSHA256[:])
	aimPutSphere(b[256:296], r.CasterSphere)
	aimPutSphere(b[296:336], r.TargetSphere)
	return
}
func DecodeAimPairResponseLab(b []byte) (AimPairResponseLab, error) {
	q, status, err := aimPairGetCommon(b, "AA10AMP1", AimPairResponseBytesLab)
	if err != nil {
		return AimPairResponseLab{}, err
	}
	if status != 1 && status != 2 {
		return AimPairResponseLab{}, aimPairBad("response status")
	}
	r := AimPairResponseLab{Request: q, Available: status == 1}
	copy(r.RequestSHA256[:], b[224:256])
	r.CasterSphere, err = aimGetSphere(b[256:296])
	if err != nil {
		return AimPairResponseLab{}, err
	}
	r.TargetSphere, err = aimGetSphere(b[296:336])
	if err != nil {
		return AimPairResponseLab{}, err
	}
	if err = r.Validate(); err != nil {
		return AimPairResponseLab{}, err
	}
	return r, nil
}
