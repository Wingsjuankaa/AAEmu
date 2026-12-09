package wire

import (
	"bytes"
	"encoding/binary"
	"math"
)

// Game mutation witnesses, NOT qualified native factors, taunt clocks or group
// averages. Slots align with the exact-life rows in the same absolute snapshot.
const GameAggroEvidenceSlotBytes = 248
const gameAggroWitnessBytes = 80

type GameAggroPoseEvidence struct {
	RuntimeWorldID, InstanceID, ZoneID uint32
	Position                           [3]float32
}
type GameAggroAdditionEvidence struct {
	Sequence                                     uint64
	Kind                                         uint8
	InputAmount, AppliedAmount                   int32
	SourceMultiplierBits, IncomingMultiplierBits uint32
	OwnerPose, SourcePose                        GameAggroPoseEvidence
	HasOwnerPose, HasSourcePose                  bool
	UnmodifiedDamageInput                        bool
}
type GameAggroRowEvidence struct {
	CaptureID                                     uint64
	UnmodifiedDamageHistory, NativeIdentityDamage bool
	Creation, Latest, LastNonzero                 GameAggroAdditionEvidence
}

func decodeGameAggroWitness(b []byte, optional, qualification, creation bool) (GameAggroAdditionEvidence, error) {
	var v GameAggroAdditionEvidence
	v.Sequence = binary.LittleEndian.Uint64(b)
	if v.Sequence == 0 && optional {
		if !gameAggroZero(b) {
			return v, worldThreatWireBad("absent Game witness must be zero")
		}
		return v, nil
	}
	if !goActorCounter(v.Sequence) || b[8] > 2 || b[9]&^byte(3) != 0 || b[10] != 0 || b[11] != 0 || binary.LittleEndian.Uint32(b[28:]) & ^gameAggroProofMask(qualification, creation) != 0 {
		return v, worldThreatWireBad("Game witness domain/reserved")
	}
	v.UnmodifiedDamageInput = binary.LittleEndian.Uint32(b[28:])&1 != 0
	v.Kind = b[8]
	v.HasOwnerPose = b[9]&1 != 0
	v.HasSourcePose = b[9]&2 != 0
	v.InputAmount = int32(binary.LittleEndian.Uint32(b[12:]))
	v.AppliedAmount = int32(binary.LittleEndian.Uint32(b[16:]))
	v.SourceMultiplierBits = binary.LittleEndian.Uint32(b[20:])
	v.IncomingMultiplierBits = binary.LittleEndian.Uint32(b[24:])
	if v.UnmodifiedDamageInput && (v.Kind != 0 || v.InputAmount < 0 || v.InputAmount != v.AppliedAmount || v.SourceMultiplierBits != 0x42c80000 || v.IncomingMultiplierBits != 0x42c80000) {
		return v, worldThreatWireBad("identity input contradicts amounts/multipliers")
	}
	readPose := func(b []byte, known bool) (GameAggroPoseEvidence, error) {
		var p GameAggroPoseEvidence
		if !known {
			if !gameAggroZero(b) {
				return p, worldThreatWireBad("unknown Game pose must be zero")
			}
			return p, nil
		}
		p.RuntimeWorldID = binary.LittleEndian.Uint32(b)
		p.InstanceID = binary.LittleEndian.Uint32(b[4:])
		p.ZoneID = binary.LittleEndian.Uint32(b[8:])
		if p.RuntimeWorldID != p.InstanceID || p.InstanceID == math.MaxUint32 || p.ZoneID == 0 {
			return p, worldThreatWireBad("Game pose scope")
		}
		for i := range p.Position {
			p.Position[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[12+4*i:]))
			if math.IsNaN(float64(p.Position[i])) || math.IsInf(float64(p.Position[i]), 0) {
				return p, worldThreatWireBad("Game pose finite")
			}
		}
		return p, nil
	}
	var err error
	v.OwnerPose, err = readPose(b[32:56], v.HasOwnerPose)
	if err != nil {
		return v, err
	}
	v.SourcePose, err = readPose(b[56:80], v.HasSourcePose)
	return v, err
}

func DecodeGameAggroEvidenceSlot(b []byte, qualified ...bool) (GameAggroRowEvidence, error) {
	var v GameAggroRowEvidence
	if len(qualified) > 1 {
		return v, worldThreatWireBad("qualification mode")
	}
	qualification := len(qualified) == 1 && qualified[0]
	if len(b) != GameAggroEvidenceSlotBytes {
		return v, worldThreatWireBad("Game evidence slot length")
	}
	v.CaptureID = binary.LittleEndian.Uint64(b)
	if v.CaptureID == 0 {
		if !gameAggroZero(b) {
			return v, worldThreatWireBad("unknown Game history must be zero")
		}
		return v, nil
	}
	if !goActorCounter(v.CaptureID) {
		return v, worldThreatWireBad("Game capture ID")
	}
	var err error
	v.Creation, err = decodeGameAggroWitness(b[8:88], false, qualification, true)
	if err != nil {
		return v, err
	}
	v.Latest, err = decodeGameAggroWitness(b[88:168], false, qualification, false)
	if err != nil {
		return v, err
	}
	v.LastNonzero, err = decodeGameAggroWitness(b[168:248], true, qualification, false)
	if err != nil {
		return v, err
	}
	flags := binary.LittleEndian.Uint32(b[36:])
	v.UnmodifiedDamageHistory = flags&2 != 0
	v.NativeIdentityDamage = flags&4 != 0
	if v.NativeIdentityDamage && !v.UnmodifiedDamageHistory {
		return v, worldThreatWireBad("identity requires cumulative history")
	}
	if v.UnmodifiedDamageHistory && (!v.Creation.UnmodifiedDamageInput || !v.Latest.UnmodifiedDamageInput || (v.LastNonzero.Sequence != 0 && !v.LastNonzero.UnmodifiedDamageInput)) {
		return v, worldThreatWireBad("cumulative history contradicts witnesses")
	}
	var creation [80]byte
	copy(creation[:], b[8:88])
	binary.LittleEndian.PutUint32(creation[28:], flags&1)
	if v.Latest.Sequence < v.Creation.Sequence || (v.LastNonzero.Sequence != 0 && (v.LastNonzero.Sequence < v.Creation.Sequence || v.LastNonzero.Sequence > v.Latest.Sequence || v.LastNonzero.InputAmount == 0)) ||
		(v.Creation.Sequence == v.Latest.Sequence && !bytes.Equal(creation[:], b[88:168])) ||
		(v.LastNonzero.Sequence == v.Creation.Sequence && !bytes.Equal(b[168:248], creation[:])) ||
		(v.LastNonzero.Sequence == v.Latest.Sequence && !bytes.Equal(b[168:248], b[88:168])) ||
		(v.Latest.InputAmount != 0 && !bytes.Equal(b[168:248], b[88:168])) || (v.Creation.InputAmount != 0 && v.LastNonzero.Sequence == 0) {
		return v, worldThreatWireBad("Game evidence history correlation")
	}
	return v, nil
}

func ValidateGameAggroEvidence(b []byte, rows int, qualification ...bool) error {
	if len(qualification) > 1 {
		return worldThreatWireBad("qualification mode")
	}
	if rows < 0 || rows > WorldThreatFactsMaxRows || len(b) != rows*GameAggroEvidenceSlotBytes {
		return worldThreatWireBad("Game evidence row alignment")
	}
	var capture uint64
	var births [WorldThreatFactsMaxRows]uint64
	for i := 0; i < rows; i++ {
		v, err := DecodeGameAggroEvidenceSlot(b[i*GameAggroEvidenceSlotBytes:(i+1)*GameAggroEvidenceSlotBytes], qualification...)
		if err != nil {
			return err
		}
		if v.CaptureID == 0 {
			continue
		}
		if capture != 0 && capture != v.CaptureID {
			return worldThreatWireBad("Game capture mixed owners")
		}
		capture = v.CaptureID
		for j := 0; j < i; j++ {
			if births[j] == v.Creation.Sequence {
				return worldThreatWireBad("Game creation sequence duplicate")
			}
		}
		births[i] = v.Creation.Sequence
	}
	return nil
}

func gameAggroZero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

func gameAggroProofMask(qualification, creation bool) uint32 {
	if !qualification {
		return 0
	}
	if creation {
		return 7
	}
	return 1
}
