package wire

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Private SceneV6 extension of the SAME owner connection. These facts are
// decision inputs sampled by World, never a remote grant to move or attack.
// Commit must resample CC/controller/stance/speed, which can change without H4.
const (
	NPCMobilityOpcode uint16 = 0x7f0b
	NPCMobilityBytes         = 144
)

type NPCMobilityFlags uint16

const (
	NPCMobilityInBattle        NPCMobilityFlags = 1
	NPCMobilityMovementAllowed NPCMobilityFlags = 2
	NPCMobilityCanTurn         NPCMobilityFlags = 4
	NPCMobilityTurnFactsKnown  NPCMobilityFlags = 8
)

type NPCMobility struct {
	Epoch                                             uint64
	Life                                              WorldThreatLife
	ObservationRevision                               uint64
	ObservationDigest                                 [32]byte
	ModelID                                           uint32
	Stance                                            int8
	Alertness                                         uint8
	Flags                                             NPCMobilityFlags
	BaseSpeedBits, MultiplierBits, EffectiveSpeedBits uint32
	AggroRangeGetterBits                              uint32
	AggroRangeGetterInt                               int32
}

func mobilityBad(reason string) error {
	return fmt.Errorf("%w: scene NPC mobility: %s", ErrBody, reason)
}

func (m NPCMobility) Validate() error {
	if !goActorCounter(m.Epoch) || m.Life.Validate() != nil || m.Life.Kind != GoActorNPC ||
		!goActorCounter(m.ObservationRevision) || m.ModelID == 0 || m.Stance < 0 ||
		m.Flags & ^(NPCMobilityInBattle|NPCMobilityMovementAllowed|NPCMobilityCanTurn|NPCMobilityTurnFactsKnown) != 0 ||
		(m.Flags&NPCMobilityCanTurn != 0 && m.Flags&NPCMobilityTurnFactsKnown == 0) {
		return mobilityBad("identity/revision/model/stance/flags")
	}
	base, mul, effective := math.Float32frombits(m.BaseSpeedBits), math.Float32frombits(m.MultiplierBits), math.Float32frombits(m.EffectiveSpeedBits)
	if !goActorFinite(m.BaseSpeedBits) || !goActorFinite(m.MultiplierBits) || !goActorFinite(m.EffectiveSpeedBits) ||
		base < 0 || mul <= 0 || effective < 0 || math.Float32bits(float32(base*mul)) != m.EffectiveSpeedBits ||
		(m.Flags&NPCMobilityMovementAllowed != 0 && effective <= 0) {
		return mobilityBad("original finite speed product")
	}
	// Native getter key61 has a signed32 ABI. The World adapter preserves its
	// qualified float projection too. World must first require its original
	// double getter to roundtrip exactly through float; the wire cannot attest
	// that absent double value. No general native/World producer parity follows.
	rangeValue := float64(math.Float32frombits(m.AggroRangeGetterBits))
	if !goActorFinite(m.AggroRangeGetterBits) || rangeValue < -2147483648 || rangeValue >= 2147483648 ||
		rangeValue != math.Trunc(rangeValue) || int32(rangeValue) != m.AggroRangeGetterInt {
		return mobilityBad("integral signed32 range getter")
	}
	return nil
}

func EncodeNPCMobility(m NPCMobility) (b [NPCMobilityBytes]byte, err error) {
	if err = m.Validate(); err != nil {
		return
	}
	copy(b[:8], "AA10ZMF1")
	binary.LittleEndian.PutUint16(b[8:], 1)
	binary.LittleEndian.PutUint32(b[12:], NPCMobilityBytes)
	binary.LittleEndian.PutUint64(b[16:], m.Epoch)
	worldThreatPutLife(b[24:72], m.Life)
	binary.LittleEndian.PutUint64(b[72:], m.ObservationRevision)
	copy(b[80:112], m.ObservationDigest[:])
	binary.LittleEndian.PutUint32(b[112:], m.ModelID)
	b[116], b[117] = byte(m.Stance), m.Alertness
	binary.LittleEndian.PutUint16(b[118:], uint16(m.Flags))
	binary.LittleEndian.PutUint32(b[120:], m.BaseSpeedBits)
	binary.LittleEndian.PutUint32(b[124:], m.MultiplierBits)
	binary.LittleEndian.PutUint32(b[128:], m.EffectiveSpeedBits)
	binary.LittleEndian.PutUint32(b[132:], m.AggroRangeGetterBits)
	binary.LittleEndian.PutUint32(b[136:], uint32(m.AggroRangeGetterInt))
	return
}

func DecodeNPCMobility(b []byte) (NPCMobility, error) {
	var m NPCMobility
	if len(b) != NPCMobilityBytes || string(b[:8]) != "AA10ZMF1" || binary.LittleEndian.Uint16(b[8:]) != 1 ||
		binary.LittleEndian.Uint16(b[10:]) != 0 || binary.LittleEndian.Uint32(b[12:]) != NPCMobilityBytes {
		return m, mobilityBad("envelope")
	}
	for _, v := range b[140:] {
		if v != 0 {
			return m, mobilityBad("reserved")
		}
	}
	var err error
	m.Life, err = worldThreatGetLife(b[24:72])
	if err != nil {
		return m, err
	}
	m.Epoch = binary.LittleEndian.Uint64(b[16:])
	m.ObservationRevision = binary.LittleEndian.Uint64(b[72:])
	copy(m.ObservationDigest[:], b[80:112])
	m.ModelID = binary.LittleEndian.Uint32(b[112:])
	m.Stance, m.Alertness = int8(b[116]), b[117]
	m.Flags = NPCMobilityFlags(binary.LittleEndian.Uint16(b[118:]))
	m.BaseSpeedBits = binary.LittleEndian.Uint32(b[120:])
	m.MultiplierBits = binary.LittleEndian.Uint32(b[124:])
	m.EffectiveSpeedBits = binary.LittleEndian.Uint32(b[128:])
	m.AggroRangeGetterBits = binary.LittleEndian.Uint32(b[132:])
	m.AggroRangeGetterInt = int32(binary.LittleEndian.Uint32(b[136:]))
	return m, m.Validate()
}
