package wire

import (
	"encoding/binary"
	"fmt"
	"math"
)

const (
	ActorObservationOpcode     uint16 = 0x7f07
	ActorObservationAckOpcode  uint16 = 0x7f08
	ActorObservationBytes             = 152
	ActorObservationAckBytes          = 144
	ActorObservationWorldFrame uint32 = 1
)

type ActorObservationFlags uint32

const (
	ActorObservationDead ActorObservationFlags = 1 << iota
	ActorObservationVisible
	ActorObservationStealth
	ActorObservationNoFight
	ActorObservationReturning
)

// Raw World values. They are observations, not a grant of perceptual eligibility.
// Positions are World coordinates; rotations are radians; HP/MP are unscaled.
type ActorObservationState struct {
	RuntimeWorldID, CoordinateFrame     uint32
	Flags                               ActorObservationFlags
	HP, MP                              int32
	Scale                               float32
	WorldPosition, WorldRotationRadians [3]float32
}
type ActorObservation struct {
	Epoch, Sequence                           uint64
	ZoneID                                    int32
	InstanceID                                uint32
	WorldStateRevision, PreviousStateRevision uint64
	Actor                                     WorldThreatLife
	State                                     ActorObservationState
}
type ActorObservationAck struct {
	Epoch, Sequence                           uint64
	ZoneID                                    int32
	InstanceID                                uint32
	WorldStateRevision, PreviousStateRevision uint64
	Actor                                     WorldThreatLife
	ObservationSHA256                         [32]byte
	RuntimeWorldID, CoordinateFrame           uint32
}

var actorObservationMagic = [8]byte{'A', 'A', '1', '0', 'A', 'O', 'S', '1'}
var actorObservationAckMagic = [8]byte{'A', 'A', '1', '0', 'A', 'O', 'A', '1'}

func actorObservationBad(reason string) error {
	return fmt.Errorf("%w: actor observation: %s", ErrBody, reason)
}
func observationHeader(epoch, seq uint64, zone int32, instance uint32, rev, prev uint64, actor WorldThreatLife, world, frame uint32) error {
	if !goActorCounter(epoch) || !goActorCounter(seq) || zone <= 0 || instance == math.MaxUint32 ||
		!goActorCounter(rev) || prev >= rev || world != instance || frame != ActorObservationWorldFrame {
		return actorObservationBad("scope/frame/revision")
	}
	return actor.Validate()
}
func (s ActorObservationState) Validate() error {
	if s.RuntimeWorldID == math.MaxUint32 || s.CoordinateFrame != ActorObservationWorldFrame ||
		s.Flags & ^ActorObservationFlags(31) != 0 || (s.Flags&ActorObservationDead != 0) != (s.HP <= 0) ||
		!goActorFinite(math.Float32bits(s.Scale)) || s.Scale <= 0 {
		return actorObservationBad("flags/HP/scale")
	}
	for _, values := range [2][3]float32{s.WorldPosition, s.WorldRotationRadians} {
		for _, value := range values {
			if !goActorFinite(math.Float32bits(value)) {
				return actorObservationBad("nonfinite pose")
			}
		}
	}
	return nil
}
func (s ActorObservation) Validate() error {
	if e := observationHeader(s.Epoch, s.Sequence, s.ZoneID, s.InstanceID, s.WorldStateRevision, s.PreviousStateRevision,
		s.Actor, s.State.RuntimeWorldID, s.State.CoordinateFrame); e != nil {
		return e
	}
	return s.State.Validate()
}
func (a ActorObservationAck) Validate() error {
	return observationHeader(a.Epoch, a.Sequence, a.ZoneID, a.InstanceID, a.WorldStateRevision, a.PreviousStateRevision,
		a.Actor, a.RuntimeWorldID, a.CoordinateFrame)
}
func EncodeActorObservation(s ActorObservation) ([ActorObservationBytes]byte, error) {
	var b [ActorObservationBytes]byte
	if e := s.Validate(); e != nil {
		return b, e
	}
	worldThreatPutHeader(b[:], actorObservationMagic, s.Epoch, s.Sequence, s.ZoneID, s.InstanceID, s.WorldStateRevision, s.PreviousStateRevision)
	worldThreatPutLife(b[56:104], s.Actor)
	binary.LittleEndian.PutUint32(b[104:], s.State.RuntimeWorldID)
	binary.LittleEndian.PutUint32(b[108:], s.State.CoordinateFrame)
	binary.LittleEndian.PutUint32(b[112:], uint32(s.State.Flags))
	binary.LittleEndian.PutUint32(b[116:], uint32(s.State.HP))
	binary.LittleEndian.PutUint32(b[120:], uint32(s.State.MP))
	binary.LittleEndian.PutUint32(b[124:], math.Float32bits(s.State.Scale))
	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint32(b[128+4*i:], math.Float32bits(s.State.WorldPosition[i]))
		binary.LittleEndian.PutUint32(b[140+4*i:], math.Float32bits(s.State.WorldRotationRadians[i]))
	}
	return b, nil
}
func DecodeActorObservation(b []byte) (ActorObservation, error) {
	var s ActorObservation
	if len(b) != ActorObservationBytes {
		return s, actorObservationBad("exact observation size")
	}
	if e := worldThreatReadHeader(b, actorObservationMagic); e != nil {
		return s, e
	}
	actor, e := worldThreatGetLife(b[56:104])
	if e != nil {
		return s, e
	}
	s = ActorObservation{Epoch: binary.LittleEndian.Uint64(b[16:]), Sequence: binary.LittleEndian.Uint64(b[24:]),
		ZoneID: int32(binary.LittleEndian.Uint32(b[32:])), InstanceID: binary.LittleEndian.Uint32(b[36:]),
		WorldStateRevision: binary.LittleEndian.Uint64(b[40:]), PreviousStateRevision: binary.LittleEndian.Uint64(b[48:]), Actor: actor,
		State: ActorObservationState{RuntimeWorldID: binary.LittleEndian.Uint32(b[104:]), CoordinateFrame: binary.LittleEndian.Uint32(b[108:]),
			Flags: ActorObservationFlags(binary.LittleEndian.Uint32(b[112:])), HP: int32(binary.LittleEndian.Uint32(b[116:])),
			MP: int32(binary.LittleEndian.Uint32(b[120:])), Scale: math.Float32frombits(binary.LittleEndian.Uint32(b[124:]))}}
	for i := 0; i < 3; i++ {
		s.State.WorldPosition[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[128+4*i:]))
		s.State.WorldRotationRadians[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[140+4*i:]))
	}
	if e := s.Validate(); e != nil {
		return ActorObservation{}, e
	}
	return s, nil
}
func EncodeActorObservationAck(a ActorObservationAck) ([ActorObservationAckBytes]byte, error) {
	var b [ActorObservationAckBytes]byte
	if e := a.Validate(); e != nil {
		return b, e
	}
	worldThreatPutHeader(b[:], actorObservationAckMagic, a.Epoch, a.Sequence, a.ZoneID, a.InstanceID, a.WorldStateRevision, a.PreviousStateRevision)
	worldThreatPutLife(b[56:104], a.Actor)
	copy(b[104:136], a.ObservationSHA256[:])
	binary.LittleEndian.PutUint32(b[136:], a.RuntimeWorldID)
	binary.LittleEndian.PutUint32(b[140:], a.CoordinateFrame)
	return b, nil
}
func DecodeActorObservationAck(b []byte) (ActorObservationAck, error) {
	var a ActorObservationAck
	if len(b) != ActorObservationAckBytes {
		return a, actorObservationBad("exact ACK size")
	}
	if e := worldThreatReadHeader(b, actorObservationAckMagic); e != nil {
		return a, e
	}
	actor, e := worldThreatGetLife(b[56:104])
	if e != nil {
		return a, e
	}
	a = ActorObservationAck{Epoch: binary.LittleEndian.Uint64(b[16:]), Sequence: binary.LittleEndian.Uint64(b[24:]),
		ZoneID: int32(binary.LittleEndian.Uint32(b[32:])), InstanceID: binary.LittleEndian.Uint32(b[36:]),
		WorldStateRevision: binary.LittleEndian.Uint64(b[40:]), PreviousStateRevision: binary.LittleEndian.Uint64(b[48:]), Actor: actor,
		RuntimeWorldID: binary.LittleEndian.Uint32(b[136:]), CoordinateFrame: binary.LittleEndian.Uint32(b[140:])}
	copy(a.ObservationSHA256[:], b[104:136])
	if e := a.Validate(); e != nil {
		return ActorObservationAck{}, e
	}
	return a, nil
}
