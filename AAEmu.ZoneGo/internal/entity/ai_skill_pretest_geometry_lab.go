package entity

import (
	"fmt"
	"math"
)

// Geometry component of original39ce6c20 under the AI context0x877 and the
// qualified single-AimSphere Actor profile. Static template values do not
// qualify effective modifiers. The caller owns exact current lives/pose/model
// qualification; this value is never a complete source/target skill pretest.
type AISphereGeometryInputLab struct {
	ShapesKnown      bool
	Source, Target   AIAimSphereLab
	RangeKnown       bool
	RangeWords       AISequenceRangeWordsLab
	DefinitionKnown  bool
	Definition       AISkillGeometryDefinitionLab
	AngleKnown       bool
	EffectiveAngle32 float32
}

type AISkillRayQueryLab struct {
	Origin, Delta                 [3]float32
	EntityMask, RayFlags, MaxHits uint32
	ExcludeSourceAndTarget        bool
}

type AISkillRayOutcomeLab uint8

const (
	AISkillRayUnknownLab AISkillRayOutcomeLab = iota
	AISkillRayClearLab
	AISkillRayBlockedLab
)

// The synchronous provider must be bound to the SAME current actor pair and
// qualified physics coverage, excluding their actual physical entities when
// present. No callback/reference is retained. Unknown/error is never a miss.
type AISkillRaycastLab func(AISkillRayQueryLab) (AISkillRayOutcomeLab, error)

type AISphereGeometryResultLab struct {
	Known                   bool
	NativeGeometryCode      uint8 // Geometry only, not full NativeTestCode/Use.
	Distance32, HeightGap32 float32
	RayQueryKnown           bool
	RayQuery                AISkillRayQueryLab
}

func EvaluateAISphereGeometryLab(in AISphereGeometryInputLab, raycast AISkillRaycastLab) (AISphereGeometryResultLab, error) {
	var out AISphereGeometryResultLab
	unsupported := func(reason string) (AISphereGeometryResultLab, error) {
		return out, fmt.Errorf("%w: geometry %s", ErrAISequenceUnsupportedLab, reason)
	}
	resolved := func(code uint8) (AISphereGeometryResultLab, error) {
		out.Known, out.NativeGeometryCode = true, code
		return out, nil
	}
	if !in.ShapesKnown || !in.RangeKnown || !finiteNumber(in.RangeWords.Minimum32) || !finiteNumber(in.RangeWords.Maximum32) ||
		in.RangeWords.Minimum32 < 0 || in.RangeWords.Maximum32 < in.RangeWords.Minimum32 {
		return unsupported("current shapes/effective range words")
	}
	distance, err := DistanceAIAimSpheresLab(in.Source, in.Target)
	if err != nil {
		return unsupported("sphere words/distance")
	}
	out.Distance32 = distance
	// Native min equality rejects; a nonpositive min disables that test.
	// Both original scans see the same sole immutable target sphere here.
	if in.RangeWords.Minimum32 > 0 && distance <= in.RangeWords.Minimum32 {
		return resolved(0x0e)
	}
	if distance > in.RangeWords.Maximum32 {
		return resolved(0x0f)
	}
	if !in.DefinitionKnown || in.Definition.SkillType == 0 || in.Definition.SourceRowSHA256 == [32]byte{} {
		return unsupported("static SkillDesc fields")
	}
	definition := in.Definition
	height := math.Float32frombits(definition.ValidHeightWord)
	if !finiteNumber(height) {
		return unsupported("valid height word")
	}
	if height > 0 {
		gap := math.Float32frombits(math.Float32bits(float32(float64(in.Source.Center[2])-float64(in.Target.Center[2]))) & 0x7fffffff)
		if definition.HeightEdgeToEdge {
			sum := float32(in.Source.Radius + in.Target.Radius)
			gap = float32(gap - sum)
			if gap <= 0 {
				gap = 0
			}
		}
		out.HeightGap32 = gap
		if height < gap {
			return resolved(0x0d)
		}
	}
	if !in.AngleKnown || !finiteNumber(in.EffectiveAngle32) {
		return unsupported("effective angle")
	}
	//39ce6c20 skips nonpositive angles;39cee2f0 returns true for>=360 BEFORE
	// using forward/front-angle or trigonometry. Directional cones remain
	// unqualified; never synthesize their forward vector or positive result.
	if in.EffectiveAngle32 > 0 && in.EffectiveAngle32 < 360 {
		return unsupported("directional angle predicate")
	}
	if !definition.CheckObstacle {
		return resolved(0)
	}
	query, hasRay, err := BuildAIAimSurfaceRayLab(in.Source, in.Target, definition.CheckTerrain)
	if err != nil {
		return out, err
	}
	if !hasRay {
		return resolved(0)
	}
	out.RayQueryKnown, out.RayQuery = true, query
	if raycast == nil {
		return unsupported("qualified ray result missing")
	}
	result, err := raycast(query)
	if err != nil {
		return unsupported("ray provider failed")
	}
	switch result {
	case AISkillRayClearLab:
		return resolved(0)
	case AISkillRayBlockedLab:
		return resolved(0x0c)
	default:
		return unsupported("qualified ray result missing/invalid")
	}
}

// BuildAIAimSurfaceRayLab factors only the original39ce6c20 sphere surface ray.
// It does not test effective skill range, height, angle, perception or eligibility.
// A false result is the original inside-target shortcut, NOT World clearance.
// The caller must qualify current shapes and interpret physics coverage itself.
func BuildAIAimSurfaceRayLab(source, target AIAimSphereLab, checkTerrain bool) (AISkillRayQueryLab, bool, error) {
	if !validAIAimSphereLab(source) || !validAIAimSphereLab(target) {
		return AISkillRayQueryLab{}, false, fmt.Errorf("%w: geometry sphere words", ErrAISequenceUnsupportedLab)
	}
	var delta [3]float32
	for i := range delta {
		delta[i] = float32(float64(target.Center[i]) - float64(source.Center[i]))
	}
	xx, yy, zz := float32(delta[0]*delta[0]), float32(delta[1]*delta[1]), float32(delta[2]*delta[2])
	squared := float32(float32(xx+yy) + zz)
	targetSquared := float32(target.Radius * target.Radius)
	if !finiteNumber(squared) || !finiteNumber(targetSquared) {
		return AISkillRayQueryLab{}, false, fmt.Errorf("%w: geometry %s", ErrAISequenceUnsupportedLab, "ray distance overflow")
	}
	if squared <= targetSquared {
		return AISkillRayQueryLab{}, false, nil
	} // Original inside-target shortcut, no ray.
	// The original tiny-vector branch reads a mutable global fallback vector.
	// Its live value is not qualified by this host profile. Do not guess zero.
	if squared <= math.Float32frombits(0x34000000) {
		return AISkillRayQueryLab{}, false, fmt.Errorf("%w: geometry %s", ErrAISequenceUnsupportedLab, "tiny ray fallback vector")
	}
	inverse := float32(float32(1) / float32(math.Sqrt(float64(squared))))
	query := AISkillRayQueryLab{Origin: source.Center, EntityMask: 7, RayFlags: 0x2048f, MaxHits: 1, ExcludeSourceAndTarget: true}
	if checkTerrain {
		query.EntityMask |= 0x100
	}
	for i := range delta {
		direction := float32(delta[i] * inverse)
		offset := float32(direction * target.Radius)
		end := float32(float64(target.Center[i]) - float64(offset))
		query.Delta[i] = float32(end - source.Center[i]) //3925b9d0 recomputes the f32 delta.
		if !finiteNumber(query.Delta[i]) {
			return AISkillRayQueryLab{}, false, fmt.Errorf("%w: geometry %s", ErrAISequenceUnsupportedLab, "ray endpoint overflow")
		}
	}
	return query, true, nil
}
