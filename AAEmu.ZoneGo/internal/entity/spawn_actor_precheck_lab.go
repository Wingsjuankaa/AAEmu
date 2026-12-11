package entity

import "errors"

var ErrSpawnActorPrecheckLab = errors.New("unqualified original spawn actor precheck input")

// These reads belong to one synchronous source-owner loop. Implementations must
// qualify CURRENT source state, not infer8592 from H4 HP/Dead or BodyNull from
// absent Go geometry. An unavailable read returns an error. No actor/body store
// or permission is created by this interface.
type SpawnActorPrecheckSourceLab interface {
	ReadSpawn8592Lab(GoActorRef) (SpawnActor8592Lab, error)
	ReadSpawnModelBodyLab(GoActorRef) (SpawnActorModelBodyLab, error)
	QuerySpawnActorPairLab(GoActorRef, OriginalSpawnActorPairQueryLab) (SpawnActorPairReturnLab, error)
}

type SpawnActor8592Lab struct {
	Ref   GoActorRef
	Value byte
}

type SpawnActorModelBodyKindLab uint8

const (
	SpawnActorModelBodyUnknownLab SpawnActorModelBodyKindLab = iota
	SpawnActorModelAbsentLab
	SpawnActorBodyAbsentLab
	SpawnActorBodyPresentLab
)

type SpawnActorModelBodyLab struct {
	Ref  GoActorRef
	Kind SpawnActorModelBodyKindLab
}

type SpawnActorPairReturnLab struct {
	Ref    GoActorRef
	Result int32 // Exact EAX interpretation: ANY nonzero rejects.
}

// World1e0's primitive6 request differs from the subsequent World200 query:
// partMaskAny1, additionalFlag0, paramsNULL and the source zero direction.
type OriginalSpawnActorPairQueryLab struct {
	Center, Direction [3]float32
	Capsule           OriginalSpawnCapsuleLab
	PartMaskAny       uint32
	AdditionalFlag    byte
}

// The result describes ONLY actors enumerated from this cache. Passing this
// stage grants neither completeness of native bank1 nor a final World miss.
// A continuation must still qualify its domain, World200 and3933f340.
type SpawnActorPrecheckResultLab struct {
	Candidates, Inspected, PairQueries int
	Rejected                           bool
}

func (s *SpawnActorCacheLab) CheckOriginalSpawnActorsLab(scope [32]byte, candidate [3]float32, capsule OriginalSpawnCapsuleLab, source SpawnActorPrecheckSourceLab) (SpawnActorPrecheckResultLab, error) {
	spatial, err := NewOriginalSpawnOccupancySpatialQueryLab(candidate, capsule)
	if err != nil {
		return SpawnActorPrecheckResultLab{}, err
	}
	// Reuse the qualified source center arithmetic, never its World200 masks.
	physical, err := NewOriginalSpawnOccupancyQueryLab(candidate, capsule, 1)
	if err != nil {
		return SpawnActorPrecheckResultLab{}, err
	}
	var scratch [50]GoActorRef
	refs, count, err := s.Candidates(scope, spatial, scratch[:0])
	result := SpawnActorPrecheckResultLab{Candidates: count}
	if err != nil {
		return result, err
	}
	if count > 50 {
		result.Rejected = true // BEFORE8592, model, body or pair reads.
		return result, nil
	}
	if count != 0 && source == nil {
		return result, ErrSpawnActorPrecheckLab
	}
	query := OriginalSpawnActorPairQueryLab{Center: physical.Center, Capsule: capsule, PartMaskAny: 1}
	for _, ref := range refs {
		flag, err := source.ReadSpawn8592Lab(ref)
		if err != nil {
			return result, err
		}
		if flag.Ref != ref {
			return result, ErrSpawnActorPrecheckLab
		}
		result.Inspected++
		if flag.Value != 0 {
			continue
		}
		body, err := source.ReadSpawnModelBodyLab(ref)
		if err != nil {
			return result, err
		}
		if body.Ref != ref {
			return result, ErrSpawnActorPrecheckLab
		}
		switch body.Kind {
		case SpawnActorModelAbsentLab, SpawnActorBodyAbsentLab:
			continue
		case SpawnActorBodyPresentLab:
		default:
			return result, ErrSpawnActorPrecheckLab
		}
		pair, err := source.QuerySpawnActorPairLab(ref, query)
		if err != nil {
			return result, err
		}
		if pair.Ref != ref {
			return result, ErrSpawnActorPrecheckLab
		}
		result.PairQueries++
		if pair.Result != 0 {
			result.Rejected = true
			return result, nil
		}
	}
	return result, nil
}

// OriginalActorPrecheckAdmissionLab composes with the EXISTING sampler/Owner
// admission hook. It can reject, but cannot accept by itself: next is mandatory
// and remains responsible for bank-domain qualification and subsequent physics.
// The explicit World origin is added once; the sampler's raw lease stays local.
func (s *SpawnActorCacheLab) OriginalActorPrecheckAdmissionLab(scope [32]byte, origin [2]float32, capsule OriginalSpawnCapsuleLab, source SpawnActorPrecheckSourceLab, next SpawnCandidateAdmissionLab) (SpawnCandidateAdmissionLab, error) {
	if !s.check(scope) || next == nil || capsule.TemplateID == 0 || !finiteNumber(origin[0]) || !finiteNumber(origin[1]) {
		return nil, ErrSpawnActorPrecheckLab
	}
	if _, err := NewOriginalSpawnOccupancyQueryLab([3]float32{}, capsule, 1); err != nil {
		return nil, err
	}
	return func(spawn Spawn, nowMS int64) ([3]float32, bool, error) {
		if spawn.TemplateID != capsule.TemplateID {
			return [3]float32{}, false, ErrSpawnActorPrecheckLab
		}
		candidate := [3]float32{float32(spawn.X + origin[0]), float32(spawn.Y + origin[1]), spawn.Z}
		result, err := s.CheckOriginalSpawnActorsLab(scope, candidate, capsule, source)
		if err != nil || result.Rejected {
			return [3]float32{}, false, err
		}
		return next(spawn, nowMS)
	}, nil
}
