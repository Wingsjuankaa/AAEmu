package wire

import (
	"crypto/sha256"
	"fmt"
)

// Optional read on the existing private SceneV6 stream. Existing envelopes and
// native WZ/ZW messages are unchanged. An unsupported peer fails closed; this
// operation does not manufacture an action, target grant or freshness lease.
const (
	LevelPairRequestOpcodeLab        uint16 = 0x7f0e
	LevelPairResponseOpcodeLab       uint16 = 0x7f0f
	LevelPairRequestBytesLab                = 224
	LevelPairResponseBytesLab               = 264
	LevelPairWorldUnitStateDomainLab byte   = 1
)

type LevelPairRequestLab AimPairRequestLab

func (q LevelPairRequestLab) Validate() error { return AimPairRequestLab(q).Validate() }

// The primary level bytes of World's canonical UnitState, not heir/override
// levels or birth-time metadata. Available data may legitimately contain zero.
type LevelPairValueLab struct{ Domain, Caster, Target byte }

func (v LevelPairValueLab) Validate() error {
	if v.Domain != LevelPairWorldUnitStateDomainLab || v.Caster > 127 || v.Target > 127 {
		return fmt.Errorf("%w: unsupported current UnitState level domain", ErrBody)
	}
	return nil
}

type LevelPairResponseLab struct {
	Request       LevelPairRequestLab
	RequestSHA256 [32]byte
	Available     bool
	Value         LevelPairValueLab
}

func (r LevelPairResponseLab) Validate() error {
	if err := r.Request.Validate(); err != nil {
		return err
	}
	b, err := EncodeLevelPairRequestLab(r.Request)
	if err != nil || r.RequestSHA256 != sha256.Sum256(b[:]) {
		return fmt.Errorf("%w: level pair request hash", ErrBody)
	}
	if !r.Available {
		if r.Value != (LevelPairValueLab{}) {
			return fmt.Errorf("%w: unavailable level pair contains values", ErrBody)
		}
		return nil
	}
	return r.Value.Validate()
}

func EncodeLevelPairRequestLab(q LevelPairRequestLab) (b [LevelPairRequestBytesLab]byte, err error) {
	if err = q.Validate(); err != nil {
		return
	}
	aimPairPutCommon(b[:], "AA10LVQ1", 0, AimPairRequestLab(q))
	return
}

func DecodeLevelPairRequestLab(b []byte) (LevelPairRequestLab, error) {
	q, status, err := aimPairGetCommon(b, "AA10LVQ1", LevelPairRequestBytesLab)
	if err != nil || status != 0 {
		return LevelPairRequestLab{}, fmt.Errorf("%w: level query envelope", ErrBody)
	}
	return LevelPairRequestLab(q), nil
}

func EncodeLevelPairResponseLab(r LevelPairResponseLab) (b [LevelPairResponseBytesLab]byte, err error) {
	if err = r.Validate(); err != nil {
		return
	}
	status := uint16(2)
	if r.Available {
		status = 1
	}
	aimPairPutCommon(b[:], "AA10LVP1", status, AimPairRequestLab(r.Request))
	copy(b[224:256], r.RequestSHA256[:])
	b[256], b[257], b[258] = r.Value.Domain, r.Value.Caster, r.Value.Target
	return
}

func DecodeLevelPairResponseLab(b []byte) (LevelPairResponseLab, error) {
	q, status, err := aimPairGetCommon(b, "AA10LVP1", LevelPairResponseBytesLab)
	if err != nil || status != 1 && status != 2 {
		return LevelPairResponseLab{}, fmt.Errorf("%w: level response envelope", ErrBody)
	}
	for _, v := range b[259:264] {
		if v != 0 {
			return LevelPairResponseLab{}, fmt.Errorf("%w: level response reserved", ErrBody)
		}
	}
	r := LevelPairResponseLab{Request: LevelPairRequestLab(q), Available: status == 1, Value: LevelPairValueLab{b[256], b[257], b[258]}}
	copy(r.RequestSHA256[:], b[224:256])
	if err := r.Validate(); err != nil {
		return LevelPairResponseLab{}, err
	}
	return r, nil
}
