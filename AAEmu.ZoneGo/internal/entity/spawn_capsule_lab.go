package entity

import (
	"fmt"
	"math"
	"sort"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
)

// OriginalSpawnCapsuleLab is the source preparation3933f260, not a living
// collider or a successful physics query. The caller supplies its actual center.
type OriginalSpawnCapsuleLab struct {
	TemplateID, ModelID, ActorModelID, StanceRowID uint32
	Primitive                                      uint16
	Axis                                           [3]float32
	Radius, HalfHeight, CenterOffsetZ              float32
	UsesStance                                     bool
}

// ActorSpawnCapsuleLab preserves the first stance2 with use_capsule enabled,
// unlike the AI-properties helper's distinct last-row/type2 selection. It reads
// shared catalogs without retaining rows or applying NPC/actor scale. This
// profile admits ActorModel only; other Native model families remain unsupported.
func (m *MotionModels) ActorSpawnCapsuleLab(template uint32) (OriginalSpawnCapsuleLab, error) {
	fail := func() (OriginalSpawnCapsuleLab, error) {
		return OriginalSpawnCapsuleLab{}, fmt.Errorf("NPC %d lacks supported original actor spawn capsule source", template)
	}
	if m == nil || m.base == nil || m.base.npcs == nil || m.models == nil || m.actors == nil || m.stances == nil {
		return fail()
	}
	npc, ok := m.base.npcs.FindID(int64(template))
	if !ok {
		return fail()
	}
	model, err := integer(m.base.npcs, npc, "model_id")
	if err != nil {
		return fail()
	}
	row, ok := m.models.FindID(int64(model))
	if !ok {
		return fail()
	}
	kind, err := m.models.Get(row, "sub_type")
	if err != nil || !kind.Valid || kind.Kind != catalog.Text || kind.Text != "ActorModel" {
		return fail()
	}
	actor, err := integer(m.models, row, "sub_id")
	if err != nil {
		return fail()
	}
	if _, ok := m.actors.FindID(int64(actor)); !ok {
		return fail()
	}
	result := OriginalSpawnCapsuleLab{TemplateID: template, ModelID: model, ActorModelID: actor,
		Primitive: 6, Axis: [3]float32{0, 0, 1}, Radius: math.Float32frombits(0x3ecccccd),
		HalfHeight: math.Float32frombits(0x3eb33333), CenterOffsetZ: math.Float32frombits(0x3f99999a)}
	start := sort.Search(len(m.stanceIndex), func(i int) bool { return m.stanceIndex[i].actor >= actor })
	for i := start; i < len(m.stanceIndex) && m.stanceIndex[i].actor == actor; i++ {
		r := int(m.stanceIndex[i].row)
		stance, err := integer(m.stances, r, "stance_id")
		if err != nil {
			return fail()
		}
		if stance != 2 {
			continue
		}
		capsule, err := sourceBool(m.stances, r, "use_capsule")
		if err != nil {
			return fail()
		}
		if !capsule {
			continue
		}
		result.Radius, err = number(m.stances, r, "size_x")
		if err != nil || result.Radius <= 0 {
			return fail()
		}
		result.HalfHeight, err = number(m.stances, r, "size_z")
		if err != nil || result.HalfHeight < 0 {
			return fail()
		}
		result.CenterOffsetZ, err = number(m.stances, r, "height_collider")
		if err != nil {
			return fail()
		}
		result.StanceRowID, err = integer(m.stances, r, "id")
		if err != nil {
			return fail()
		}
		result.UsesStance = true
		return result, nil
	}
	return result, nil // Explicit original constants for an actor without an eligible stance.
}

// OriginalAreaSpawnSweepLab prepares3933f340's source request. It is not a
// collision producer: no known result means no candidate admission.
type OriginalAreaSpawnSweepLab struct {
	Candidate, Center, Direction [3]float32
	Capsule                      OriginalSpawnCapsuleLab
	EntityMask, PartFlags        uint32
}

func NewOriginalAreaSpawnSweepLab(candidate [3]float32, capsule OriginalSpawnCapsuleLab) (OriginalAreaSpawnSweepLab, error) {
	finite := func(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
	if capsule.Primitive != 6 || capsule.Axis != ([3]float32{0, 0, 1}) ||
		!finite(capsule.Radius) || capsule.Radius <= 0 || !finite(capsule.HalfHeight) || capsule.HalfHeight < 0 {
		return OriginalAreaSpawnSweepLab{}, fmt.Errorf("original source capsule required")
	}
	for _, v := range candidate {
		if !finite(v) {
			return OriginalAreaSpawnSweepLab{}, fmt.Errorf("finite original candidate required")
		}
	}
	center := candidate
	center[2] = float32(candidate[2] + 500)
	if !finite(center[2]) {
		return OriginalAreaSpawnSweepLab{}, fmt.Errorf("source capsule sweep overflow")
	}
	// This consumer replaces the helper's returned height_collider offset with
	// its own+500; reusing CenterOffsetZ here would change the original sweep.
	return OriginalAreaSpawnSweepLab{candidate, center, [3]float32{0, 0, -500}, capsule, 5, 3}, nil
}

func (q OriginalAreaSpawnSweepLab) ApplySourceResult(known bool, distance float32) ([3]float32, bool, error) {
	expected, err := NewOriginalAreaSpawnSweepLab(q.Candidate, q.Capsule)
	if err != nil || q != expected {
		return [3]float32{}, false, fmt.Errorf("unaltered original source sweep required")
	}
	if !known || math.IsNaN(float64(distance)) || math.IsInf(float64(distance), 0) {
		return [3]float32{}, false, fmt.Errorf("known finite original sweep result required")
	}
	position := q.Candidate
	if distance > 0 {
		adjustment := float32(500 - distance)
		if adjustment >= 1 {
			return position, false, nil
		}
		position[2] = float32(position[2] + adjustment)
		if math.IsNaN(float64(position[2])) || math.IsInf(float64(position[2]), 0) {
			return [3]float32{}, false, fmt.Errorf("source position adjustment overflow")
		}
	}
	return position, true, nil
}

// OriginalSpawnOccupancyQueryLab prepares only39347670's final physical query.
// The preceding nearby-actor limit and pair tests remain the caller's separate
// responsibility. A physical result alone never admits a spawn or proves Clear.
type OriginalSpawnOccupancyQueryLab struct {
	Candidate, Center, Direction [3]float32
	Capsule                      OriginalSpawnCapsuleLab
	CollisionCheckRead           int32
	EntityMask, PartFlags        uint32
}

func NewOriginalSpawnOccupancyQueryLab(candidate [3]float32, capsule OriginalSpawnCapsuleLab, collisionCheckRead int32) (OriginalSpawnOccupancyQueryLab, error) {
	// Reuse the established capsule/finite-position validation, preserving this
	// consumer's own collider offset rather than the area's replacement+500.
	if _, err := NewOriginalAreaSpawnSweepLab(candidate, capsule); err != nil {
		return OriginalSpawnOccupancyQueryLab{}, err
	}
	center := candidate
	center[2] = float32(candidate[2] + capsule.CenterOffsetZ)
	if math.IsNaN(float64(capsule.CenterOffsetZ)) || math.IsInf(float64(capsule.CenterOffsetZ), 0) || math.IsNaN(float64(center[2])) || math.IsInf(float64(center[2]), 0) {
		return OriginalSpawnOccupancyQueryLab{}, fmt.Errorf("finite original occupancy center required")
	}
	mask := uint32(8)
	if collisionCheckRead == 0 {
		mask = 13
	}
	return OriginalSpawnOccupancyQueryLab{Candidate: candidate, Center: center, Capsule: capsule, CollisionCheckRead: collisionCheckRead, EntityMask: mask, PartFlags: 3}, nil
}

// ApplyPhysicalResult preserves the strict positive test and single f32+1 of
// 39347670. It does not implement the earlier actor checks, the later area
// sweep, ValidateSpawn, packet emission or population reservation.
func (q OriginalSpawnOccupancyQueryLab) ApplyPhysicalResult(known bool, result float32) ([3]float32, error) {
	expected, err := NewOriginalSpawnOccupancyQueryLab(q.Candidate, q.Capsule, q.CollisionCheckRead)
	if err != nil || q != expected || !known || math.IsNaN(float64(result)) || math.IsInf(float64(result), 0) {
		return [3]float32{}, fmt.Errorf("unaltered occupancy query and known finite physical result required")
	}
	position := q.Candidate
	if result > 0 {
		position[2] = float32(position[2] + 1)
	}
	return position, nil
}
